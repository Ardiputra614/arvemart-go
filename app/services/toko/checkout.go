package toko

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/aidipay"
	"arvemart-go/app/services/payment"
	"arvemart-go/app/services/wa"
)

// Body adalah JSON permintaan yang dibaca longgar: angka boleh dikirim
// sebagai teks, seperti route.ts di Next yang memakai Number(...).
type Body map[string]any

// Str mengambil nilai teks yang sudah dirapikan.
func (b Body) Str(k string) string {
	switch v := b[k].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

// Num mengambil angka; nilai yang tidak bisa dibaca menjadi 0.
func (b Body) Num(k string) float64 {
	switch v := b[k].(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0
		}
		return v
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return f
		}
	}
	return 0
}

// Int mengambil bilangan bulat.
func (b Body) Int(k string) int64 { return int64(math.Floor(b.Num(k))) }

// Bool membaca nilai benar/salah seperti !!value di JavaScript.
func (b Body) Bool(k string) bool {
	switch v := b[k].(type) {
	case bool:
		return v
	case float64:
		return v != 0
	case string:
		return v != "" && v != "0" && v != "false"
	}
	return false
}

// CheckoutError adalah kesalahan yang ditampilkan ke pembeli dengan status HTTP.
type CheckoutError struct {
	Status  int
	Message string
}

func (e *CheckoutError) Error() string { return e.Message }

func bad(msg string) error { return &CheckoutError{Status: 400, Message: msg} }

// Order adalah transaksi yang dibuat checkout.
type Order struct {
	Transaction models.Transaction
	PaymentURL  string
}

// Quote adalah rincian harga yang dihitung server dari produk, metode
// bayar, biaya aplikasi dan voucher. Harga dari browser tidak dipercaya.
type Quote struct {
	Product      models.Product
	Method       models.PaymentMethod
	Quantity     int
	Selling      float64
	Purchase     float64
	Fee          float64
	AppFee       float64
	Discount     float64
	Gross        float64
	VoucherCode  string
	voucherFound *models.Voucher
	Bill         *aidipay.Bill // hanya tagihan AidiPay
	Rute         *rute         // provider yang dipakai
}

// hargaTagihan mengisi harga tagihan AidiPay dari cek tagihan saat itu juga;
// harga dari browser tidak dipercaya.
func (s *Service) hargaTagihan(ctx context.Context, q *Quote, b Body) error {
	if !IsBill(q.Product) {
		return nil
	}
	if b.Str("voucher_code") != "" && b.Num("voucher_discount") > 0 {
		return bad("Voucher tidak berlaku untuk bayar tagihan")
	}
	bill, err := s.CekTagihan(ctx, q.Product, NomorHP(q.Product, b.Str("customer_no")))
	if err != nil {
		return err
	}
	q.Bill, q.Selling, q.Purchase = &bill, bill.Price(), math.Round(bill.Final)
	return nil
}

// ApplicationFee membaca biaya layanan dari profil aplikasi (teks di DB).
func ApplicationFee(p models.ProfilAplikasi) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(p.ApplicationFee), 64)
	if err != nil || f < 0 || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}

// produkUji mengenali barang percobaan dari katalog provider, misalnya
// "Z - TEST API" atau "172 Diamonds Tested".
var produkUji = regexp.MustCompile(`(?i)\btest(ed|ing)?\b|jangan (di ?)?order`)

// Sellable memberi tahu apakah produk boleh dibeli. Barang percobaan tidak
// pernah dijual.
func Sellable(p models.Product) bool {
	return p.BuyerProductStatus && p.SellerProductStatus && p.IsActive && !p.Gangguan && !produkUji.MatchString(p.ProductName)
}

// DalamBatasModal memberi tahu apakah harga modal produk masih di bawah batas
// yang diatur admin di Profil Aplikasi (0 berarti tanpa batas). Tagihan
// pascabayar tidak dibatasi karena nilainya baru diketahui saat dicek.
func DalamBatasModal(p models.Product, batas int64) bool {
	return batas <= 0 || p.ProductType == SyncPostpaid || p.Price <= batas
}

// findProduct mencari produk dari product_id/id, atau buyer_sku_code.
func (s *Service) findProduct(ctx context.Context, b Body) (models.Product, error) {
	q := database.For[models.Product](s.DB)
	id := b.Int("product_id")
	if id <= 0 {
		id = b.Int("id")
	}
	var p models.Product
	var err error
	switch {
	case id > 0:
		p, err = q.Find(ctx, id)
	case b.Str("buyer_sku_code") != "":
		p, err = q.Where("buyer_sku_code", b.Str("buyer_sku_code")).First(ctx)
	default:
		return p, bad("Invalid request")
	}
	if database.IsNotFound(err) {
		return p, bad("Produk tidak ditemukan")
	}
	if err != nil {
		return p, err
	}
	if !Sellable(p) || !DalamBatasModal(p, models.Profil(ctx).BatasHargaModal) {
		return p, bad("Produk sedang tidak tersedia")
	}
	return p, nil
}

func (s *Service) findMethod(ctx context.Context, b Body) (models.PaymentMethod, error) {
	q := database.For[models.PaymentMethod](s.DB).Where("is_active", true)
	var m models.PaymentMethod
	var err error
	if id := b.Int("payment_method_id"); id > 0 {
		m, err = q.Where("id", id).First(ctx)
	} else if code := b.Str("payment_method_code"); code != "" {
		m, err = q.Where("code", code).First(ctx)
	} else {
		m, err = q.Where("name", b.Str("payment_method_name")).First(ctx)
	}
	if database.IsNotFound(err) || (err == nil && m.Type == TypeCardIntl && !s.Midtrans().Configured()) {
		return m, bad("Metode pembayaran tidak tersedia")
	}
	return m, err
}

// Quote menghitung harga pesanan dari data di database.
func (s *Service) Quote(ctx context.Context, b Body) (Quote, error) {
	var q Quote
	p, err := s.findProduct(ctx, b)
	if err != nil {
		return q, err
	}
	m, err := s.findMethod(ctx, b)
	if err != nil {
		return q, err
	}
	q.Product, q.Method, q.Quantity = p, m, 1
	// Sosmed dipesan per unit dengan batas min..max dari katalog.
	if p.ProductType == SyncSocialMedia {
		minQ := max(1, p.MinQuantity)
		maxQ := max(minQ, p.MaxQuantity)
		qty := int(b.Int("quantity"))
		if qty < minQ || qty > maxQ {
			return q, bad("Jumlah pesanan harus antara " + strconv.Itoa(minQ) + " dan " + strconv.Itoa(maxQ))
		}
		q.Quantity = qty
	}
	q.Selling = float64(p.SellingPrice) * float64(q.Quantity)
	q.Purchase = float64(p.Price) * float64(q.Quantity)
	if err := s.hargaTagihan(ctx, &q, b); err != nil {
		return q, err
	}
	q.Fee = math.Round(PaymentFee(m, q.Selling)*100) / 100
	q.AppFee = ApplicationFee(models.Profil(ctx))
	q.Gross = q.Selling + q.Fee + q.AppFee
	return q, nil
}

// cleanPhone menerima digit dengan + di depan, paling banyak 20 karakter.
func validPhone(p string) bool {
	if p == "" || len(p) > 20 {
		return false
	}
	for i, r := range p {
		if (r < '0' || r > '9') && !(i == 0 && r == '+') {
			return false
		}
	}
	return true
}

// Checkout membuat transaksi pembeli: hitung harga di server, pakai
// voucher, buat pembayaran lewat gateway aktif (iPaymu atau Midtrans,
// PAYMENT_GATEWAY), simpan transaksi dan kirim WA
// "pembayaran pending". userID 0 berarti tamu.
func (s *Service) Checkout(ctx context.Context, b Body, userID int64, baseURL string) (Order, error) {
	customerNo := b.Str("customer_no")
	if b.Str("product_name") == "" || customerNo == "" || b.Str("payment_method_name") == "" {
		return Order{}, bad("Invalid request")
	}
	if len(customerNo) > 100 {
		return Order{}, bad("Nomor tujuan terlalu panjang")
	}
	waPembeli := b.Str("wa_pembeli")
	if v, ok := NormalisasiWA("", waPembeli); ok {
		waPembeli, b["wa_pembeli"] = v, v
	}
	if waPembeli != "" && !validPhone(waPembeli) {
		return Order{}, bad("Nomor WhatsApp tidak valid")
	}
	email := b.Str("email")
	if email != "" {
		if _, err := mail.ParseAddress(email); err != nil || len(email) > 255 {
			return Order{}, bad("Email tidak valid")
		}
	}
	name := b.Str("customer_name")
	if len([]rune(name)) > 255 {
		return Order{}, bad("Nama terlalu panjang")
	}
	q, err := s.Quote(ctx, b)
	if err != nil {
		return Order{}, err
	}
	if err := cekNomorSeluler(q.Product, customerNo); err != nil {
		return Order{}, err
	}
	// Produk tanpa harga jual (misalnya ditambah manual dan belum diberi
	// harga) akan dikirim provider walau pembeli hanya membayar biaya.
	if q.Bill == nil && q.Selling <= 0 {
		return Order{}, bad("Produk sedang tidak tersedia")
	}
	if q.Bill != nil && s.TagihanDitutup() {
		return Order{}, bad("Pembayaran tagihan belum dibuka")
	}
	// Saldo kurang ditolak sebelum membuat tagihan di gateway; dicek sekali
	// lagi, terkunci, saat transaksi disimpan.
	if err := s.pilihRute(ctx, &q); err != nil {
		return Order{}, err
	}
	if q.provider() != ProviderAidiPay {
		if err := s.cekSaldo(ctx, s.DB, q.Purchase); err != nil {
			return Order{}, err
		}
	}
	cardIntl := q.Method.Type == TypeCardIntl
	gateway := s.ActiveGateway()
	if cardIntl {
		gateway = GatewayMidtrans // pembeli luar negeri: kartu internasional lewat Midtrans
	}
	client := s.IPaymu()
	var mt *payment.Midtrans
	var tp *payment.Tripay
	var ap *payment.AidiPay
	switch gateway {
	case GatewayMidtrans:
		mt = s.Midtrans()
		if !mt.Configured() {
			return Order{}, &CheckoutError{Status: 500, Message: belumDiatur[GatewayMidtrans]}
		}
	case GatewayAidiPay:
		ap = s.AidiPay()
		if !ap.Configured() {
			return Order{}, &CheckoutError{Status: 500, Message: belumDiatur[GatewayAidiPay]}
		}
	case GatewayTripay:
		tp = s.Tripay()
		if !tp.Configured() {
			return Order{}, &CheckoutError{Status: 500, Message: belumDiatur[GatewayTripay]}
		}
	default:
		if !client.Configured() {
			return Order{}, &CheckoutError{Status: 500, Message: belumDiatur[GatewayIPaymu]}
		}
	}
	// Voucher dipakai hanya jika pembeli sudah menerapkannya di halaman.
	if code := b.Str("voucher_code"); code != "" && b.Num("voucher_discount") > 0 {
		v, d, err := UseVoucher(ctx, s.DB, code, q.Gross, s.Now().UTC())
		if err != nil {
			if IsVoucherError(err) {
				return Order{}, bad(err.Error())
			}
			return Order{}, err
		}
		q.VoucherCode, q.Discount, q.voucherFound = v.Code, d, &v
	}
	q.Gross = math.Max(0, q.Gross-q.Discount)

	orderID := NewOrderID(s.Now())
	var pay bayar
	var tpay tripayPayment
	var apay payment.Payment
	switch {
	case ap != nil:
		apay, err = s.createAidiPayPayment(ctx, ap, q, b, orderID, baseURL)
		pay = bayar{url: apay.URL, expiry: s.batasBayar(apay, 24*time.Hour)}
	case tp != nil:
		tpay, err = s.createTripayPayment(ctx, tp, q, b, orderID, baseURL)
		pay = bayar{url: tpay.pay.URL, expiry: tpay.expiry}
		if pay.url != "" && slices.Contains([]string{"bank_transfer", "qris", "cstore"}, q.Method.Type) &&
			(tpay.pay.Code != "" || tpay.pay.QR != "") {
			pay.url = "" // kode bayar atau QR tampil di halaman toko
		}
	case mt != nil:
		pay, err = s.createMidtransPayment(ctx, mt, q, b, orderID, baseURL)
	default:
		pay, err = s.createPayment(ctx, client, q, b, orderID, baseURL)
	}
	if err != nil {
		s.returnVoucher(ctx, q)
		if ce, ok := IsCheckoutError(err); ok {
			return Order{}, ce
		}
		if errors.Is(err, payment.ErrUnreachable) {
			// gangguan jaringan: alamat server gateway tidak ditampilkan
			s.Log.Warn("gateway pembayaran tidak dapat dihubungi", "gateway", gateway, "order", orderID, "error", err)
			return Order{}, &CheckoutError{Status: 502, Message: "Layanan pembayaran tidak dapat dihubungi, coba lagi"}
		}
		return Order{}, &CheckoutError{Status: 500, Message: err.Error()}
	}
	t := s.newTransaction(b, q, orderID, userID)
	t.PaymentStatus = "pending"
	t.PaymentType = strPtr(q.Method.Type)
	t.PaymentMethodName = strPtr(q.Method.Name)
	t.PaymentMethodCode = strPtr(q.Method.Code)
	switch {
	case ap != nil:
		fillAidiPay(&t, apay)
	case tp != nil:
		tpay.fill(&t)
	case mt != nil:
		pay.fillMidtrans(&t, orderID)
	default:
		t.IpaymuPaymentURL = fit255(pay.url)
		t.IpaymuSessionID = fit255(pay.session)
		t.IpaymuVa = fit255(pay.va)
		t.IpaymuQRString = fit255(pay.qr)
		t.IpaymuReference = fit255(pay.trxCode)
		t.IpaymuExpiry = pay.expiry
		t.IpaymuResponse = strPtr(pay.json())
	}
	t.CreatedByRole = strPtr("user")
	if err := s.simpanDenganTahanan(ctx, &t, s.batasTahan(t)); err != nil {
		s.returnVoucher(ctx, q)
		return Order{}, err
	}
	s.Publish(t)
	if waPembeli != "" {
		expiry := ""
		if pay.expiry != nil {
			expiry = pay.expiry.In(s.Loc).Format("02/01/2006, 15.04.05")
		}
		info := txInfo(t)
		// Pembeli diarahkan ke halaman pesanan di toko (ada kode bayar, QR atau
		// tombol Bayar), bukan langsung ke gateway. Hanya APP_URL yang dipakai,
		// bukan host dari permintaan.
		link := pay.url
		if s.BaseURL != "" {
			link = s.BaseURL + "/history/" + url.PathEscape(orderID)
		}
		s.Go(func(ctx context.Context) {
			_ = s.WA.Send(ctx, waPembeli, wa.PendingText(info, link, expiry), "arvemart:"+orderID+":pending")
		})
	}
	return Order{Transaction: t, PaymentURL: pay.url}, nil
}

// CheckoutCash membuat transaksi admin yang langsung lunas (payment_type
// cash) lalu memprosesnya. Hanya untuk superadmin.
//
// hargaCustom adalah harga jual pilihan admin untuk seluruh pesanan (belum
// termasuk biaya aplikasi); 0 berarti harga produk. Sengaja bukan bagian Body,
// supaya kiriman toko tidak bisa mengisinya.
func (s *Service) CheckoutCash(ctx context.Context, b Body, adminID int64, hargaCustom float64) (models.Transaction, error) {
	if b.Str("product_name") == "" || b.Str("customer_no") == "" {
		return models.Transaction{}, bad("Invalid request")
	}
	// Topup admin dipakai untuk menguji AidiPay berzona (zona.go).
	ctx = UjiAdmin(ctx)
	if b.Str("payment_method_name") == "" {
		b["payment_method_name"] = "CASH"
	}
	p, err := s.findProduct(ctx, b)
	if err != nil {
		return models.Transaction{}, err
	}
	if err := cekNomorSeluler(p, b.Str("customer_no")); err != nil {
		return models.Transaction{}, err
	}
	q := Quote{Product: p, Quantity: 1}
	if p.ProductType == SyncSocialMedia {
		q.Quantity = int(min(max(b.Int("quantity"), int64(max(1, p.MinQuantity))), int64(max(1, p.MaxQuantity, p.MinQuantity))))
	}
	q.Selling = float64(p.SellingPrice) * float64(q.Quantity)
	q.Purchase = float64(p.Price) * float64(q.Quantity)
	if err := s.hargaTagihan(ctx, &q, b); err != nil {
		return models.Transaction{}, err
	}
	if err := s.pilihRute(ctx, &q); err != nil {
		return models.Transaction{}, err
	}
	// Dipasang setelah rute dipilih: harga custom tidak mengubah provider.
	if hargaCustom > 0 {
		// Tagihan yang dijual di bawah biayanya ditolak saat diproses.
		if q.Bill != nil && hargaCustom < q.Purchase {
			return models.Transaction{}, bad("Harga custom tagihan ini minimal Rp" + wa.Rupiah(q.Purchase))
		}
		q.Selling = hargaCustom
	}
	q.Fee = math.Max(0, b.Num("fee"))
	q.AppFee = math.Max(0, b.Num("application_fee"))
	q.Gross = q.Selling + q.Fee + q.AppFee
	if code := b.Str("voucher_code"); code != "" && b.Num("voucher_discount") > 0 {
		v, d, err := UseVoucher(ctx, s.DB, code, q.Gross, s.Now().UTC())
		if err != nil {
			if IsVoucherError(err) {
				return models.Transaction{}, bad(err.Error())
			}
			return models.Transaction{}, err
		}
		q.VoucherCode, q.Discount, q.voucherFound = v.Code, d, &v
	}
	q.Gross = math.Max(0, q.Gross-q.Discount)
	t := s.newTransaction(b, q, NewOrderID(s.Now()), b.Int("user_id"))
	t.PaymentType = strPtr("cash")
	t.PaymentMethodName = strPtr("CASH")
	t.PaymentStatus = "settlement"
	t.StatusMessage = strPtr("Pembayaran cash admin")
	t.IsAdmin = true
	t.CreatedBy = &adminID
	t.CreatedByRole = strPtr("admin")
	t.AdminNote = strPtr(b.Str("admin_note"))
	now := s.Now().UTC()
	t.PaidAt = &now
	safety := now.Add(SafetyRetry)
	t.NextRetryAt = &safety
	if err := s.simpanDenganTahanan(ctx, &t, now.Add(holdPaid)); err != nil {
		s.returnVoucher(ctx, q)
		return t, err
	}
	s.Publish(t)
	s.Dispatch(ctx, t.ID, 0)
	return t, nil
}

func (s *Service) newTransaction(b Body, q Quote, orderID string, userID int64) models.Transaction {
	p := q.Product
	profit := q.Selling - q.Purchase - q.Fee
	t := models.Transaction{
		ProductID: &p.ID, ProductName: strPtr(p.ProductName), ProductType: strPtr(p.ProductType),
		Quantity: q.Quantity, CustomerNo: NomorHP(p, b.Str("customer_no")), BuyerSKUCode: p.BuyerSKUCode, OrderID: orderID,
		GrossAmount: q.Gross, SellingPrice: q.Selling, PurchasePrice: q.Purchase,
		DigiflazzStatus: "pending", WaPembeli: b.Str("wa_pembeli"), Email: strPtr(b.Str("email")),
		CustomerName: strPtr(b.Str("customer_name")), Fee: q.Fee, MerchantFee: q.Fee, ApplicationFee: q.AppFee,
		Profit:      &profit,
		VoucherCode: strPtr(q.VoucherCode), VoucherDiscount: q.Discount,
	}
	t.Provider, t.ProviderName = q.provider(), strPtr(namaProvider(q.provider()))
	if q.VoucherCode != "" {
		held := true
		t.VoucherHeld = &held
	}
	if q.Rute != nil {
		t.BuyerSKUCode, t.ProductType = q.Rute.SKU, strPtr(q.Rute.ProductType)
	}
	if q.Bill != nil {
		if q.Bill.Name != "" {
			t.CustomerName = strPtr(q.Bill.Name)
		}
		raw, _ := json.Marshal(apRequest{BillAmount: int64(math.Round(q.Bill.Amount)), Period: q.Bill.PeriodText()})
		t.DigiflazzRequest = strPtr(string(raw))
	}
	if userID > 0 {
		t.UserID = &userID
	}
	if c := b.Int("category_id"); c > 0 {
		t.CategoryID = &c
	}
	t.CategoryName = strPtr(b.Str("category_name"))
	return t
}

func (s *Service) returnVoucher(ctx context.Context, q Quote) {
	if q.voucherFound == nil {
		return
	}
	if err := ReleaseVoucher(context.WithoutCancel(ctx), s.DB, q.voucherFound.ID); err != nil {
		s.Log.Warn("gagal mengembalikan kuota voucher", "voucher", q.voucherFound.Code, "error", err)
	}
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// bayar adalah hasil pembuatan pembayaran yang disimpan di pesanan.
type bayar struct {
	url, session, va, qr, trxCode, ref string
	expiry                             *time.Time
	// Khusus Midtrans: jenis pembayaran, token Snap dan jawaban asli.
	mtType, snapToken string
	raw               json.RawMessage
}

func (p bayar) json() string {
	var exp any
	if p.expiry != nil {
		exp = p.expiry.Format(time.RFC3339)
	}
	b, _ := json.Marshal(map[string]any{
		"sessionId": p.session, "referenceId": p.ref, "vaNumber": p.va, "qrString": p.qr,
		"trxCode": p.trxCode, "paymentUrl": p.url, "expiredAt": exp,
	})
	return string(b)
}

// createPayment membuat pembayaran iPaymu sesuai jenis metode: VA, QRIS,
// gerai retail (cstore) atau redirect untuk e-wallet dan lainnya.
func (s *Service) createPayment(ctx context.Context, c *payment.IPaymu, q Quote, b Body, orderID, baseURL string) (bayar, error) {
	p, err := c.Create(ctx, gatewayOrder(q, b, orderID, baseURL, "ipaymu"))
	if errors.Is(err, payment.ErrMethod) {
		return bayar{}, bad("Invalid payment channel for " + strings.ReplaceAll(q.Method.Type, "bank_transfer", "VA"))
	}
	if err != nil {
		return bayar{}, err
	}
	out := bayar{session: p.ID, ref: orderID, expiry: p.ExpiresAt}
	switch q.Method.Type {
	case "bank_transfer":
		out.va = p.Code
	case "cstore":
		out.trxCode = p.Code
	case "qris":
		if out.qr = p.QR; out.qr == "" {
			out.qr = p.URL
		}
	default:
		out.url = p.URL
	}
	return out, nil
}

// IsCheckoutError memberi tahu apakah err adalah kesalahan untuk pembeli.
func IsCheckoutError(err error) (*CheckoutError, bool) {
	var ce *CheckoutError
	ok := errors.As(err, &ce)
	return ce, ok
}

// fit255 mengisi kolom VARCHAR(255) lama. Nilai yang lebih panjang (QRIS
// bisa melebihi 255 karakter) tidak disimpan di kolom supaya INSERT tidak
// ditolak database; nilai lengkapnya tetap ada di ipaymu_response dan
// dibaca lewat QRString.
func fit255(v string) *string {
	if v == "" || len(v) > 255 {
		return nil
	}
	return &v
}

// QRString mengembalikan string QRIS transaksi: dari kolom ipaymu_qr_string
// atau midtrans_qr_string, atau dari jawaban gateway bila terlalu panjang
// untuk kolom itu.
func QRString(t models.Transaction) string {
	if IsAidiPay(t) {
		return deref(t.AidiPayQRString)
	}
	if IsTripay(t) {
		return deref(t.TripayQRString)
	}
	if IsMidtrans(t) {
		return midtransQR(t)
	}
	if t.IpaymuQRString != nil && *t.IpaymuQRString != "" {
		return *t.IpaymuQRString
	}
	if t.IpaymuResponse == nil {
		return ""
	}
	var r struct {
		QR string `json:"qrString"`
	}
	_ = json.Unmarshal([]byte(*t.IpaymuResponse), &r)
	return r.QR
}
