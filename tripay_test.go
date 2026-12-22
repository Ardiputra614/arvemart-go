package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
	"arvemart-go/app/services/tripay"
)

const (
	tpKey      = "DEV-TESAPIKEY"
	tpPrivate  = "priv-TES-12345"
	tpMerchant = "T9999"
)

type tpTx struct {
	merchantRef, method, status string
	amount, feeCustomer         int64
}

// fakeTripay meniru API Tripay: create closed payment dan detail transaksi.
type fakeTripay struct {
	mu        sync.Mutex
	srv       *httptest.Server
	creates   []map[string]any
	tx        map[string]*tpTx // reference -> transaksi
	seq       int
	detailErr bool
	failMsg   string // create ditolak dengan pesan ini
	badAuth   int
}

func newFakeTripay(t *testing.T) *fakeTripay {
	f := &fakeTripay{tx: map[string]*tpTx{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+tpKey {
			f.badAuth++
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"success":false,"message":"Invalid API Key"}`))
			return
		}
		switch {
		case r.Method == "POST" && r.URL.Path == "/transaction/create":
			raw, _ := io.ReadAll(r.Body)
			var b map[string]any
			_ = json.Unmarshal(raw, &b)
			f.creates = append(f.creates, b)
			ref, _ := b["merchant_ref"].(string)
			amount := int64(b["amount"].(float64))
			if b["signature"] != tripay.Signature(tpMerchant, ref, amount, tpPrivate) {
				w.WriteHeader(400)
				_, _ = w.Write([]byte(`{"success":false,"message":"Invalid signature"}`))
				return
			}
			if f.failMsg != "" {
				w.WriteHeader(400)
				_, _ = fmt.Fprintf(w, `{"success":false,"message":%q}`, f.failMsg)
				return
			}
			f.seq++
			reference := fmt.Sprintf("DEV-T%05d", f.seq)
			method := b["method"].(string)
			f.tx[reference] = &tpTx{merchantRef: ref, method: method, status: "UNPAID", amount: amount}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "message": "", "data": f.data(reference)})
		case r.Method == "GET" && r.URL.Path == "/transaction/detail":
			if f.detailErr {
				w.WriteHeader(500)
				_, _ = w.Write([]byte(`{"success":false,"message":"Server error"}`))
				return
			}
			reference := r.URL.Query().Get("reference")
			if _, ok := f.tx[reference]; !ok {
				w.WriteHeader(404)
				_, _ = w.Write([]byte(`{"success":false,"message":"Transaksi tidak ditemukan"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "message": "", "data": f.data(reference)})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// data adalah isi "data" Tripay untuk reference (dipanggil dengan kunci).
func (f *fakeTripay) data(reference string) map[string]any {
	x := f.tx[reference]
	d := map[string]any{"reference": reference, "merchant_ref": x.merchantRef, "payment_method": x.method, "status": x.status,
		"amount": x.amount + x.feeCustomer, "fee_customer": x.feeCustomer, "fee_merchant": 750,
		"checkout_url": "https://tripay.co.id/checkout/" + reference, "expired_time": 4070908800}
	switch {
	case strings.HasSuffix(x.method, "VA"):
		d["pay_code"] = "880812345678"
	case x.method == "ALFAMART" || x.method == "INDOMARET":
		d["pay_code"] = "TPY12345"
	case strings.HasPrefix(x.method, "QRIS"):
		d["qr_string"] = "00020101021226670016COM.NOBUBANK.WWW" + strings.Repeat("7", 280)
	case x.method == "OVO" || x.method == "DANA" || x.method == "SHOPEEPAY":
		d["pay_url"] = "https://tripay.co.id/ewallet/" + reference
	}
	if x.status == "PAID" {
		d["paid_at"] = 1766390400
	}
	return d
}

// pay mengubah status transaksi di Tripay lalu mengembalikan body callback
// dan tanda tangannya, seperti yang dikirim Tripay.
func (f *fakeTripay) pay(reference, status string) ([]byte, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	x := f.tx[reference]
	x.status = status
	raw, _ := json.Marshal(map[string]any{"reference": reference, "merchant_ref": x.merchantRef, "payment_method_code": x.method,
		"total_amount": x.amount, "status": status, "is_closed_payment": 1})
	return raw, tripay.CallbackSignature(raw, tpPrivate)
}

func (f *fakeTripay) last() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.creates[len(f.creates)-1]
}

func setupTripayEnv(t *testing.T) *fakeTripay {
	t.Helper()
	tp := newFakeTripay(t)
	t.Setenv("PAYMENT_GATEWAY", "tripay")
	t.Setenv("TRIPAY_API_KEY", tpKey)
	t.Setenv("TRIPAY_PRIVATE_KEY", tpPrivate)
	t.Setenv("TRIPAY_MERCHANT_CODE", tpMerchant)
	t.Setenv("TRIPAY_BASE_URL", tp.srv.URL)
	return tp
}

func setupTripayToko(t *testing.T) (*tokoEnv, *fakeTripay) {
	t.Helper()
	tp := setupTripayEnv(t)
	return setupToko(t), tp
}

func (e *tokoEnv) tpCallback(t *testing.T, raw []byte, sig string) *arvestest.Response {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/webhook/tripay", strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Callback-Signature", sig)
	req.Header.Set("X-Callback-Event", "payment_status")
	return arvestest.New(t, routesHandler(e.app)).Do(req)
}

func TestTripayClosedPaymentShownOnOwnPage(t *testing.T) {
	e, tp := setupTripayToko(t)
	s := e.seed(t)
	c := arvestest.New(t, routesHandler(e.app))

	va, url := e.mtOrder(t, c, s.diamond.ID, s.va.ID, "111")
	if url != "" {
		t.Fatalf("VA tidak boleh mengarahkan ke halaman lain: %q", url)
	}
	body := tp.last()
	tr := e.tx(t, va)
	if body["method"] != "BCAVA" || body["merchant_ref"] != va || body["amount"].(float64) != tr.GrossAmount ||
		!strings.HasSuffix(body["callback_url"].(string), "/api/webhook/tripay") || !strings.HasSuffix(body["return_url"].(string), "/history/"+va) {
		t.Fatalf("body create salah: %v", body)
	}
	items := body["order_items"].([]any)
	if item := items[0].(map[string]any); item["price"] != body["amount"] || item["quantity"].(float64) != 1 {
		t.Fatal("harga item harus sama dengan amount")
	}
	if exp := int64(body["expired_time"].(float64)); exp < time.Now().Add(23*time.Hour).Unix() || exp > time.Now().Add(25*time.Hour).Unix() {
		t.Fatalf("VA berlaku 24 jam: %d", exp)
	}
	if !toko.IsTripay(tr) || deref(tr.TripayReference) == "" || deref(tr.TripayPayCode) != "880812345678" || toko.IsMidtrans(tr) || tr.IpaymuSessionID != nil {
		t.Fatalf("pesanan Tripay tidak tercatat di kolom tripay_*: %+v", tr)
	}
	c.Get("/history/"+va).AssertOK().AssertSee("Menunggu Pembayaran", "880812345678")

	qris, _ := e.mtOrder(t, c, s.diamond.ID, s.qris.ID, "222")
	// QRIS hanya boleh 10 sampai 60 menit di Tripay.
	if exp := int64(tp.last()["expired_time"].(float64)); exp > time.Now().Add(61*time.Minute).Unix() || exp < time.Now().Add(59*time.Minute).Unix() {
		t.Fatalf("QRIS harus berlaku 60 menit: %d", exp)
	}
	if q := toko.QRString(e.tx(t, qris)); !strings.HasPrefix(q, "00020101021226670016COM.NOBUBANK") || len(q) < 300 {
		t.Fatalf("QRIS panjang harus utuh: %d", len(q))
	}
	c.Get("/history/" + qris).AssertOK().AssertSee("/history/" + qris + "/qr.png")
	c.Get("/history/" + qris + "/qr.png").AssertOK()

	shop, _ := e.mtOrder(t, c, s.diamond.ID, s.shop.ID, "333")
	c.Get("/history/" + shop).AssertOK().AssertSee("TPY12345")

	wallet, wurl := e.mtOrder(t, c, s.diamond.ID, s.wallet.ID, "444")
	if !strings.Contains(wurl, "/ewallet/") || tp.last()["method"] != "DANA" {
		t.Fatalf("e-wallet harus ke halaman bayar Tripay: %q", wurl)
	}
	c.Get("/history/" + wallet).AssertOK().AssertSee("/ewallet/")
	if tp.badAuth != 0 {
		t.Fatal("API key tidak terkirim")
	}
}

func TestTripayCallbackSettlesOnceAfterDetailCheck(t *testing.T) {
	e, tp := setupTripayToko(t)
	s := e.seed(t)
	c := arvestest.New(t, routesHandler(e.app))
	orderID, _ := e.mtOrder(t, c, s.diamond.ID, s.qris.ID, "123")
	ref := deref(e.tx(t, orderID).TripayReference)

	// Callback bertanda tangan benar yang mengaku PAID, tetapi detail masih UNPAID.
	fake, _ := json.Marshal(map[string]any{"reference": ref, "merchant_ref": orderID, "status": "PAID"})
	e.tpCallback(t, fake, tripay.CallbackSignature(fake, tpPrivate)).AssertOK().AssertSee(`"status":"pending"`)
	if tr := e.tx(t, orderID); tr.PaymentStatus != "pending" || e.vip.orderCount() != 0 {
		t.Fatal("isi callback tidak boleh melunasi")
	}

	raw, sig := tp.pay(ref, "PAID")
	for i := 0; i < 3; i++ {
		e.tpCallback(t, raw, sig).AssertOK().AssertSee(`"success":true`, "settlement")
	}
	tr := e.tx(t, orderID)
	if tr.PaymentStatus != "settlement" || tr.PaidAt == nil || e.vip.orderCount() != 1 || deref(tr.TransactionID) != ref {
		t.Fatalf("lunas harus diproses sekali: %+v, %d order", tr, e.vip.orderCount())
	}
	if r := deref(tr.TripayResponse); !strings.Contains(r, `"create"`) || !strings.Contains(r, `"detail"`) {
		t.Fatal("tripay_response harus menyimpan jawaban create dan hasil cek detail")
	}
	// Callback EXPIRED yang terlambat tidak menurunkan status lunas.
	late, lsig := tp.pay(ref, "EXPIRED")
	e.tpCallback(t, late, lsig).AssertOK()
	if tr := e.tx(t, orderID); tr.PaymentStatus != "settlement" || e.vip.orderCount() != 1 {
		t.Fatalf("status lunas turun menjadi %s", tr.PaymentStatus)
	}
}

func TestTripayAttackForgedOrForeignCallback(t *testing.T) {
	e, tp := setupTripayToko(t)
	s := e.seed(t)
	c := arvestest.New(t, routesHandler(e.app))

	paid, _ := e.mtOrder(t, c, s.diamond2.ID, s.qris.ID, "1")
	paidRef := deref(e.tx(t, paid).TripayReference)
	raw, sig := tp.pay(paidRef, "PAID")
	e.tpCallback(t, raw, sig).AssertOK().AssertSee("settlement")

	victim, _ := e.mtOrder(t, c, s.diamond.ID, s.qris.ID, "2")
	// Tanda tangan salah, tanpa tanda tangan, dan body tidak lengkap ditolak.
	e.tpCallback(t, raw, tripay.CallbackSignature(raw, "kunci-palsu")).AssertStatus(401)
	e.tpCallback(t, raw, "").AssertStatus(401)
	empty := []byte(`{"status":"PAID"}`)
	e.tpCallback(t, empty, tripay.CallbackSignature(empty, tpPrivate)).AssertStatus(400)
	// Reference pesanan lain yang sudah lunas dipakai untuk pesanan korban.
	foreign, _ := json.Marshal(map[string]any{"reference": paidRef, "merchant_ref": victim, "status": "PAID"})
	e.tpCallback(t, foreign, tripay.CallbackSignature(foreign, tpPrivate)).AssertStatus(400).AssertSee("Reference mismatch")
	if tr := e.tx(t, victim); tr.PaymentStatus != "pending" || e.vip.orderCount() != 1 {
		t.Fatalf("pembayaran pesanan lain dipakai ulang: %s, %d order", tr.PaymentStatus, e.vip.orderCount())
	}

	// Event selain payment_status diabaikan.
	vref := deref(e.tx(t, victim).TripayReference)
	vraw, vsig := tp.pay(vref, "PAID")
	req := httptest.NewRequest("POST", "/api/webhook/tripay", strings.NewReader(string(vraw)))
	req.Header.Set("X-Callback-Signature", vsig)
	req.Header.Set("X-Callback-Event", "test")
	arvestest.New(t, routesHandler(e.app)).Do(req).AssertOK().AssertSee("diabaikan")
	if e.tx(t, victim).PaymentStatus != "pending" {
		t.Fatal("event lain tidak boleh mengubah status")
	}

	// Nominal di Tripay lebih kecil dari tagihan: ditolak.
	tp.mu.Lock()
	tp.tx[vref].amount = 1000
	tp.mu.Unlock()
	e.tpCallback(t, vraw, vsig).AssertStatus(400).AssertSee("Amount mismatch")
	if e.tx(t, victim).PaymentStatus != "pending" {
		t.Fatal("nominal beda tidak boleh melunasi")
	}

	// Tripay tidak bisa dihubungi: 503 supaya callback dikirim ulang.
	tp.mu.Lock()
	tp.tx[vref].amount = int64(e.tx(t, victim).GrossAmount)
	tp.detailErr = true
	tp.mu.Unlock()
	e.tpCallback(t, vraw, vsig).AssertStatus(503)
	tp.mu.Lock()
	tp.detailErr = false
	tp.mu.Unlock()

	// Pesanan tidak dikenal: 200 supaya tidak diulang, tanpa perubahan apa pun.
	unknown := []byte(`{"reference":"DEV-T99999","merchant_ref":"ORD-TIDAK-ADA","status":"PAID"}`)
	e.tpCallback(t, unknown, tripay.CallbackSignature(unknown, tpPrivate)).AssertOK().AssertSee(`"success":true`)

	// Setelah Tripay normal lagi, callback yang sama melunasi pesanan korban.
	e.tpCallback(t, vraw, vsig).AssertOK().AssertSee("settlement")
	if e.vip.orderCount() != 2 {
		t.Fatalf("order VIP = %d, ingin 2", e.vip.orderCount())
	}
}

// Biaya Tripay yang dibebankan ke pembeli membuat amount lebih besar dari
// tagihan toko sebesar fee_customer; itu tetap sah.
func TestTripayFeeCustomerAccepted(t *testing.T) {
	e, tp := setupTripayToko(t)
	s := e.seed(t)
	c := arvestest.New(t, routesHandler(e.app))
	orderID, _ := e.mtOrder(t, c, s.diamond.ID, s.va.ID, "9")
	ref := deref(e.tx(t, orderID).TripayReference)
	tp.mu.Lock()
	tp.tx[ref].feeCustomer = 4250
	tp.mu.Unlock()
	raw, sig := tp.pay(ref, "PAID")
	e.tpCallback(t, raw, sig).AssertOK().AssertSee("settlement")
}

func TestTripayExpireReopenAndReconcile(t *testing.T) {
	e, tp := setupTripayToko(t)
	s := e.seed(t)
	c := arvestest.New(t, routesHandler(e.app))
	ctx := context.Background()

	// Kedaluwarsa lalu ternyata dibayar: dibuka lagi dan dikirim.
	expired, _ := e.mtOrder(t, c, s.diamond.ID, s.va.ID, "1")
	ref := deref(e.tx(t, expired).TripayReference)
	raw, sig := tp.pay(ref, "EXPIRED")
	e.tpCallback(t, raw, sig).AssertOK().AssertSee("expired")
	if tr := e.tx(t, expired); tr.PaymentStatus != "expired" || tr.DigiflazzStatus != "Gagal" {
		t.Fatalf("expire: %s %s", tr.PaymentStatus, tr.DigiflazzStatus)
	}
	raw, sig = tp.pay(ref, "PAID")
	e.tpCallback(t, raw, sig).AssertOK().AssertSee("settlement")
	if tr := e.tx(t, expired); tr.PaymentStatus != "settlement" || e.vip.orderCount() != 1 {
		t.Fatalf("pesanan dibayar setelah kedaluwarsa tidak dikirim: %s, %d order", tr.PaymentStatus, e.vip.orderCount())
	}

	// Callback hilang: jadwal cek ulang melunasi pesanan.
	lost, _ := e.mtOrder(t, c, s.diamond.ID, s.qris.ID, "2")
	tp.pay(deref(e.tx(t, lost).TripayReference), "PAID")
	if err := e.svc.ReconcileTripay(ctx); err != nil {
		t.Fatal(err)
	}
	if tr := e.tx(t, lost); tr.PaymentStatus != "settlement" || e.vip.orderCount() != 2 {
		t.Fatalf("cek ulang tidak melunasi: %s, %d order", tr.PaymentStatus, e.vip.orderCount())
	}

	// Batas bayar lewat: yang ternyata sudah dibayar dilunasi, yang belum ditutup.
	paidLate, _ := e.mtOrder(t, c, s.diamond.ID, s.qris.ID, "3")
	unpaid, _ := e.mtOrder(t, c, s.diamond.ID, s.wallet.ID, "4")
	tp.pay(deref(e.tx(t, paidLate).TripayReference), "PAID")
	past := time.Now().UTC().Add(-time.Minute)
	if _, err := e.svc.Transactions().WhereIn("order_id", paidLate, unpaid).Update(ctx, map[string]any{"tripay_expiry": past}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ExpireOverdue(ctx); err != nil {
		t.Fatal(err)
	}
	if tr := e.tx(t, paidLate); tr.PaymentStatus != "settlement" {
		t.Fatalf("pesanan yang sudah dibayar tidak boleh kedaluwarsa: %s", tr.PaymentStatus)
	}
	if tr := e.tx(t, unpaid); tr.PaymentStatus != "expired" {
		t.Fatalf("pesanan belum dibayar harus kedaluwarsa: %s", tr.PaymentStatus)
	}
}

// Pesanan iPaymu yang dibuat sebelum PAYMENT_GATEWAY diganti tetap selesai
// lewat iPaymu; callback Tripay untuk pesanan iPaymu diabaikan.
func TestOldIpaymuOrderSettlesAfterSwitchToTripay(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	orderID, trx := e.newOrder(t, s, "777")
	setupTripayEnv(t)

	cb, _ := json.Marshal(map[string]any{"reference": "DEV-T00001", "merchant_ref": orderID, "status": "PAID"})
	e.tpCallback(t, cb, tripay.CallbackSignature(cb, tpPrivate)).AssertOK()
	if e.tx(t, orderID).PaymentStatus != "pending" {
		t.Fatal("callback Tripay tidak boleh melunasi pesanan iPaymu")
	}
	e.ip.mu.Lock()
	e.ip.status[trx] = 1
	e.ip.mu.Unlock()
	e.callback(t, orderID, trx, "berhasil").AssertOK().AssertSee("settlement")
	if tr := e.tx(t, orderID); tr.PaymentStatus != "settlement" || toko.IsTripay(tr) {
		t.Fatalf("pesanan iPaymu lama: %s", tr.PaymentStatus)
	}
	c := arvestest.New(t, routesHandler(e.app))
	newID, _ := e.mtOrder(t, c, s.diamond.ID, s.qris.ID, "778")
	if !toko.IsTripay(e.tx(t, newID)) {
		t.Fatal("pesanan baru harus lewat Tripay")
	}
}

func TestTripayCreateRejectedAndNotConfigured(t *testing.T) {
	e, tp := setupTripayToko(t)
	s := e.seed(t)
	tp.mu.Lock()
	tp.failMsg = "Payment channel is not enabled"
	tp.mu.Unlock()
	c := arvestest.New(t, routesHandler(e.app))
	c.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86", "customer_no": "1",
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID}).AssertStatus(500).AssertSee("Payment channel is not enabled")
	if n, _ := e.svc.Transactions().Count(context.Background()); n != 0 {
		t.Fatalf("tagihan gagal tidak boleh tersimpan: %d", n)
	}

	t.Setenv("TRIPAY_PRIVATE_KEY", "")
	c.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86", "customer_no": "1",
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID}).AssertStatus(500).AssertSee("Tripay credentials not configured")
	// Tanpa private key, callback apa pun ditolak.
	raw := []byte(`{"reference":"DEV-T1","merchant_ref":"ORD-1","status":"PAID"}`)
	e.tpCallback(t, raw, tripay.CallbackSignature(raw, "")).AssertStatus(401)
}

// PAYMENT_GATEWAY kosong: Tripay bila kuncinya lengkap, lalu Midtrans, lalu
// iPaymu, supaya server tanpa kunci Tripay tetap bisa menerima bayaran.
func TestDefaultGatewayPrefersTripay(t *testing.T) {
	e, _ := setupTripayToko(t)
	s := e.seed(t)
	c := arvestest.New(t, routesHandler(e.app))
	t.Setenv("PAYMENT_GATEWAY", "")
	mt := newFakeMidtrans(t)
	t.Setenv("MIDTRANS_SERVER_KEY", mtKey)
	t.Setenv("MIDTRANS_API_URL", mt.srv.URL)
	t.Setenv("MIDTRANS_SNAP_URL", mt.srv.URL)

	if id, _ := e.mtOrder(t, c, s.diamond.ID, s.qris.ID, "1"); !toko.IsTripay(e.tx(t, id)) {
		t.Fatal("bawaan harus Tripay bila kuncinya lengkap")
	}
	t.Setenv("TRIPAY_PRIVATE_KEY", "")
	if id, _ := e.mtOrder(t, c, s.diamond.ID, s.qris.ID, "2"); !toko.IsMidtrans(e.tx(t, id)) {
		t.Fatal("tanpa kunci Tripay harus jatuh ke Midtrans")
	}
	t.Setenv("MIDTRANS_SERVER_KEY", "")
	if tr := e.tx(t, func() string { id, _ := e.mtOrder(t, c, s.diamond.ID, s.qris.ID, "3"); return id }()); toko.IsTripay(tr) || toko.IsMidtrans(tr) || tr.IpaymuSessionID == nil {
		t.Fatal("tanpa kunci Tripay dan Midtrans harus iPaymu")
	}
	// PAYMENT_GATEWAY yang diisi selalu dipakai walau kuncinya kosong.
	t.Setenv("PAYMENT_GATEWAY", "tripay")
	c.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86", "customer_no": "4",
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID}).AssertStatus(500).AssertSee("Tripay credentials not configured")
}

// Pembeli luar negeri memilih "Kartu Kredit/Debit Internasional": dibayar
// lewat Snap Midtrans khusus kartu (3D Secure), walau gateway bawaan Tripay.
func TestCardIntlForForeignBuyers(t *testing.T) {
	e, tp := setupTripayToko(t)
	s := e.seed(t)
	c := arvestest.New(t, routesHandler(e.app))
	ctx := context.Background()
	card, err := database.For[models.PaymentMethod](e.app.DB).Where("code", "card_intl").First(ctx)
	if err != nil || card.Type != toko.TypeCardIntl || !card.IsActive {
		t.Fatalf("migrasi harus menambah metode kartu internasional: %v %+v", err, card)
	}

	// Tanpa Midtrans, metode kartu disembunyikan dan ditolak.
	t.Setenv("MIDTRANS_SERVER_KEY", "")
	arvestest.New(t, routesHandler(e.app)).Get("/api/payment-method").AssertOK().AssertDontSee("card_intl")
	c.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86", "customer_no": "1",
		"payment_method_name": "Kartu", "payment_method_id": card.ID}).AssertStatus(400).AssertSee("Metode pembayaran tidak tersedia")

	mt := newFakeMidtrans(t)
	t.Setenv("MIDTRANS_SERVER_KEY", mtKey)
	t.Setenv("MIDTRANS_API_URL", mt.srv.URL)
	t.Setenv("MIDTRANS_SNAP_URL", mt.srv.URL)
	arvestest.New(t, routesHandler(e.app)).Get("/api/payment-method").AssertOK().AssertSee("card_intl", "Kartu Kredit/Debit Internasional")
	orderID, url := e.mtOrder(t, c, s.diamond.ID, card.ID, "2")
	tr := e.tx(t, orderID)
	if !toko.IsMidtrans(tr) || toko.IsTripay(tr) || !strings.Contains(url, "snap-tok") || deref(tr.PaymentType) != toko.TypeCardIntl {
		t.Fatalf("kartu internasional harus lewat Snap Midtrans: %q %+v", url, tr)
	}
	mt.mu.Lock()
	snap := mt.snaps[len(mt.snaps)-1]
	mt.mu.Unlock()
	ep := snap["enabled_payments"].([]any)
	if len(ep) != 1 || ep[0] != "credit_card" || snap["credit_card"].(map[string]any)["secure"] != true {
		t.Fatalf("Snap harus khusus kartu dengan 3D Secure: %v", snap)
	}
	if td := snap["transaction_details"].(map[string]any); td["gross_amount"].(float64) != tr.GrossAmount {
		t.Fatal("nominal harus rupiah sama dengan tagihan")
	}
	c.Get("/history/"+orderID).AssertOK().AssertSee("Pay Now", "3D Secure", "IDR")
	tp.mu.Lock()
	creates := len(tp.creates)
	tp.mu.Unlock()
	if creates != 0 {
		t.Fatal("kartu internasional tidak boleh membuat transaksi Tripay")
	}

	// Lunas lewat notifikasi Midtrans yang dicek ulang.
	e.notify(t, mt.pay(orderID, "capture", "accept")).AssertOK().AssertSee("settlement")
	if tr := e.tx(t, orderID); tr.PaymentStatus != "settlement" || e.vip.orderCount() != 1 {
		t.Fatalf("pembayaran kartu tidak lunas: %s", tr.PaymentStatus)
	}

	// Kartu belum aktif di akun Midtrans: tidak jatuh ke metode lain.
	mt.mu.Lock()
	mt.snapDeny = true
	mt.mu.Unlock()
	c.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86", "customer_no": "3",
		"payment_method_name": "Kartu", "payment_method_id": card.ID}).AssertStatus(500)
}
