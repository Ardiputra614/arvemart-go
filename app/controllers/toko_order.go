package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/digiflazz"
	"arvemart-go/app/services/gopaygames"
	"arvemart-go/app/services/toko"
	"arvemart-go/app/services/vip"
)

// ---- kepemilikan transaksi ----

// sessionOrders menyimpan order id yang dibuat tamu di sesi browser ini,
// supaya tamu tetap bisa melihat detail lengkap (nomor seri) pesanannya.
const sessionOrders = "toko_orders"

func rememberOrder(c *web.Context, orderID string) {
	s := web.SessionFrom(c.Context())
	if s == nil {
		return
	}
	list := sessionOrderList(c)
	list = append(slices.DeleteFunc(list, func(v string) bool { return v == orderID }), orderID)
	if len(list) > 20 {
		list = list[len(list)-20:]
	}
	s.Put(sessionOrders, list)
}

func sessionOrderList(c *web.Context) []string {
	s := web.PeekSession(c.Context()) // hanya membaca: pengunjung baru tidak diberi cookie
	if s == nil {
		return nil
	}
	var out []string
	switch v := s.Get(sessionOrders).(type) {
	case []any:
		for _, x := range v {
			if str, ok := x.(string); ok {
				out = append(out, str)
			}
		}
	case []string:
		out = append(out, v...)
	}
	return out
}

// owns memberi tahu apakah pengunjung boleh melihat data lengkap transaksi:
// pemiliknya, admin, atau tamu yang membuatnya dari browser ini.
func owns(c *web.Context, u *models.User, t models.Transaction) bool {
	if u != nil && u.IsAdmin() {
		return true
	}
	if t.UserID != nil {
		return u != nil && u.ID == *t.UserID
	}
	return slices.Contains(sessionOrderList(c), t.OrderID)
}

// privateFields tidak dikirim ke pengunjung yang bukan pemilik transaksi.
var privateFields = []string{
	"user_id", "wa_pembeli", "email", "customer_name", "purchase_price", "profit", "profit_margin",
	"serial_number", "ref_id", "provider_trx_id", "transaction_id", "signature", "admin_note",
	"created_by", "created_by_role", "digiflazz_request", "digiflazz_response", "digiflazz_callback",
	"ipaymu_response", "ipaymu_session_id", "midtrans_transaction_id", "midtrans_order_id", "midtrans_payment_type",
	"midtrans_payment_url", "midtrans_snap_token", "midtrans_va", "midtrans_qr_string", "midtrans_expiry",
	"midtrans_response", "provider_fallback", "tripay_reference", "tripay_response", "aidipay_reference", "aidipay_response", "retry_at", "saldo_debited_at", "deleted_at", "merchant_fee", "phone_number",
}

// publicTx adalah transaksi untuk pengunjung yang hanya tahu order id:
// status, nominal dan cara bayar, tanpa data pribadi; nomor tujuan disamarkan.
func publicTx(t models.Transaction) map[string]any {
	m := txMap(t)
	for _, k := range privateFields {
		delete(m, k)
	}
	m["customer_no"] = toko.MaskCustomerNo(t.CustomerNo)
	return m
}

// ---- API transaksi ----

// CreateTransaction: POST /api/create-transaction. Harga dihitung ulang
// di server; payment_type "cash" atau is_admin hanya untuk superadmin.
func (h TokoAPI) CreateTransaction(c *web.Context) error {
	b := readBody(c)
	u := currentUser(c)
	failTx := func(status int, msg string) error {
		return c.JSON(status, web.Map{"error": msg, "message": msg})
	}
	if b.Str("payment_type") == "cash" || b.Bool("is_admin") {
		if u == nil || !u.IsAdmin() {
			return failTx(403, "Forbidden")
		}
		t, err := h.Svc.CheckoutCash(c.Context(), b, u.ID, 0)
		if err != nil {
			return failTx(statusOf(err, 500), errMessage(c, err))
		}
		return c.JSON(200, web.Map{"message": "Admin topup successful", "data": web.Map{
			"transaction": web.Map{"id": t.ID, "order_id": t.OrderID, "payment_status": "settlement"}}})
	}
	var uid int64
	if u != nil {
		uid = u.ID
	}
	o, err := h.Svc.Checkout(c.Context(), b, uid, h.App.Config.URL)
	if err != nil {
		c.Logger().Warn("create-transaction gagal", "error", err)
		return failTx(statusOf(err, 500), errMessage(c, err))
	}
	rememberOrder(c, o.Transaction.OrderID)
	return c.JSON(200, web.Map{"payment_url": o.PaymentURL, "order_id": o.Transaction.OrderID})
}

// ValidateVoucher: POST /api/vouchers/validate {code, total_amount}.
func (h TokoAPI) ValidateVoucher(c *web.Context) error {
	b := readBody(c)
	code := b.Str("code")
	if code == "" {
		return c.JSON(400, web.Map{"message": "Data tidak valid"})
	}
	total := b.Num("total_amount")
	v, err := toko.FindVoucher(c.Context(), h.Svc.DB, code)
	if err != nil {
		if toko.IsVoucherError(err) {
			return c.JSON(404, web.Map{"code": 404, "message": err.Error(), "valid": false})
		}
		return err
	}
	discount, err := toko.CheckVoucher(v, total, h.Svc.Now().UTC())
	if err != nil {
		return c.JSON(200, web.Map{"code": 400, "message": err.Error(), "valid": false})
	}
	return c.JSON(200, web.Map{"code": 200, "valid": true, "message": "Voucher valid", "data": web.Map{
		"id": v.ID, "code": v.Code, "discount_type": v.DiscountType, "discount_value": v.DiscountValue,
		"discount": discount, "min_purchase": v.MinPurchase,
	}})
}

// Inquiry: POST /api/inquiry {customer_no, buyer_sku_code} (tagihan pascabayar).
func (h TokoAPI) Inquiry(c *web.Context) error {
	b := readBody(c)
	no, sku := b.Str("customer_no"), b.Str("buyer_sku_code")
	if no == "" || sku == "" || len(no) > 100 || len(sku) > 255 {
		return c.JSON(400, web.Map{"success": false, "message": "customer_no dan buyer_sku_code wajib diisi"})
	}
	client := h.Svc.VIP()
	if !client.Configured() {
		return c.JSON(500, web.Map{"success": false, "message": "VIP-Reseller credentials not configured"})
	}
	res, err := client.InquiryPostpaid(c.Context(), sku, no)
	if err != nil && len(res.Raw) == 0 {
		return c.JSON(500, web.Map{"success": false, "message": err.Error()})
	}
	if !res.Result {
		data := toMapRaw(res.Data)
		return c.JSON(200, web.Map{"success": false, "message": res.Message, "rc": data["rc"]})
	}
	return c.JSON(200, web.Map{"success": true, "data": jsonValue(res.Data)})
}

// samarkanNama menyisakan dua huruf tiap kata: "Budi Santoso" menjadi
// "Bu** Sa*****". Cek tagihan terbuka untuk siapa saja yang tahu nomornya.
func samarkanNama(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		r := []rune(w)
		keep := 2
		if len(r) <= 2 {
			keep = 1
		}
		words[i] = string(r[:keep]) + strings.Repeat("*", len(r)-keep)
	}
	return strings.Join(words, " ")
}

// Tagihan: POST /api/tagihan {product_id, customer_no}. Cek tagihan PDAM atau
// BPJS AidiPay. Nama disamarkan; modal dan inquiry_ref tidak dikirim ke browser.
func (h TokoAPI) Tagihan(c *web.Context) error {
	b := readBody(c)
	no := toko.Compact(b.Str("customer_no"))
	if no == "" || len(no) > 100 || b.Int("product_id") <= 0 {
		return c.JSON(400, web.Map{"success": false, "message": "Produk dan nomor pelanggan wajib diisi"})
	}
	p, err := database.For[models.Product](h.Svc.DB).Find(c.Context(), b.Int("product_id"))
	if database.IsNotFound(err) || (err == nil && (!toko.IsBill(p) || !toko.Sellable(p))) {
		return c.JSON(404, web.Map{"success": false, "message": "Produk tagihan tidak tersedia"})
	} else if err != nil {
		return err
	}
	bill, err := h.Svc.CekTagihan(c.Context(), p, toko.NomorHP(p, no))
	if ce, ok := toko.IsCheckoutError(err); ok {
		return c.JSON(ce.Status, web.Map{"success": false, "message": ce.Message})
	} else if err != nil {
		return err
	}
	return c.JSON(200, web.Map{"success": true, "name": samarkanNama(bill.Name), "period": bill.PeriodText(),
		"bill": bill.Amount, "admin": bill.Price() - bill.Amount, "total": bill.Price()})
}

// PLNInquiry adalah hasil cek nama pelanggan PLN.
type PLNInquiry struct {
	Success      bool   `json:"success"`
	Message      string `json:"message"`
	Name         any    `json:"name,omitempty"`
	CustomerNo   any    `json:"customer_no,omitempty"`
	MeterNo      any    `json:"meter_no,omitempty"`
	SubscriberID any    `json:"subscriber_id,omitempty"`
	SegmentPower any    `json:"segment_power,omitempty"`
	Bill         any    `json:"bill,omitempty"`
	Admin        any    `json:"admin,omitempty"`
	Total        any    `json:"total,omitempty"`
	Desc         any    `json:"desc,omitempty"`
	Raw          any    `json:"raw,omitempty"`
	status       int
}

// plnSKU mencari kode layanan PLN pascabayar aktif yang termurah, di tabel
// products (seperti Next) lalu product_pascas (tempat sync menyimpannya).
func plnSKU(ctx context.Context) string {
	p, err := database.For[models.Product](database.Default()).
		WhereContains("pln", "category", "product_name", "brand").Where("product_type", "postpaid").
		Where("buyer_product_status", true).Where("seller_product_status", true).OrderBy("selling_price").First(ctx)
	if err == nil {
		return p.BuyerSKUCode
	}
	pp, err := database.For[models.ProductPasca](database.Default()).
		WhereContains("pln", "category", "product_name", "brand").
		Where("buyer_product_status", true).Where("seller_product_status", true).OrderBy("selling_price").First(ctx)
	if err == nil {
		return pp.BuyerSKUCode
	}
	return ""
}

var alamatIP = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b|\b[0-9a-fA-F]{1,4}(:[0-9a-fA-F]{0,4}){2,7}`)

// jawabanPenyedia menambahkan alasan asli dari penyedia ke pesan untuk
// pembeli, tanpa alamat IP server.
func jawabanPenyedia(msg string) string {
	msg = strings.TrimSpace(alamatIP.ReplaceAllString(msg, "(alamat server)"))
	if msg == "" {
		return ""
	}
	if r := []rune(msg); len(r) > 150 {
		msg = string(r[:150])
	}
	return " (Jawaban penyedia: " + msg + ")"
}

const plnTidakDitemukan = "Nomor PLN tidak ditemukan. Periksa kembali nomor meter/ID pelanggan."

// plnPrabayar mengecek nama pelanggan token listrik ke Digiflazz.
func plnPrabayar(ctx context.Context, dg *digiflazz.Client, customerNo string) PLNInquiry {
	p, err := dg.CekPLN(ctx, customerNo)
	if err != nil {
		slog.Warn("[PLN] cek nama Digiflazz gagal", "error", err)
		var no *digiflazz.Rejected
		if errors.As(err, &no) {
			return PLNInquiry{Message: plnTidakDitemukan + jawabanPenyedia(no.Message), status: 200}
		}
		return PLNInquiry{Message: "Gagal menghubungi server provider", status: 502}
	}
	no := p.CustomerNo
	if no == "" {
		no = customerNo
	}
	meter := p.MeterNo
	if meter == "" {
		meter = no
	}
	return PLNInquiry{Success: true, Message: "Data pelanggan ditemukan", Name: p.Name, CustomerNo: no, MeterNo: meter,
		SubscriberID: p.SubscriberID, SegmentPower: p.SegmentPower, Bill: 0, Admin: 0, Total: 0, Desc: "", status: 200}
}

// InquiryPLN memeriksa nomor pelanggan PLN. Token (prabayar) dicek ke
// Digiflazz bila sudah diisi; tagihan pascabayar ke VIP Reseller.
func (h TokoAPI) InquiryPLN(ctx context.Context, customerNo, sku string, pasca bool) PLNInquiry {
	if customerNo == "" {
		return PLNInquiry{Message: "customer_no wajib diisi", status: 400}
	}
	if dg := digiflazz.FromEnv(); !pasca && sku == "" && dg.Configured() {
		return plnPrabayar(ctx, dg, customerNo)
	}
	client := h.Svc.VIP()
	if !client.Configured() {
		return PLNInquiry{Message: "Konfigurasi server tidak lengkap", status: 500}
	}
	if sku == "" {
		sku = plnSKU(ctx)
	}
	if sku == "" {
		return PLNInquiry{Message: "Layanan PLN tidak ditemukan", status: 500}
	}
	res, err := client.InquiryPostpaid(ctx, sku, customerNo)
	if err != nil && len(res.Raw) == 0 {
		slog.Warn("[PLN] cek nomor VIP gagal", "error", err)
		return PLNInquiry{Message: "Gagal menghubungi server provider", status: 502}
	}
	if !res.Result {
		slog.Warn("[PLN] cek nomor ditolak VIP", "message", res.Message)
		return PLNInquiry{Message: plnTidakDitemukan + jawabanPenyedia(res.Message), status: 200}
	}
	data := toMapRaw(res.Data)
	account, _ := data["account"].(map[string]any)
	price, _ := data["price"].(map[string]any)
	name := firstNonEmpty(account["name"], data["customer_name"], "")
	no := firstNonEmpty(account["no"], customerNo)
	return PLNInquiry{
		Success: true, Message: "Data pelanggan ditemukan", Name: name, CustomerNo: no, MeterNo: no,
		SubscriberID: firstNonEmpty(data["subscriber_id"], ""), SegmentPower: firstNonEmpty(data["segment_power"], price["admin"], 0),
		Bill: firstNonEmpty(price["bill"], 0), Admin: firstNonEmpty(price["admin"], 0), Total: firstNonEmpty(price["total"], 0),
		Desc: firstNonEmpty(data["desc"], ""), Raw: data, status: 200,
	}
}

// InquiryPLNAPI: POST /api/inquiry-pln {customer_no, buyer_sku_code?}.
func (h TokoAPI) InquiryPLNAPI(c *web.Context) error {
	b := readBody(c)
	no := b.Str("customer_no")
	if len(no) > 50 {
		no = ""
	}
	r := h.InquiryPLN(c.Context(), no, b.Str("buyer_sku_code"), b.Str("pasca") == "1")
	if !r.Success {
		return c.JSON(r.status, web.Map{"success": false, "message": r.Message})
	}
	return c.JSON(200, r)
}

// NicknameAPI: POST /api/cek-nickname {service, target, zone}. Menampilkan
// nama akun game sebelum pembeli memesan; gagal cek tidak menghalangi pesanan.
func (h TokoAPI) NicknameAPI(c *web.Context) error {
	b := readBody(c)
	svc, _, err := FindService(c.Context(), b.Str("service"))
	if database.IsNotFound(err) {
		return c.JSON(404, web.Map{"success": false, "message": "Layanan tidak ditemukan"})
	} else if err != nil {
		return err
	}
	r := h.cekNickname(c.Context(), svc.Name, b.Str("target"), b.Str("zone"))
	if !r.Success {
		return c.JSON(r.Status, web.Map{"success": false, "message": r.Message})
	}
	return c.JSON(200, web.Map{"success": true, "nickname": r.Name, "region": r.Region})
}

// HasilCek adalah hasil cek nama akun sebelum pesan.
type HasilCek struct {
	Success               bool
	Name, Region, Message string
	Status                int // status HTTP jawaban
}

// JenisCek memberi tahu cek nama yang tersedia untuk layanan: "pln",
// "nickname" atau "" (tidak ada). zona berarti cek butuh Zone ID atau Server.
func JenisCek(svc models.Service, cat *models.Category) (jenis string, zona bool) {
	if isPLN(cat) {
		return "pln", false
	}
	zona, ok := toko.CekNamaGame(svc.Name)
	if !ok || zona && svc.CustomerNoFormat != "dua_input" {
		return "", false
	}
	return "nickname", zona
}

// CekAkun mengecek nama pemilik nomor tujuan sebuah layanan, dipakai aplikasi
// admin sebelum top up tunai.
func (h TokoAPI) CekAkun(ctx context.Context, svc models.Service, cat *models.Category, field1, field2 string) HasilCek {
	switch jenis, _ := JenisCek(svc, cat); jenis {
	case "pln":
		no := toko.Compact(field1)
		if len(no) > 50 {
			no = ""
		}
		r := h.InquiryPLN(ctx, no, "", false)
		if !r.Success {
			return HasilCek{Message: r.Message, Status: r.status}
		}
		name, _ := r.Name.(string)
		power, _ := r.SegmentPower.(string) // golongan daya, mis. "R1/900"
		return HasilCek{Success: true, Name: name, Region: power, Status: 200}
	case "nickname":
		return h.cekNickname(ctx, svc.Name, toko.Compact(field1), toko.Compact(field2))
	}
	return HasilCek{Message: "Cek nama tidak tersedia untuk layanan ini", Status: 200}
}

// nickBelumDicek dipakai untuk semua kegagalan cek nama akun: penyedia sering
// hanya menjawab "Fails", jadi pembeli tidak diberi tahu seolah ID-nya salah.
const nickBelumDicek = "Nama akun belum bisa dicek, pastikan ID benar"

var gopayCek = gopaygames.New()

func (h TokoAPI) cekNickname(ctx context.Context, service, target, zone string) HasilCek {
	// Pembeli sering menulis zone seperti di game, "(2001)"; VIP hanya
	// menerima isinya, sama seperti saat pesanan dikirim.
	target, zone = strings.TrimSpace(target), strings.TrimSpace(strings.Trim(strings.TrimSpace(zone), "()"))
	fail := func(status int, msg string) HasilCek { return HasilCek{Message: msg, Status: status} }
	needZone, ok := toko.CekNamaGame(service)
	if !ok {
		return fail(200, "Cek nickname tidak tersedia untuk game ini")
	}
	if !needZone {
		zone = ""
	}
	if target == "" || needZone && zone == "" || len(target) > 100 || len(zone) > 50 {
		return fail(400, "Data akun belum lengkap")
	}
	// GoPay Games dulu; VIP cadangannya.
	if gp, zoned, ok := toko.GoPayGame(service); ok {
		z := zone
		if !zoned {
			z = ""
		}
		a, err := gopayCek.Check(ctx, gp, target, z)
		if err == nil {
			return HasilCek{Success: true, Name: a.Name, Region: a.Country, Status: 200}
		}
		if !errors.Is(err, gopaygames.ErrPaused) {
			slog.Warn("[Nickname] cek GoPay Games gagal", "code", gp, "error", err)
		}
	}
	code, _, ok := toko.NicknameGame(service)
	if !ok {
		return fail(200, nickBelumDicek)
	}
	client := h.Svc.VIP()
	if !client.Configured() {
		return fail(500, "Konfigurasi server tidak lengkap")
	}
	codes := []string{code}
	if code == "mobile-legends" {
		// Cek region ikut menampilkan negara akun, tetapi hanya jalan bila
		// saldo VIP minimal Rp100.000; selain itu pakai cek biasa.
		codes = []string{"mobile-legends-region", code}
	}
	var res vip.Response
	var err error
	for _, code := range codes {
		res, err = client.Nickname(ctx, code, target, zone)
		if res.Result {
			break
		}
	}
	if err != nil && len(res.Raw) == 0 {
		slog.Warn("[Nickname] cek VIP gagal", "error", err)
		return fail(502, nickBelumDicek)
	}
	name, _ := jsonValue(res.Data).(string)
	if !res.Result || name == "" {
		slog.Warn("[Nickname] ditolak VIP", "code", code, "message", res.Message)
		return fail(200, nickBelumDicek)
	}
	var extra struct {
		Country struct {
			Name string `json:"name"`
		} `json:"country"`
	}
	_ = json.Unmarshal(res.Raw, &extra)
	return HasilCek{Success: true, Name: name, Region: extra.Country.Name, Status: 200}
}

func firstNonEmpty(vals ...any) any {
	for _, v := range vals {
		switch x := v.(type) {
		case nil:
			continue
		case string:
			if x == "" {
				continue
			}
		case float64:
			if x == 0 {
				continue
			}
		}
		return v
	}
	if len(vals) > 0 {
		return vals[len(vals)-1]
	}
	return nil
}

// PaymentStatus: GET /api/payment-status/{order_id}. Hanya status, aman publik.
func (h TokoAPI) PaymentStatus(c *web.Context) error {
	t, err := h.Svc.LoadOrder(c.Context(), c.Param("order_id"))
	if err != nil {
		return c.JSON(404, web.Map{"message": "data tidak ditemukan"})
	}
	resp := web.Map{
		"order_id": t.OrderID, "payment_status": t.PaymentStatus, "digiflazz_status": t.DigiflazzStatus,
		"gross_amount": t.GrossAmount, "payment_type": t.PaymentType, "updated_at": t.UpdatedAt,
	}
	if deref(t.LastErrorCode) == "CUTOFF" && t.NextRetryAt != nil {
		resp["cut_off"] = web.Map{"status": "ditunda", "next_retry": t.NextRetryAt, "message": deref(t.StatusMessage)}
	}
	if t.NextRetryAt != nil && t.NextRetryAt.After(h.Svc.Now()) {
		resp["next_retry"] = t.NextRetryAt
	}
	return c.JSON(200, web.Map{"message": "Berhasil", "data": resp})
}

// History: GET /api/history. Hanya transaksi milik pengguna yang login.
func (h TokoAPI) History(c *web.Context) error {
	u := currentUser(c)
	if u == nil {
		return fail(c, 401, "Unauthorized")
	}
	f := historyFilter{
		Page: max(atoiDefault(c.Query("page"), 1), 1), Limit: min(max(atoiDefault(c.Query("limit"), 10), 1), 100),
		Search: c.Query("search"), PaymentStatus: c.Query("payment_status"), ProductType: c.Query("product_type"),
	}
	rows, total, err := h.history(c.Context(), u.ID, f)
	if err != nil {
		return fail(c, 500, "Gagal mengambil riwayat: "+errMessage(c, err))
	}
	data := make([]map[string]any, 0, len(rows))
	for _, t := range rows {
		data = append(data, historyRow(t))
	}
	return c.JSON(200, web.Map{
		"message": "Berhasil", "data": data, "total": total,
		"total_pages": max(1, int(math.Ceil(float64(total)/float64(f.Limit)))), "page": f.Page, "limit": f.Limit,
	})
}

type historyFilter struct {
	Page, Limit                        int
	Search, PaymentStatus, ProductType string
}

func (h TokoAPI) history(ctx context.Context, userID int64, f historyFilter) ([]models.Transaction, int64, error) {
	q := h.Svc.Transactions().Where("user_id", userID)
	if s := strings.TrimSpace(f.PaymentStatus); s != "" {
		q = q.Where("payment_status", s)
	}
	if s := strings.TrimSpace(f.ProductType); s != "" {
		q = q.Where("product_type", s)
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		if len(s) > 100 {
			s = s[:100]
		}
		q = q.WhereContains(s, "order_id", "product_name", "customer_no", "buyer_sku_code")
	}
	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.OrderBy("-created_at").OrderBy("-id").Limit(f.Limit).Offset((f.Page - 1) * f.Limit).Get(ctx)
	return rows, total, err
}

// historyRow memakai kolom yang sama dengan SELECT di /api/history Next.
func historyRow(t models.Transaction) map[string]any {
	m := txMap(t)
	keep := map[string]bool{"id": true, "order_id": true, "product_name": true, "product_type": true, "customer_no": true,
		"buyer_sku_code": true, "gross_amount": true, "selling_price": true, "fee": true, "application_fee": true,
		"voucher_code": true, "voucher_discount": true, "payment_status": true, "digiflazz_status": true,
		"status_message": true, "payment_type": true, "payment_method_name": true, "provider": true,
		"created_at": true, "updated_at": true}
	for k := range m {
		if !keep[k] {
			delete(m, k)
		}
	}
	return m
}

// serviceForTx mencari layanan transaksi lewat kategorinya (produk tidak
// punya relasi langsung ke layanan), seperti /api/history/[order_id].
func serviceForTx(ctx context.Context, t models.Transaction) *models.Service {
	q := database.For[models.Service](database.Default())
	if t.CategoryID != nil {
		if s, err := q.Where("category_id", *t.CategoryID).OrderBy("id").First(ctx); err == nil {
			return &s
		}
	}
	if t.ProductID != nil {
		if p, err := database.For[models.Product](database.Default()).Find(ctx, *t.ProductID); err == nil {
			if s, err := q.Where("slug", p.Slug).First(ctx); err == nil {
				return &s
			}
		}
	}
	return nil
}

// HistoryDetail: GET /api/history/{order_id}. Pemilik mendapat data lengkap;
// pengunjung lain hanya status dan cara bayar tanpa data pribadi.
func (h TokoAPI) HistoryDetail(c *web.Context) error {
	t, err := h.Svc.LoadOrder(c.Context(), c.Param("order_id"))
	if err != nil {
		if database.IsNotFound(err) {
			return fail(c, 404, "data tidak ditemukan")
		}
		return fail(c, 500, "Gagal mengambil detail transaksi")
	}
	var data map[string]any
	if owns(c, currentUser(c), t) {
		data = txMap(t)
	} else {
		data = publicTx(t)
	}
	var svc any = web.Map{}
	if s := serviceForTx(c.Context(), t); s != nil {
		svc = s
	}
	resp := web.Map{"message": "Berhasil", "data": data, "service": svc}
	if code := deref(t.LastErrorCode); code != "" {
		resp["error_description"] = toko.ErrorDescription(code)
	}
	return c.JSON(200, resp)
}

// retryAllowed adalah kode error yang boleh diproses ulang dengan nomor baru.
var retryAllowed = []string{"54", "02"}

// RetryWithNumber: POST /api/transaction/{order_id}/retry-with-number.
func (h TokoAPI) RetryWithNumber(c *web.Context) error {
	t, status, msg := h.retryCheck(c, c.Param("order_id"))
	if status != 0 {
		if status == 409 {
			return c.JSON(400, web.Map{"error": "RC tidak bisa di-retry", "last_rc": deref(t.LastErrorCode), "allowed": retryAllowed})
		}
		return fail(c, status, msg)
	}
	no := readBody(c).Str("customer_no")
	if no == "" || len(no) > 100 {
		return fail(c, 400, "customer_no is required")
	}
	fresh, err := h.Svc.RetryWithNumber(c.Context(), t, no)
	if ce, ok := toko.IsCheckoutError(err); ok {
		return fail(c, ce.Status, ce.Message)
	} else if err != nil {
		return err
	}
	return c.JSON(200, web.Map{"message": "Nomor tujuan diperbarui, transaksi akan diproses ulang", "data": txMap(fresh)})
}

// retryCheck memeriksa hak dan status sebelum proses ulang. status 0 = boleh.
func (h TokoAPI) retryCheck(c *web.Context, orderID string) (models.Transaction, int, string) {
	u := currentUser(c)
	t, err := h.Svc.LoadOrder(c.Context(), orderID)
	if err != nil {
		return t, 404, "Transaction not found"
	}
	if u == nil && t.UserID != nil {
		return t, 401, "Unauthorized"
	}
	if !owns(c, u, t) {
		return t, 403, "Bukan transaksi anda"
	}
	if t.PaymentStatus != "settlement" {
		return t, 400, "Transaksi belum dibayar"
	}
	if t.DigiflazzStatus == "success" || t.DigiflazzStatus == "Sukses" {
		return t, 400, "Transaksi sudah berhasil"
	}
	if rc := deref(t.LastErrorCode); rc != "" && !slices.Contains(retryAllowed, rc) {
		return t, 409, ""
	}
	return t, 0, ""
}

// Expire: POST /transaction/{orderid}/expire, dipanggil halaman saat waktu
// bayar habis.
func (h TokoAPI) Expire(c *web.Context) error {
	u := currentUser(c)
	t, err := h.Svc.LoadOrder(c.Context(), c.Param("orderid"))
	if err != nil {
		return fail(c, 404, "Transaksi tidak ditemukan")
	}
	if !owns(c, u, t) {
		if u == nil {
			return fail(c, 401, "Unauthorized")
		}
		return fail(c, 403, "Bukan transaksi anda")
	}
	ok, err := h.Svc.ExpireOrder(c.Context(), t.OrderID)
	if err != nil {
		return err
	}
	if !ok {
		return c.JSON(400, web.Map{"success": false, "message": "Transaksi sudah tidak pending", "current_status": t.PaymentStatus})
	}
	return c.JSON(200, web.Map{"message": "Transaksi expired", "order_id": t.OrderID, "payment_status": "expired", "digiflazz_status": "Gagal"})
}

// ---- /api/me ----

func publicUser(u models.User) map[string]any {
	m := toMap(u)
	delete(m, "deleted_at")
	return m
}

// Me: GET /api/me.
func (h TokoAPI) Me(c *web.Context) error {
	u := currentUser(c)
	if u == nil {
		return fail(c, 401, "Unauthorized")
	}
	return c.JSON(200, web.Map{"success": true, "data": web.Map{"user": publicUser(*u)}})
}

// UpdateMe: PUT /api/me {name, no_hp, email, current_password, new_password}.
func (h TokoAPI) UpdateMe(c *web.Context) error {
	u := currentUser(c)
	if u == nil {
		return fail(c, 401, "Unauthorized")
	}
	b := readBody(c)
	vals := map[string]any{}
	if n := b.Str("name"); n != "" {
		if len([]rune(n)) > 100 {
			return fail(c, 400, "Nama terlalu panjang")
		}
		vals["name"] = n
	}
	if hp := b.Str("no_hp"); hp != "" {
		if len(hp) > 20 {
			return fail(c, 400, "Nomor HP terlalu panjang")
		}
		vals["no_hp"] = hp
	}
	if e := strings.ToLower(b.Str("email")); e != "" && e != u.Email {
		if _, err := mail.ParseAddress(e); err != nil || len(e) > 255 {
			return fail(c, 400, "Format email tidak valid")
		}
		if n, _ := models.Users().WithTrashed().Where("email", e).Where("id", "!=", u.ID).Count(c.Context()); n > 0 {
			return fail(c, 400, "Email sudah digunakan")
		}
		vals["email"], vals["email_verified"] = e, false
	}
	if np := b.Str("new_password"); np != "" {
		cur := b.Str("current_password")
		if cur == "" {
			return fail(c, 400, "Password saat ini wajib diisi")
		}
		if wait := h.Guard.AllowUser(c); wait > 0 {
			return fail(c, 429, PesanTunggu(wait))
		}
		if !auth.Check(u.Password, cur) {
			return fail(c, 400, "Password saat ini salah")
		}
		h.Guard.PassedUser(c)
		if msg := models.PasswordError(np); msg != "" {
			return fail(c, 400, msg)
		}
		hash, err := auth.Hash(np)
		if err != nil {
			return err
		}
		vals["password"] = hash
	}
	if len(vals) > 0 {
		if _, err := models.Users().Where("id", u.ID).Update(c.Context(), vals); err != nil {
			return err
		}
		if vals["password"] != nil {
			if err := logoutOthers(c, h.App.DB); err != nil {
				return err
			}
		}
	}
	fresh, err := models.Users().Find(c.Context(), u.ID)
	if err != nil {
		return err
	}
	return c.JSON(200, web.Map{"success": true, "data": web.Map{"message": "Profil berhasil diperbarui", "user": publicUser(fresh)}})
}

// ---- pembantu ----

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func toMapRaw(raw []byte) map[string]any {
	m := map[string]any{}
	if len(raw) > 0 && raw[0] == '{' {
		_ = json.Unmarshal(raw, &m)
	}
	return m
}

func jsonValue(raw []byte) any {
	var v any
	if len(raw) == 0 || json.Unmarshal(raw, &v) != nil {
		return nil
	}
	return v
}

// orderUntil adalah batas waktu bayar (ipaymu_expiry/midtrans_expiry atau
// expiredAt di ipaymu_response).
func orderUntil(t models.Transaction) *time.Time {
	if exp := toko.PayExpiry(t); exp != nil {
		return exp
	}
	if t.IpaymuResponse != nil {
		m := toMapRaw([]byte(*t.IpaymuResponse))
		if s, ok := m["expiredAt"].(string); ok {
			if at, err := time.Parse(time.RFC3339, s); err == nil {
				return &at
			}
		}
	}
	return nil
}
