package main

import (
	"context"
	"encoding/base64"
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

	"arvemart-go/app/services/midtrans"
	"arvemart-go/app/services/toko"
)

const mtKey = "SB-Mid-server-TESKEY"

type mtTx struct {
	status, fraud, payType string
	gross                  int64
}

// fakeMidtrans meniru Core API, Snap dan GET Status Midtrans.
type fakeMidtrans struct {
	mu        sync.Mutex
	srv       *httptest.Server
	charges   []map[string]any
	snaps     []map[string]any
	tx        map[string]*mtTx // order id -> transaksi (ada setelah charge, atau setelah pembeli membayar di Snap)
	amounts   map[string]int64 // order id -> gross_amount saat dibuat
	statusErr bool
	badAuth   int
	snapDeny  bool // Snap menolak enabled_payments (metode belum aktif)
	notifies  []string
}

func newFakeMidtrans(t *testing.T) *fakeMidtrans {
	f := &fakeMidtrans{tx: map[string]*mtTx{}, amounts: map[string]int64{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte(mtKey+":")) {
			f.badAuth++
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"status_code":"401","status_message":"Unauthorized"}`))
			return
		}
		if r.Method == "POST" {
			f.notifies = append(f.notifies, r.Header.Get("X-Override-Notification"))
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		switch {
		case r.Method == "POST" && r.URL.Path == "/v2/charge":
			f.charges = append(f.charges, body)
			td := body["transaction_details"].(map[string]any)
			id := td["order_id"].(string)
			gross := int64(td["gross_amount"].(float64))
			f.amounts[id] = gross
			pt := body["payment_type"].(string)
			f.tx[id] = &mtTx{status: "pending", payType: pt, gross: gross}
			res := map[string]any{"status_code": "201", "status_message": "Success", "transaction_id": "mt-" + id, "order_id": id,
				"payment_type": pt, "transaction_status": "pending", "gross_amount": fmt.Sprintf("%d.00", gross), "expiry_time": "2099-01-01 10:00:00"}
			switch pt {
			case "bank_transfer":
				bank := body["bank_transfer"].(map[string]any)["bank"]
				res["va_numbers"] = []map[string]any{{"bank": bank, "va_number": "12345678901"}}
			case "permata":
				res["permata_va_number"] = "8562000000001"
			case "qris":
				res["qr_string"] = "00020101021226620014COM.GO-JEK.WWW" + strings.Repeat("9", 260)
			case "cstore":
				res["payment_code"] = "ALFAMT123"
			}
			_ = json.NewEncoder(w).Encode(res)
		case r.Method == "POST" && r.URL.Path == "/snap/v1/transactions":
			if f.snapDeny && body["enabled_payments"] != nil {
				w.WriteHeader(400)
				_, _ = w.Write([]byte(`{"error_messages":["payment channel is not activated"]}`))
				return
			}
			f.snaps = append(f.snaps, body)
			td := body["transaction_details"].(map[string]any)
			id := td["order_id"].(string)
			f.amounts[id] = int64(td["gross_amount"].(float64))
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{"token":"snap-tok","redirect_url":"https://app.sandbox.midtrans.com/snap/v4/redirection/snap-tok"}`))
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/v2/") && strings.HasSuffix(r.URL.Path, "/status"):
			if f.statusErr {
				w.WriteHeader(500)
				_, _ = w.Write([]byte(`{"status_code":"500","status_message":"error"}`))
				return
			}
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v2/"), "/status")
			x, ok := f.tx[id]
			if !ok {
				w.WriteHeader(404)
				_, _ = w.Write([]byte(`{"status_code":"404","status_message":"The requested resource is not found"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status_code": "200", "order_id": id, "transaction_id": "mt-" + id,
				"transaction_status": x.status, "fraud_status": x.fraud, "payment_type": x.payType, "gross_amount": fmt.Sprintf("%d.00", x.gross)})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// pay mengubah status transaksi di Midtrans (seperti pembeli membayar) dan
// mengembalikan notifikasi bertanda tangan yang akan dikirim Midtrans.
func (f *fakeMidtrans) pay(orderID, status, fraud string) midtrans.Notification {
	f.mu.Lock()
	defer f.mu.Unlock()
	x, ok := f.tx[orderID]
	if !ok {
		x = &mtTx{payType: "gopay", gross: f.amounts[orderID]}
		f.tx[orderID] = x
	}
	x.status, x.fraud = status, fraud
	code := "201"
	if status == "settlement" || status == "capture" {
		code = "200"
	}
	gross := fmt.Sprintf("%d.00", x.gross)
	return midtrans.Notification{OrderID: orderID, StatusCode: code, GrossAmount: gross, TransactionID: "mt-" + orderID,
		TransactionStatus: status, FraudStatus: fraud, SignatureKey: midtrans.Signature(orderID, code, gross, mtKey)}
}

func setupMidtransToko(t *testing.T) (*tokoEnv, *fakeMidtrans) {
	t.Helper()
	mt := newFakeMidtrans(t)
	t.Setenv("PAYMENT_GATEWAY", "midtrans")
	t.Setenv("MIDTRANS_SERVER_KEY", mtKey)
	t.Setenv("MIDTRANS_API_URL", mt.srv.URL)
	t.Setenv("MIDTRANS_SNAP_URL", mt.srv.URL)
	return setupToko(t), mt
}

func (e *tokoEnv) mtOrder(t *testing.T, c *arvestest.Client, productID int64, method int64, customerNo string) (string, string) {
	t.Helper()
	var out map[string]any
	c.JSON("POST", "/api/create-transaction", map[string]any{"product_id": productID, "product_name": "86", "customer_no": customerNo,
		"payment_method_name": "x", "payment_method_id": method, "wa_pembeli": "081234", "customer_name": "Budi"}).AssertOK().AssertJSON(&out)
	return out["order_id"].(string), fmt.Sprint(out["payment_url"])
}

func (e *tokoEnv) notify(t *testing.T, n any) *arvestest.Response {
	t.Helper()
	return arvestest.New(t, routesHandler(e.app)).JSON("POST", "/api/webhook/midtrans", n)
}

func TestMidtransCoreChargeShownOnOwnPage(t *testing.T) {
	e, mt := setupMidtransToko(t)
	s := e.seed(t)
	c := arvestest.New(t, routesHandler(e.app))

	qris, url := e.mtOrder(t, c, s.diamond.ID, s.qris.ID, "111")
	if url != "" {
		t.Fatalf("QRIS tidak boleh mengarahkan ke halaman lain: %q", url)
	}
	tr := e.tx(t, qris)
	if !toko.IsMidtrans(tr) || deref(tr.MidtransOrderID) != qris || deref(tr.MidtransTransactionID) != "mt-"+qris || tr.IpaymuSessionID != nil {
		t.Fatalf("pesanan Midtrans tidak tercatat di kolom midtrans_*: %+v", tr)
	}
	if !strings.HasPrefix(toko.QRString(tr), "00020101021226620014COM.GO-JEK") || tr.MidtransQRString != nil {
		t.Fatal("QRIS panjang harus dibaca dari midtrans_response")
	}
	c.Get("/history/"+qris).AssertOK().AssertSee("Menunggu Pembayaran", "/history/"+qris+"/qr.png")
	c.Get("/history/" + qris + "/qr.png").AssertOK()

	va, _ := e.mtOrder(t, c, s.diamond.ID, s.va.ID, "222")
	c.Get("/history/" + va).AssertOK().AssertSee("12345678901")
	shop, _ := e.mtOrder(t, c, s.diamond.ID, s.shop.ID, "333")
	c.Get("/history/" + shop).AssertOK().AssertSee("ALFAMT123")

	mt.mu.Lock()
	defer mt.mu.Unlock()
	if len(mt.charges) != 3 || len(mt.snaps) != 0 {
		t.Fatalf("charge %d, snap %d", len(mt.charges), len(mt.snaps))
	}
	for _, n := range mt.notifies {
		if !strings.HasSuffix(n, "/api/webhook/midtrans") {
			t.Fatalf("URL notifikasi per transaksi salah: %q", n)
		}
	}
	ch := mt.charges[1]
	td := ch["transaction_details"].(map[string]any)
	if ch["payment_type"] != "bank_transfer" || ch["bank_transfer"].(map[string]any)["bank"] != "bca" || td["gross_amount"].(float64) != tr.GrossAmount+4000-140 {
		t.Fatalf("charge VA salah: %v (gross qris %.0f)", ch, tr.GrossAmount)
	}
	item := ch["item_details"].([]any)[0].(map[string]any)
	if item["price"] != td["gross_amount"] {
		t.Fatal("harga item harus sama dengan gross_amount")
	}
}

func TestMidtransSnapForOtherMethods(t *testing.T) {
	e, mt := setupMidtransToko(t)
	s := e.seed(t)
	c := arvestest.New(t, routesHandler(e.app))
	orderID, url := e.mtOrder(t, c, s.diamond.ID, s.wallet.ID, "444")
	if !strings.Contains(url, "snap-tok") {
		t.Fatalf("metode e-wallet harus lewat Snap: %q", url)
	}
	tr := e.tx(t, orderID)
	if deref(tr.MidtransSnapToken) != "snap-tok" || deref(tr.MidtransPaymentType) != "snap" || tr.MidtransExpiry == nil {
		t.Fatalf("snap tidak tercatat: %+v", tr)
	}
	c.Get("/history/" + orderID).AssertOK().AssertSee("snap-tok")
	mt.mu.Lock()
	snap := mt.snaps[0]
	mt.mu.Unlock()
	if snap["enabled_payments"] != nil || snap["callbacks"].(map[string]any)["finish"] == nil {
		t.Fatalf("DANA tidak dipetakan ke enabled_payments: %v", snap)
	}
	// Transaksi belum ada di Midtrans (pembeli belum memilih metode): tetap pending.
	if st, err := e.svc.MidtransVerify(context.Background(), tr); err != nil || st != "pending" {
		t.Fatalf("belum dibayar: %s %v", st, err)
	}
}

func TestMidtransSnapFallsBackWhenChannelInactive(t *testing.T) {
	c := midtrans.FromEnv()
	mt := newFakeMidtrans(t)
	mt.snapDeny = true
	c.ServerKey, c.APIURL, c.SnapURL = mtKey, mt.srv.URL, mt.srv.URL
	p, err := c.Create(context.Background(), midtrans.Charge{OrderID: "ORD-1", Amount: 10000, Product: "x", Method: "gopay", Type: "ewallet"})
	if err != nil || !p.Snap || p.SnapToken != "snap-tok" {
		t.Fatalf("Snap harus dicoba ulang tanpa enabled_payments: %v %+v", err, p)
	}
}

func TestMidtransNotificationSettlesOnceAfterStatusCheck(t *testing.T) {
	e, mt := setupMidtransToko(t)
	s := e.seed(t)
	c := arvestest.New(t, routesHandler(e.app))
	orderID, _ := e.mtOrder(t, c, s.diamond.ID, s.qris.ID, "123")

	// Notifikasi bertanda tangan benar yang mengaku lunas, tetapi GET Status masih pending.
	n := mt.pay(orderID, "pending", "")
	fake := n
	fake.TransactionStatus, fake.StatusCode = "settlement", "200"
	fake.SignatureKey = midtrans.Signature(orderID, "200", n.GrossAmount, mtKey)
	e.notify(t, fake).AssertOK().AssertSee(`"status":"pending"`)
	if tr := e.tx(t, orderID); tr.PaymentStatus != "pending" || e.vip.orderCount() != 0 {
		t.Fatalf("isi notifikasi tidak boleh melunasi: %s", tr.PaymentStatus)
	}

	n = mt.pay(orderID, "settlement", "accept")
	for i := 0; i < 3; i++ {
		e.notify(t, n).AssertOK().AssertSee("settlement")
	}
	tr := e.tx(t, orderID)
	if tr.PaymentStatus != "settlement" || tr.PaidAt == nil || e.vip.orderCount() != 1 || deref(tr.TransactionID) != "mt-"+orderID {
		t.Fatalf("lunas harus diproses sekali: %+v, %d order", tr, e.vip.orderCount())
	}
	if !strings.Contains(deref(tr.MidtransResponse), `"charge"`) || !strings.Contains(deref(tr.MidtransResponse), `"status"`) {
		t.Fatal("midtrans_response harus menyimpan jawaban charge dan hasil cek status")
	}
	// Notifikasi expire terlambat tidak menurunkan status lunas.
	late := mt.pay(orderID, "expire", "")
	e.notify(t, late).AssertOK()
	if tr := e.tx(t, orderID); tr.PaymentStatus != "settlement" {
		t.Fatalf("status lunas turun menjadi %s", tr.PaymentStatus)
	}
}

func TestMidtransAttackForgedOrMismatchedNotification(t *testing.T) {
	e, mt := setupMidtransToko(t)
	s := e.seed(t)
	c := arvestest.New(t, routesHandler(e.app))
	orderID, _ := e.mtOrder(t, c, s.diamond.ID, s.qris.ID, "123")

	n := mt.pay(orderID, "settlement", "accept")
	bad := n
	bad.SignatureKey = midtrans.Signature(orderID, n.StatusCode, n.GrossAmount, "kunci-palsu")
	e.notify(t, bad).AssertStatus(401)
	e.notify(t, map[string]any{"order_id": orderID}).AssertStatus(400)
	if tr := e.tx(t, orderID); tr.PaymentStatus != "pending" {
		t.Fatal("notifikasi palsu mengubah status")
	}

	// Nominal di Midtrans berbeda dari tagihan: ditolak.
	mt.mu.Lock()
	mt.tx[orderID].gross = 1000
	mt.mu.Unlock()
	e.notify(t, n).AssertStatus(400).AssertSee("Amount mismatch")
	if tr := e.tx(t, orderID); tr.PaymentStatus != "pending" || e.vip.orderCount() != 0 {
		t.Fatal("nominal beda tidak boleh melunasi")
	}

	// capture + challenge belum lunas.
	mt.mu.Lock()
	mt.tx[orderID].gross = int64(e.tx(t, orderID).GrossAmount)
	mt.mu.Unlock()
	ch := mt.pay(orderID, "capture", "challenge")
	e.notify(t, ch).AssertOK().AssertSee(`"status":"pending"`)

	// Midtrans tidak bisa dihubungi: 503 supaya Midtrans mengulang.
	mt.mu.Lock()
	mt.statusErr = true
	mt.mu.Unlock()
	e.notify(t, n).AssertStatus(503)
	mt.mu.Lock()
	mt.statusErr = false
	mt.mu.Unlock()

	// Pesanan tidak dikenal (tombol tes dashboard): 200 dan diabaikan.
	unknown := midtrans.Notification{OrderID: "tes-dashboard", StatusCode: "200", GrossAmount: "10000.00", TransactionStatus: "settlement",
		SignatureKey: midtrans.Signature("tes-dashboard", "200", "10000.00", mtKey)}
	e.notify(t, unknown).AssertOK().AssertSee("ignored")
}

func TestMidtransExpireAndReconcile(t *testing.T) {
	e, mt := setupMidtransToko(t)
	s := e.seed(t)
	c := arvestest.New(t, routesHandler(e.app))
	ctx := context.Background()

	expired, _ := e.mtOrder(t, c, s.diamond.ID, s.va.ID, "1")
	e.notify(t, mt.pay(expired, "expire", "")).AssertOK().AssertSee("expired")
	if tr := e.tx(t, expired); tr.PaymentStatus != "expired" || tr.DigiflazzStatus != "Gagal" {
		t.Fatalf("expire: %s %s", tr.PaymentStatus, tr.DigiflazzStatus)
	}

	// Notifikasi hilang: jadwal cek ulang melunasi pesanan.
	lost, _ := e.mtOrder(t, c, s.diamond.ID, s.qris.ID, "2")
	mt.pay(lost, "settlement", "")
	if err := e.svc.ReconcileMidtrans(ctx); err != nil {
		t.Fatal(err)
	}
	if tr := e.tx(t, lost); tr.PaymentStatus != "settlement" || e.vip.orderCount() != 1 {
		t.Fatalf("cek ulang tidak melunasi: %s, %d order", tr.PaymentStatus, e.vip.orderCount())
	}

	// Batas bayar lewat: yang ternyata sudah dibayar dilunasi, yang belum ditutup.
	paidLate, _ := e.mtOrder(t, c, s.diamond.ID, s.qris.ID, "3")
	unpaid, _ := e.mtOrder(t, c, s.diamond.ID, s.wallet.ID, "4")
	mt.pay(paidLate, "settlement", "accept")
	past := time.Now().UTC().Add(-time.Minute)
	if _, err := e.svc.Transactions().WhereIn("order_id", paidLate, unpaid).Update(ctx, map[string]any{"midtrans_expiry": past}); err != nil {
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
// lewat iPaymu, dan notifikasi Midtrans untuk pesanan iPaymu diabaikan.
func TestOldIpaymuOrderSettlesAfterSwitch(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	orderID, trx := e.newOrder(t, s, "777")
	mt := newFakeMidtrans(t)
	t.Setenv("PAYMENT_GATEWAY", "midtrans")
	t.Setenv("MIDTRANS_SERVER_KEY", mtKey)
	t.Setenv("MIDTRANS_API_URL", mt.srv.URL)
	t.Setenv("MIDTRANS_SNAP_URL", mt.srv.URL)

	tr := e.tx(t, orderID)
	gross := fmt.Sprintf("%.2f", tr.GrossAmount)
	e.notify(t, midtrans.Notification{OrderID: orderID, StatusCode: "200", GrossAmount: gross, TransactionStatus: "settlement",
		SignatureKey: midtrans.Signature(orderID, "200", gross, mtKey)}).AssertOK().AssertSee("ignored")
	if e.tx(t, orderID).PaymentStatus != "pending" {
		t.Fatal("notifikasi Midtrans tidak boleh melunasi pesanan iPaymu")
	}

	e.ip.mu.Lock()
	e.ip.status[trx] = 1
	e.ip.mu.Unlock()
	e.callback(t, orderID, trx, "berhasil").AssertOK().AssertSee("settlement")
	if tr := e.tx(t, orderID); tr.PaymentStatus != "settlement" || toko.IsMidtrans(tr) {
		t.Fatalf("pesanan iPaymu lama: %s", tr.PaymentStatus)
	}
	// Pesanan baru memakai Midtrans.
	c := arvestest.New(t, routesHandler(e.app))
	newID, _ := e.mtOrder(t, c, s.diamond.ID, s.qris.ID, "778")
	if !toko.IsMidtrans(e.tx(t, newID)) {
		t.Fatal("pesanan baru harus lewat Midtrans")
	}
}

func TestMidtransNotConfiguredRefusesCheckout(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	t.Setenv("PAYMENT_GATEWAY", "midtrans")
	t.Setenv("MIDTRANS_SERVER_KEY", "")
	arvestest.New(t, routesHandler(e.app)).JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86",
		"customer_no": "1", "payment_method_name": "QRIS", "payment_method_id": s.qris.ID}).AssertStatus(500).AssertSee("Midtrans credentials not configured")
}
