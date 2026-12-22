package toko

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/ipaymu"
	"arvemart-go/app/services/midtrans"
	"arvemart-go/app/services/tripay"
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
}

// ApplicationFee membaca biaya layanan dari profil aplikasi (teks di DB).
func ApplicationFee(p models.ProfilAplikasi) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(p.ApplicationFee), 64)
	if err != nil || f < 0 || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}

// Sellable memberi tahu apakah produk boleh dibeli.
func Sellable(p models.Product) bool {
	return p.BuyerProductStatus && p.SellerProductStatus && p.IsActive && !p.Gangguan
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
	if !Sellable(p) {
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
	cardIntl := q.Method.Type == TypeCardIntl
	gateway := s.ActiveGateway()
	if cardIntl {
		gateway = GatewayMidtrans // pembeli luar negeri: kartu internasional lewat Midtrans
	}
	client := s.IPaymu()
	var mt *midtrans.Client
	var tp *tripay.Client
	switch gateway {
	case GatewayMidtrans:
		mt = s.Midtrans()
		if !mt.Configured() {
			return Order{}, &CheckoutError{Status: 500, Message: midtrans.ErrNotConfigured.Error()}
		}
	case GatewayTripay:
		tp = s.Tripay()
		if !tp.Configured() {
			return Order{}, &CheckoutError{Status: 500, Message: tripay.ErrNotConfigured.Error()}
		}
	default:
		if !client.Configured() {
			return Order{}, &CheckoutError{Status: 500, Message: ipaymu.ErrNotConfigured.Error()}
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
	var pay payment
	var tpay tripayPayment
	switch {
	case tp != nil:
		tpay, err = s.createTripayPayment(ctx, tp, q, b, orderID, baseURL)
		pay = payment{url: tpay.paymentURL(), expiry: tpay.expiry}
		if pay.url != "" && slices.Contains([]string{"bank_transfer", "qris", "cstore"}, q.Method.Type) &&
			(tpay.tx.PayCode != "" || tpay.tx.QRString != "") {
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
		var ue *url.Error
		if errors.As(err, &ue) || errors.Is(err, context.DeadlineExceeded) {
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
	if err := s.Transactions().Create(ctx, &t); err != nil {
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
		s.Go(func(ctx context.Context) {
			_ = s.WA.Send(ctx, waPembeli, wa.PendingText(info, pay.url, expiry), "arvemart:"+orderID+":pending")
		})
	}
	return Order{Transaction: t, PaymentURL: pay.url}, nil
}

// CheckoutCash membuat transaksi admin yang langsung lunas (payment_type
// cash) lalu memprosesnya. Hanya untuk superadmin.
func (s *Service) CheckoutCash(ctx context.Context, b Body, adminID int64) (models.Transaction, error) {
	if b.Str("product_name") == "" || b.Str("customer_no") == "" {
		return models.Transaction{}, bad("Invalid request")
	}
	if b.Str("payment_method_name") == "" {
		b["payment_method_name"] = "CASH"
	}
	p, err := s.findProduct(ctx, b)
	if err != nil {
		return models.Transaction{}, err
	}
	q := Quote{Product: p, Quantity: 1}
	if p.ProductType == SyncSocialMedia {
		q.Quantity = int(min(max(b.Int("quantity"), int64(max(1, p.MinQuantity))), int64(max(1, p.MaxQuantity, p.MinQuantity))))
	}
	q.Selling = float64(p.SellingPrice) * float64(q.Quantity)
	q.Purchase = float64(p.Price) * float64(q.Quantity)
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
		q.VoucherCode, q.Discount = v.Code, d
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
	if err := s.Transactions().Create(ctx, &t); err != nil {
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
		Quantity: q.Quantity, CustomerNo: b.Str("customer_no"), BuyerSKUCode: p.BuyerSKUCode, OrderID: orderID,
		GrossAmount: q.Gross, SellingPrice: q.Selling, PurchasePrice: q.Purchase,
		DigiflazzStatus: "pending", WaPembeli: b.Str("wa_pembeli"), Email: strPtr(b.Str("email")),
		CustomerName: strPtr(b.Str("customer_name")), Fee: q.Fee, MerchantFee: q.Fee, ApplicationFee: q.AppFee,
		ProviderName: strPtr("VIPayment"), Provider: "vipreseller", Profit: &profit,
		VoucherCode: strPtr(q.VoucherCode), VoucherDiscount: q.Discount,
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

type payment struct {
	url, session, va, qr, trxCode, ref string
	expiry                             *time.Time
	// Khusus Midtrans: jenis pembayaran, token Snap dan jawaban asli.
	mtType, snapToken string
	raw               json.RawMessage
}

func (p payment) json() string {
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
func (s *Service) createPayment(ctx context.Context, c *ipaymu.Client, q Quote, b Body, orderID, baseURL string) (payment, error) {
	amount := int64(math.Round(q.Gross))
	name := b.Str("customer_name")
	phone := ipaymu.Phone(b.Str("wa_pembeli"))
	email := b.Str("email")
	notify := baseURL + "/api/webhook/ipaymu"
	product := q.Product.ProductName
	direct := func(method, channel string, withExpiry bool) map[string]any {
		pl := map[string]any{
			"name": name, "phone": phone, "amount": amount, "paymentMethod": method, "paymentChannel": channel,
			"notifyUrl": notify, "referenceId": orderID,
			"product": []string{product}, "qty": []int{1}, "price": []int64{amount},
		}
		if withExpiry {
			pl["expired"], pl["expiredType"] = 24, "hours"
		}
		if email != "" {
			pl["email"] = email
		}
		return pl
	}
	var p payment
	switch q.Method.Type {
	case "bank_transfer":
		ch := ipaymu.Channel(q.Method.Code)
		if ch == "" {
			return p, bad("Invalid payment channel for VA")
		}
		d, err := c.Call(ctx, "/payment/direct", direct("va", ch, true))
		if err != nil {
			return p, err
		}
		p.session, p.va, p.ref = d.String("TransactionId"), d.String("PaymentNo"), d.String("ReferenceId")
		p.expiry = ipaymu.ParseExpiry(d.String("Expired"), s.Loc)
	case "qris":
		d, err := c.Call(ctx, "/payment/direct", direct("qris", "mpm", false))
		if err != nil {
			return p, err
		}
		p.session, p.qr, p.ref = d.String("TransactionId"), d.String("QrString"), d.String("ReferenceId")
		if p.qr == "" {
			p.qr = d.String("Url")
		}
		p.expiry = ipaymu.ParseExpiry(d.String("Expired"), s.Loc)
	case "cstore":
		ch := ipaymu.Channel(q.Method.Code)
		if ch == "" {
			return p, bad("Invalid payment channel for cstore")
		}
		d, err := c.Call(ctx, "/payment/direct", direct("cstore", ch, true))
		if err != nil {
			return p, err
		}
		p.session, p.trxCode, p.ref = d.String("TransactionId"), d.String("PaymentNo"), d.String("ReferenceId")
		p.expiry = ipaymu.ParseExpiry(d.String("Expired"), s.Loc)
	default:
		pl := map[string]any{
			"product": []string{product}, "qty": []int{1}, "price": []int64{amount},
			"returnUrl": baseURL + "/history/" + orderID, "cancelUrl": baseURL + "/history/" + orderID,
			"notifyUrl": notify, "referenceId": orderID, "buyerName": name, "buyerPhone": phone,
			"paymentMethod": "redirect", "paymentChannel": ipaymu.Channel(q.Method.Code),
		}
		if email != "" {
			pl["buyerEmail"] = email
		}
		d, err := c.Call(ctx, "/payment/", pl)
		if err != nil {
			return p, err
		}
		p.url, p.session, p.ref = d.String("Url"), d.String("SessionID"), d.String("ReferenceId")
		p.expiry = ipaymu.ParseExpiry(d.String("Expired"), s.Loc)
	}
	return p, nil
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
