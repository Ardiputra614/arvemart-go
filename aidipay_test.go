package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/database/migrate"

	"arvemart-go/app/cachedata"
	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
	"arvemart-go/routes"
)

const apSecret = "whsec-aidipay"

// fakeAidiPay meniru API AidiPay: VA, channel, PPOB dan cek tagihan.
type fakeAidiPay struct {
	mu     sync.Mutex
	srv    *httptest.Server
	paid   map[string]bool // nomor VA yang sudah dibayar
	amount map[string]string
	topups []map[string]any
	answer string // status jawaban topup
	code   int    // kode HTTP topup
	bill   float64

	inquiries int
	// catalog ditambahkan ke daftar produk PPOB.
	catalog []map[string]any
}

func newFakeAidiPay(t *testing.T) *fakeAidiPay {
	f := &fakeAidiPay{paid: map[string]bool{}, amount: map[string]string{}, answer: "PENDING", code: 200, bill: 120000}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		raw, _ := io.ReadAll(r.Body)
		var in map[string]any
		_ = json.Unmarshal(raw, &in)
		if r.Header.Get("Authorization") != "Bearer apkey" || r.Header.Get("X-PROJECT-ID") != "MC-1" {
			w.WriteHeader(401)
			return
		}
		out := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		switch strings.TrimPrefix(r.URL.Path, "/sandbox") {
		case "/v1.0/transfer-va/create-va":
			no := "8800" + strconv.Itoa(len(f.amount)+1)
			f.amount[no] = in["totalAmount"].(map[string]any)["value"].(string)
			out(map[string]any{"responseCode": "2002700", "virtualAccountData": map[string]any{"partnerServiceId": "  880", "customerNo": no[3:], "virtualAccountNo": no}})
		case "/v1.0/transfer-va/inquiry-va":
			no := in["virtualAccountNo"].(string)
			flag := "01"
			if f.paid[no] {
				flag = "00"
			}
			out(map[string]any{"responseCode": "2002600", "virtualAccountData": map[string]any{"virtualAccountNo": no,
				"totalAmount": map[string]any{"value": f.amount[no]}, "paidAmount": map[string]any{"value": f.amount[no]}, "paymentFlagStatus": flag}})
		case "/v1.0/emoney/payment-host-to-host":
			w.WriteHeader(502)
			_, _ = w.Write([]byte("<html>bad gateway</html>"))
		case "/v1.0/qr/qr-mpm-generate":
			no := "QR-" + strconv.Itoa(len(f.amount)+1)
			f.amount[no] = in["amount"].(map[string]any)["value"].(string)
			out(map[string]any{"responseCode": "2004700", "referenceNo": no, "qrContent": "000201"})
		case "/v1.0/qr/qr-mpm-query":
			// Seperti yang terlihat di produksi: nomor pesanan bisa tidak tercatat.
			no := in["originalReferenceNo"].(string)
			code := "01"
			if f.paid[no] {
				code = "00"
			}
			out(map[string]any{"responseCode": "2005100", "originalReferenceNo": no, "latestTransactionStatus": code,
				"amount": map[string]any{"value": f.amount[no]}})
		case "/v1.0/payment/channels":
			out(map[string]any{"status": "success", "data": []map[string]any{
				{"code": "BANK_BCA", "name": "BCA Virtual Account", "fee_admin": 4000, "fee_type": "amount", "health": 1, "master_active": 1, "project_active": 1},
				{"code": "BANK_BRI", "name": "BRI Virtual Account", "fee_admin": 4250, "fee_type": "amount", "health": 1, "master_active": 1, "project_active": 1},
			}})
		case "/v1.0/ppob/products":
			out(map[string]any{"status": "success", "data": append([]map[string]any{
				{"provider_code": "TSEL10", "category": "PULSA", "operator": "TELKOMSEL", "name": "Telkomsel Pulsa 10.000", "billing_mode": "markup", "harga_jual": 10250, "status": "normal", "is_active": true},
				{"provider_code": "PLN", "category": "PLN_PASCA", "name": "PLN Pascabayar", "billing_mode": "charge", "harga_jual": 0, "is_active": true},
				{"provider_code": "PLN20", "category": "PLN_PRA", "operator": "PLN", "name": "Token PLN 20.000", "billing_mode": "charge", "nominal": 20000, "harga_jual": 21050, "status": "normal", "is_active": true},
				{"provider_code": "ML86", "category": "GAME", "operator": "MOBILE LEGENDS", "name": "Mobile Legends 86 Diamonds", "billing_mode": "markup", "harga_jual": 20000, "status": "normal", "is_active": true},
				{"provider_code": "PDAMSBY", "category": "PDAM", "operator": "PDAM", "name": "Cek Tagihan PDAM Surabaya", "billing_mode": "charge", "harga_jual": 0, "status": "normal", "is_active": true},
				{"provider_code": "BPJSKES", "category": "PPOB", "operator": "BPJS", "name": "BPJS Kesehatan", "billing_mode": "charge", "harga_jual": 0, "status": "normal", "is_active": true},
			}, f.catalog...)})
		case "/v1.0/ppob/pln-token":
			out(map[string]any{"status": "success", "data": map[string]any{"items": []map[string]any{{"product_code": "PLN20", "bill_amount": 20000}}}})
		case "/v1.0/ppob/inquiry":
			if in["customer_no"] == "404" {
				w.WriteHeader(400)
				out(map[string]any{"status": "error", "message": "Tagihan sudah terbayar"})
				return
			}
			f.inquiries++
			out(map[string]any{"status": "success", "data": map[string]any{"inquiry_ref": "INQ-" + strconv.Itoa(f.inquiries), "customer_name": "Parjinah",
				"bill_amount": f.bill, "admin_fee": 2500, "final_price": f.bill + 1700, "period": "SEP 26"}})
		case "/v1.0/ppob/topup":
			f.topups = append(f.topups, in)
			if f.code != 200 {
				w.WriteHeader(f.code)
				out(map[string]any{"status": "error", "message": "Saldo tidak cukup"})
				return
			}
			out(map[string]any{"status": "success", "data": map[string]any{"tx_uuid": "tx-" + in["external_id"].(string), "status": f.answer, "external_id": in["external_id"]}})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeAidiPay) last() (int, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.topups) == 0 {
		return 0, ""
	}
	return len(f.topups), f.topups[len(f.topups)-1]["external_id"].(string)
}

func setupAidiPayToko(t *testing.T) (*tokoEnv, *fakeAidiPay) {
	t.Helper()
	ap := newFakeAidiPay(t)
	t.Setenv("PAYMENT_GATEWAY", "aidipay")
	t.Setenv("AIDIPAY_API_KEY", "apkey")
	t.Setenv("AIDIPAY_PROJECT_ID", "MC-1")
	t.Setenv("AIDIPAY_WEBHOOK_SECRET", apSecret)
	t.Setenv("AIDIPAY_BASE_URL", ap.srv.URL)
	return setupToko(t), ap
}

func (e *tokoEnv) apCallback(t *testing.T, path string, body map[string]any, secret string) *arvestest.Response {
	t.Helper()
	raw, _ := json.Marshal(body)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "." + string(raw)))
	req := httptest.NewRequest("POST", "/api/webhook/aidipay"+path, strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-AidiPay-Signature", "t="+ts+",v1="+hex.EncodeToString(m.Sum(nil)))
	return arvestest.New(t, routesHandler(e.app)).Do(req)
}

func vaNotice(tr models.Transaction, orderID string) map[string]any {
	no := deref(tr.AidiPayPayCode)
	return map[string]any{"partnerServiceId": "  880", "customerNo": no[3:], "virtualAccountNo": no, "trxId": orderID}
}

func TestAidiPayVACallbackChecksStatusFirst(t *testing.T) {
	e, ap := setupAidiPayToko(t)
	s := e.seed(t)
	c := pembeli(t, e)
	orderID, url := e.mtOrder(t, c, s.diamond.ID, s.va.ID, "111")
	tr := e.tx(t, orderID)
	if url != "" || !toko.IsAidiPay(tr) || deref(tr.AidiPayPayCode) != "88001" || tr.AidiPayExpiry == nil || tr.IpaymuSessionID != nil {
		t.Fatalf("pesanan AidiPay tidak tercatat: %q %+v", url, tr)
	}
	c.Get("/history/"+orderID).AssertOK().AssertSee("Menunggu Pembayaran", "88001")

	path := "/v1.0/transfer-va/payment"
	e.apCallback(t, path, vaNotice(tr, orderID), "salah").AssertStatus(401)
	// Callback bertanda tangan benar, tetapi AidiPay masih bilang menunggu.
	e.apCallback(t, path, vaNotice(tr, orderID), apSecret).AssertOK()
	if e.tx(t, orderID).PaymentStatus != "pending" || e.vip.orderCount() != 0 {
		t.Fatal("isi callback tidak boleh melunasi")
	}
	other := vaNotice(tr, orderID)
	other["virtualAccountNo"] = "999"
	e.apCallback(t, path, other, apSecret).AssertStatus(400)

	ap.mu.Lock()
	ap.paid["88001"] = true
	ap.mu.Unlock()
	for range 2 {
		e.apCallback(t, path, vaNotice(tr, orderID), apSecret).AssertOK().AssertSee("2000000")
	}
	if tr = e.tx(t, orderID); tr.PaymentStatus != "settlement" || e.vip.orderCount() != 1 {
		t.Fatalf("lunas harus diproses sekali: %s, %d order", tr.PaymentStatus, e.vip.orderCount())
	}
}

func TestAidiPayPPOB(t *testing.T) {
	e, ap := setupAidiPayToko(t)
	s := e.seed(t)
	c := pembeli(t, e)
	ctx := context.Background()
	db := e.app.DB

	if r := e.svc.SyncProducts(ctx, toko.SyncPrepaid, "aidipay"); !r.OK || r.Data.Inserted != 6 || r.Data.Skipped != 0 {
		t.Fatalf("sync: %+v", r)
	}
	p, err := database.For[models.Product](db).Where("buyer_sku_code", "AP-TSEL10").First(ctx)
	if err != nil || p.Provider != "aidipay" || p.Price != 10250 || p.Category != "Pulsa" || p.Brand != "TELKOMSEL" {
		t.Fatalf("produk: %+v %v", p, err)
	}
	// Game ikut aktif seperti produk lain.
	g, err := database.For[models.Product](db).Where("buyer_sku_code", "AP-ML86").First(ctx)
	if err != nil || g.ProductType != "gamefeature" || !g.IsActive || g.Category != "Game" {
		t.Fatalf("game: %+v %v", g, err)
	}
	// Saldo VIP kosong tidak menghalangi: saldonya di AidiPay.
	e.setSaldo(t, 0)

	order := func() (string, models.Transaction) {
		id, _ := e.mtOrder(t, c, p.ID, s.va.ID, "081234567890")
		tr := e.tx(t, id)
		ap.mu.Lock()
		ap.paid[deref(tr.AidiPayPayCode)] = true
		ap.mu.Unlock()
		e.apCallback(t, "/v1.0/transfer-va/payment", vaNotice(tr, id), apSecret).AssertOK()
		return id, e.tx(t, id)
	}
	event := func(tr models.Transaction, ext, status string) {
		e.apCallback(t, "", map[string]any{"event_type": "ppob.transaction.updated", "tx_uuid": "tx-" + ext, "external_id": ext,
			"status": status, "serial_number": "SN-1"}, apSecret).AssertOK()
	}

	id, tr := order()
	if n, ext := ap.last(); n != 1 || ext != id || ap.topups[0]["product_code"] != "TSEL10" || e.vip.orderCount() != 0 ||
		tr.Provider != "aidipay" || tr.DigiflazzStatus != "pending" || tr.SaldoDebitedAt != nil || e.saldo(t) != 0 {
		t.Fatalf("topup: %d %q %+v", n, ext, tr)
	}
	event(tr, id, "SUCCESS")
	if tr = e.tx(t, id); tr.DigiflazzStatus != "success" || deref(tr.SerialNumber) != "SN-1" {
		t.Fatalf("sukses: %+v", tr)
	}
	event(tr, id, "FAILED") // kabar terlambat tidak mengubah pesanan sukses
	if e.tx(t, id).DigiflazzStatus != "success" {
		t.Fatal("status sukses berubah")
	}

	// Jawaban pertama FAILED tanpa alasan; alasannya menyusul lewat callback.
	ap.mu.Lock()
	ap.answer = "FAILED"
	ap.mu.Unlock()
	id, tr = order()
	if tr = e.tx(t, id); deref(tr.LastErrorCode) != "AP_FAILED" || !strings.Contains(deref(tr.StatusMessage), "tanpa alasan") {
		t.Fatalf("tanpa alasan: %+v", tr)
	}
	e.apCallback(t, "", map[string]any{"event_type": "ppob.transaction.updated", "tx_uuid": "tx-" + id, "external_id": id,
		"status": "FAILED", "status_message": "Duplikat transaksi"}, apSecret).AssertOK()
	if tr = e.tx(t, id); !strings.Contains(deref(tr.StatusMessage), "Duplikat transaksi") {
		t.Fatalf("alasan: %q", deref(tr.StatusMessage))
	}
	// Proses ulang memakai external_id baru; sukses dari percobaan lama tetap
	// dicatat, jadi pesanan tidak dikirim lagi.
	ap.mu.Lock()
	ap.answer = "PENDING"
	ap.mu.Unlock()
	if _, ok, err := e.svc.ForceRetry(ctx, tr.ID); err != nil || !ok {
		t.Fatal(ok, err)
	}
	_, baru := ap.last()
	if !strings.HasPrefix(baru, "AR") || len(baru) != 18 {
		t.Fatal("external_id lama dipakai ulang", baru)
	}
	event(tr, id, "SUCCESS")
	if tr = e.tx(t, id); tr.DigiflazzStatus != "success" {
		t.Fatalf("sukses percobaan lama: %+v", tr)
	}
	sebelum, _ := ap.last()

	// Gagal lalu dikirim ulang admin: external_id harus baru.
	id, tr = order()
	event(tr, id, "FAILED")
	if tr = e.tx(t, id); deref(tr.LastErrorCode) != "AP_FAILED" || tr.NextRetryAt != nil {
		t.Fatalf("gagal: %+v", tr)
	}
	if err := e.svc.ProcessTopup(ctx, tr.ID); err != nil {
		t.Fatal(err)
	}
	if n, _ := ap.last(); n != sebelum+1 {
		t.Fatal("pesanan gagal tidak boleh dikirim ulang sendiri")
	}
	if _, ok, err := e.svc.ForceRetry(ctx, tr.ID); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if n, ext := ap.last(); n != sebelum+2 || !strings.HasPrefix(ext, "AR") || ext == baru {
		t.Fatalf("external_id baru: %d %q", n, ext)
	}
	// Callback dengan ref acak ketemu pesanannya walau tx_uuid belum dikenal;
	// sukses dari ref lama sesudahnya ditandai terisi dua kali.
	_, acak := ap.last()
	lain := func(ext, uuid string) {
		e.apCallback(t, "", map[string]any{"event_type": "ppob.transaction.updated", "tx_uuid": uuid, "external_id": ext,
			"status": "SUCCESS", "serial_number": "SN-9"}, apSecret).AssertOK()
	}
	lain(acak, "tx-acak")
	if tr = e.tx(t, id); tr.DigiflazzStatus != "success" {
		t.Fatalf("sukses ref acak: %+v", tr)
	}
	lain(id, "tx-lama")
	if tr = e.tx(t, id); !strings.Contains(deref(tr.StatusMessage), "juga sukses") {
		t.Fatalf("ganda: %q", deref(tr.StatusMessage))
	}

	// Gagal tanpa alasan, alasan "nomor salah" menyusul lewat callback: pembeli
	// diminta mengecek nomornya, sekali saja.
	ap.mu.Lock()
	ap.answer = "FAILED"
	ap.mu.Unlock()
	id, tr = order()
	ap.mu.Lock()
	ap.answer = "PENDING"
	ap.mu.Unlock()
	for range 2 {
		e.apCallback(t, "", map[string]any{"event_type": "ppob.transaction.updated", "tx_uuid": "tx-" + id, "external_id": id,
			"status": "FAILED", "status_message": "Nomor ponsel tidak benar, digit kurang atau lebih."}, apSecret).AssertOK()
		e.svc.Wait()
	}
	var cek []string
	for _, m := range e.wa.find("PESANAN BELUM BERHASIL") {
		if m["ref"] == "arvemart:"+id+":cek-tujuan" {
			cek = append(cek, m["text"])
		}
	}
	if len(cek) != 1 || !strings.Contains(cek[0], "Nomor HP: "+tr.CustomerNo) || strings.Contains(cek[0], "digit") {
		t.Fatalf("WA cek nomor susulan: %q", cek)
	}

	// Callback format AidiPay dan tanda tangan PPOB atas isi saja.
	token, err := database.For[models.Product](db).Where("buyer_sku_code", "AP-PLN20").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tid, _ := e.mtOrder(t, c, token.ID, s.va.ID, "12345678901")
	ap.mu.Lock()
	ap.paid[deref(e.tx(t, tid).AidiPayPayCode)] = true
	ap.mu.Unlock()
	e.apCallback(t, "/v1.0/transfer-va/payment", map[string]any{"transaction_uuid": "u1", "external_id": tid,
		"status": "PAID", "payment_method": "VIRTUAL_ACCOUNT"}, apSecret).AssertOK()
	ap.mu.Lock()
	sent := ap.topups[len(ap.topups)-1]
	ap.mu.Unlock()
	if sent["external_id"] != tid || sent["bill_amount"] != float64(20000) || sent["inquiry_ref"] != nil {
		t.Fatalf("token PLN: %v", sent)
	}
	body, _ := json.Marshal(map[string]any{"event_type": "ppob.transaction.updated", "tx_uuid": "tx-" + tid,
		"external_id": tid, "status": "SUCCESS", "serial_number": "1111"})
	m := hmac.New(sha256.New, []byte(apSecret))
	m.Write(body)
	req := httptest.NewRequest("POST", "/api/webhook/aidipay", strings.NewReader(string(body)))
	req.Header.Set("X-AidiPay-Signature", hex.EncodeToString(m.Sum(nil)))
	arvestest.New(t, routesHandler(e.app)).Do(req).AssertOK()
	if tr = e.tx(t, tid); tr.DigiflazzStatus != "success" || deref(tr.SerialNumber) != "1111" {
		t.Fatalf("callback isi saja: %+v", tr)
	}

	// Saldo AidiPay kurang: dijadwalkan ulang, bukan digagalkan.
	ap.mu.Lock()
	ap.code = 402
	ap.mu.Unlock()
	id, tr = order()
	if deref(tr.LastErrorCode) != "INSUFF" || tr.NextRetryAt == nil || tr.DigiflazzStatus != "pending" {
		t.Fatalf("saldo kurang: %+v", tr)
	}
}

func TestAidiPayTagihan(t *testing.T) {
	e, ap := setupAidiPayToko(t)
	s := e.seed(t)
	c := pembeli(t, e)
	ctx := context.Background()
	db := e.app.DB
	if r := e.svc.SyncProducts(ctx, toko.SyncPrepaid, "aidipay"); !r.OK {
		t.Fatalf("sync: %+v", r)
	}
	find := func(sku string) models.Product {
		p, err := database.For[models.Product](db).Where("buyer_sku_code", sku).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	pdam := find("AP-PDAMSBY")
	// Tulisan "Cek Tagihan" dari katalog tidak ikut jadi nama produk.
	if pdam.ProductName != "PDAM Surabaya" || toko.NamaTagihan("BPJS Kesehatan (Cek Tagihan)") != "BPJS Kesehatan" || toko.NamaTagihan("Cek Tagihan") != "Cek Tagihan" {
		t.Fatalf("nama tagihan: %q", pdam.ProductName)
	}
	if !toko.IsBill(pdam) || pdam.SellingPrice != 0 || pdam.Category != "PDAM" || find("AP-BPJSKES").Category != "BPJS" {
		t.Fatalf("produk tagihan: %+v", pdam)
	}
	// Margin tidak memberi harga pada tagihan.
	if _, err := toko.RecalcPrices(ctx, db, "aidipay", ""); err == nil && find("AP-PDAMSBY").SellingPrice != 0 {
		t.Fatal("tagihan tidak boleh diberi harga")
	}

	// Halaman layanan menampilkan tombol cek tagihan, bukan harga Rp0.
	if _, err := database.For[models.Product](db).Where("id", pdam.ID).Update(ctx, map[string]any{"slug": s.diamond.Slug}); err != nil {
		t.Fatal(err)
	}
	cachedata.Bust()
	c.Get("/"+s.diamond.Slug).AssertOK().AssertSee("PDAM Surabaya", `data-bill="1"`, "Cek Tagihan", "Pilih Produk").AssertDontSee("Cek tagihan", "Pilih Nominal")

	c.JSON("POST", "/api/tagihan", map[string]any{"product_id": pdam.ID, "customer_no": "12345678"}).AssertOK().
		AssertSee(`"Pa******"`, `"total":122500`, "SEP 26").AssertDontSee("Parjinah", "INQ-", "121700")
	c.JSON("POST", "/api/tagihan", map[string]any{"product_id": pdam.ID, "customer_no": "404"}).AssertStatus(400).AssertSee("Tagihan sudah terbayar")

	order := func() (string, models.Transaction) {
		id, _ := e.mtOrder(t, c, pdam.ID, s.va.ID, "12345678")
		return id, e.tx(t, id)
	}
	pay := func(id string, tr models.Transaction) models.Transaction {
		ap.mu.Lock()
		ap.paid[deref(tr.AidiPayPayCode)] = true
		ap.mu.Unlock()
		e.apCallback(t, "/v1.0/transfer-va/payment", vaNotice(tr, id), apSecret).AssertOK()
		return e.tx(t, id)
	}

	id, tr := order()
	if tr.SellingPrice != 122500 || tr.PurchasePrice != 121700 || deref(tr.CustomerName) != "Parjinah" {
		t.Fatalf("harga dari cek tagihan: %+v", tr)
	}
	before := ap.inquiries
	tr = pay(id, tr)
	n, ext := ap.last()
	sent := ap.topups[0]
	if n != 1 || ext != id || sent["product_code"] != "PDAMSBY" || sent["inquiry_ref"] != "INQ-"+strconv.Itoa(before+1) ||
		sent["bill_amount"] != float64(120000) || tr.DigiflazzStatus != "pending" {
		t.Fatalf("bayar tagihan: %d %v %+v", n, sent, tr)
	}

	// Lebih dari satu pilihan PDAM: ditampilkan dengan kolom cari kabupaten/kota.
	air := models.Service{Name: "Air", Slug: "air", CategoryID: s.cat.ID, CustomerNoFormat: "satu_input", Field1Label: "Nomor Pelanggan", IsActive: true}
	if err := database.For[models.Service](db).Create(ctx, &air); err != nil {
		t.Fatal(err)
	}
	kab := models.Product{ProductName: "PDAM Kabupaten Sidoarjo", Slug: "air", Category: "PDAM", Brand: "PDAM", Type: "Umum", ProductType: toko.SyncPostpaid,
		SellerName: "AidiPay", BuyerSKUCode: "AP-PDAMSDA", BuyerProductStatus: true, SellerProductStatus: true, IsActive: true,
		Provider: toko.ProviderAidiPay, StartCutOff: "00:00", EndCutOff: "00:00", Stock: "0"}
	if err := database.For[models.Product](db).Create(ctx, &kab); err != nil {
		t.Fatal(err)
	}
	mjk := kab
	mjk.ID, mjk.ProductName, mjk.BuyerSKUCode = 0, "PDAM Kota Mojokerto", "AP-PDAMMJK"
	if err := database.For[models.Product](db).Create(ctx, &mjk); err != nil {
		t.Fatal(err)
	}
	cachedata.Bust()
	c.Get("/air").AssertOK().AssertSee("Cari kabupaten/kota...", "PDAM Kabupaten Sidoarjo", "PDAM Kota Mojokerto").
		AssertDontSee("data-region hidden", " checked>", "Pilih Nominal")

	// Layanan yang isinya hanya tagihan: tanpa kartu produk, satu pilihan
	// langsung terpilih dan kolom carinya disembunyikan.
	bpjs := models.Service{Name: "BPJS", Slug: "bpjs", CategoryID: s.cat.ID, CustomerNoFormat: "satu_input", Field1Label: "Nomor VA", IsActive: true}
	if err := database.For[models.Service](db).Create(ctx, &bpjs); err != nil {
		t.Fatal(err)
	}
	if _, err := database.For[models.Product](db).Where("buyer_sku_code", "AP-BPJSKES").Update(ctx, map[string]any{"slug": "bpjs"}); err != nil {
		t.Fatal(err)
	}
	cachedata.Bust()
	c.Get("/bpjs").AssertOK().AssertSee(`data-bill-only="1"`, `data-bill-closed=""`, "data-region hidden", " checked>", "Data Pelanggan", "Cek Tagihan").
		AssertDontSee(`id="nominal"`, "Pilih Nominal", "data-preview", "belum dibuka")

	// Kunci sandbox: boleh cek tagihan, belum boleh membayar.
	t.Setenv("AIDIPAY_BASE_URL", ap.srv.URL+"/sandbox")
	c.Get("/bpjs").AssertOK().AssertSee(`data-bill-closed="1"`, "Pembayaran tagihan belum dibuka")
	c.JSON("POST", "/api/tagihan", map[string]any{"product_id": pdam.ID, "customer_no": "12345678"}).AssertOK().AssertSee(`"total":`)
	c.JSON("POST", "/api/create-transaction", map[string]any{"product_id": pdam.ID, "product_name": "PDAM", "customer_no": "12345678",
		"payment_method_name": "x", "payment_method_id": s.va.ID, "wa_pembeli": "081234", "customer_name": "Budi"}).
		AssertStatus(400).AssertSee("Pembayaran tagihan belum dibuka")
	t.Setenv("AIDIPAY_BASE_URL", ap.srv.URL)

	// Tagihan berubah setelah dibayar pembeli: tidak dikirim.
	id, tr = order()
	ap.mu.Lock()
	ap.bill = 150000
	ap.mu.Unlock()
	tr = pay(id, tr)
	if n, _ := ap.last(); n != 1 || deref(tr.LastErrorCode) != "AP_FAILED" || tr.NextRetryAt != nil {
		t.Fatalf("tagihan berubah: %d %+v", n, tr)
	}

	// Top up admin: harga custom tagihan tidak boleh di bawah biayanya.
	body := toko.Body{"product_id": float64(pdam.ID), "product_name": "-", "customer_no": "12345678"}
	if _, err := e.svc.CheckoutCash(ctx, body, 1, 121700); err == nil || !strings.Contains(err.Error(), "minimal Rp") {
		t.Fatalf("di bawah biaya: %v", err)
	}
	cash, err := e.svc.CheckoutCash(ctx, body, 1, 160000)
	if err != nil || cash.SellingPrice != 160000 {
		t.Fatalf("harga custom tagihan: %v %+v", err, cash)
	}
}

// Migrasi sekali jalan: game AidiPay yang nonaktif karena bawaan lama
// diaktifkan, kecuali yang saklarnya pernah diubah admin.
func TestAidiPayGameActivationMigration(t *testing.T) {
	e, _ := setupAidiPayToko(t)
	e.seed(t)
	ctx := context.Background()
	db := e.app.DB
	if r := e.svc.SyncProducts(ctx, toko.SyncPrepaid, "aidipay"); !r.OK {
		t.Fatalf("sync: %+v", r)
	}
	get := func(sku string) models.Product {
		p, err := database.For[models.Product](db).Where("buyer_sku_code", sku).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	off := func(sku string) {
		if _, err := database.For[models.Product](db).Where("buyer_sku_code", sku).Update(ctx, map[string]any{"is_active": false}); err != nil {
			t.Fatal(err)
		}
	}
	run := func() {
		if _, err := db.Exec(ctx, "DELETE FROM migrations WHERE name = '2026_12_30_000001_aktifkan_game_aidipay'"); err != nil {
			t.Fatal(err)
		}
		if _, err := migrate.Up(ctx, db); err != nil {
			t.Fatal(err)
		}
	}

	// Pulsa yang dimatikan bukan urusan migrasi ini.
	off("AP-ML86")
	off("AP-TSEL10")
	run()
	if !get("AP-ML86").IsActive || get("AP-TSEL10").IsActive {
		t.Fatal("hanya game yang diaktifkan")
	}

	off("AP-ML86")
	row := models.AuditLog{Action: "product.toggle", TargetType: "product", TargetID: strconv.FormatInt(get("AP-ML86").ID, 10), CreatedAt: time.Now().UTC()}
	if err := database.For[models.AuditLog](db).Create(ctx, &row); err != nil {
		t.Fatal(err)
	}
	run()
	if get("AP-ML86").IsActive {
		t.Fatal("pilihan admin tidak boleh ditimpa")
	}
}

// Game lewat AidiPay: cek nickname tetap lewat VIP, ID dan zona disambung.
func TestAidiPayGameNickname(t *testing.T) {
	e, ap := setupAidiPayToko(t)
	s := e.seed(t)
	c := pembeli(t, e)
	ctx := context.Background()
	if r := e.svc.SyncProducts(ctx, toko.SyncPrepaid, "aidipay"); !r.OK {
		t.Fatalf("sync: %+v", r)
	}
	if _, err := database.For[models.Product](e.app.DB).Where("buyer_sku_code", "AP-ML86").
		Update(ctx, map[string]any{"slug": s.svc.Slug, "is_active": true}); err != nil {
		t.Fatal(err)
	}
	cachedata.Bust()
	g, err := database.For[models.Product](e.app.DB).Where("buyer_sku_code", "AP-ML86").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Bawaan: game dari VIP saja, nominal AidiPay tidak dijual.
	admin, _ := adminClient(t, e)
	c.Get("/" + s.svc.Slug).AssertOK().AssertDontSee("Mobile Legends 86 Diamonds")
	admin.Get("/admin/topup/" + s.svc.Slug).AssertOK().AssertDontSee("Mobile Legends 86 Diamonds")
	admin.Get("/admin/provider-kategori").AssertOK().AssertSee("Game dan voucher: utama")
	form := arvestest.Form{}
	for _, j := range toko.JenisProvider {
		form[j.Kode+"_utama"], form[j.Kode+"_cadangan"] = "vipreseller", ""
	}
	form["game_utama"], form["game_cadangan"] = "aidipay", "vipreseller"
	admin.Post("/admin/provider-kategori", form).AssertRedirect("/admin/provider-kategori")

	// Zona belum diuji: nominal AidiPay tidak dijual ke pembeli.
	c.Get("/" + s.svc.Slug).AssertOK().AssertDontSee("Mobile Legends 86 Diamonds")
	c.JSON("POST", "/api/create-transaction", map[string]any{"product_id": g.ID, "product_name": g.ProductName,
		"customer_no": "12345 (2000)", "payment_method_name": "x", "payment_method_id": s.va.ID, "wa_pembeli": "081234567890",
		"customer_name": "Budi"}).AssertStatus(400).AssertSee("tidak tersedia")

	// Admin mencoba satu pesanan lewat menu Topup, lalu menyalakannya.
	admin.Get("/admin/services").AssertOK().AssertSee("AidiPay ditahan: zona belum diuji")
	admin.Get("/admin/topup/" + s.svc.Slug).AssertOK().AssertSee("Mobile Legends 86 Diamonds")
	admin.Post("/admin/topup/"+s.svc.Slug, arvestest.Form{"field1": "123", "field2": "456", "product_id": fmt.Sprint(g.ID),
		"customer_name": "Uji", "agree": "1"})
	ap.mu.Lock()
	if len(ap.topups) != 1 || ap.topups[0]["customer_no"] != "123456" || ap.topups[0]["product_code"] != "ML86" {
		ap.mu.Unlock()
		t.Fatalf("uji admin: %v", ap.topups)
	}
	ap.mu.Unlock()
	c.Get("/" + s.svc.Slug).AssertOK().AssertDontSee("Mobile Legends 86 Diamonds")
	admin.Post(fmt.Sprintf("/admin/services/%d/aidipay-zona", s.svc.ID), arvestest.Form{"on": "1"}).AssertRedirect("/admin/services")

	c.Get("/"+s.svc.Slug).AssertOK().AssertSee("Mobile Legends 86 Diamonds", `data-nick="mobile-legends"`)
	c.JSON("POST", "/api/cek-nickname", map[string]any{"service": s.svc.Slug, "target": "12345", "zone": "2000"}).
		AssertOK().AssertSee(`"success":true`, "nickname")
	id, _ := e.mtOrder(t, c, g.ID, s.va.ID, "12345 (2000)")
	ap.mu.Lock()
	ap.paid[deref(e.tx(t, id).AidiPayPayCode)] = true
	ap.mu.Unlock()
	e.apCallback(t, "/v1.0/transfer-va/payment", vaNotice(e.tx(t, id), id), apSecret).AssertOK()
	ap.mu.Lock()
	defer ap.mu.Unlock()
	if len(ap.topups) != 2 || ap.topups[1]["customer_no"] != "123452000" || ap.topups[1]["product_code"] != "ML86" || e.vip.orderCount() != 0 {
		t.Fatalf("topup game: %v", ap.topups)
	}
}

func TestAidiPaySyncMethods(t *testing.T) {
	e, _ := setupAidiPayToko(t)
	e.seed(t)
	ctx := context.Background()
	admin, _ := adminClient(t, e)
	admin.Post("/admin/payment-method/sync-aidipay", nil).AssertRedirect("/admin/payment-method")
	methods := database.For[models.PaymentMethod](e.app.DB)
	bri, err := methods.Where("code", "bri").First(ctx)
	if err != nil || bri.Type != "bank_transfer" || bri.NominalFee != 4250 || !bri.IsActive {
		t.Fatalf("channel baru: %+v %v", bri, err)
	}
	qris, err := database.For[models.PaymentMethod](e.app.DB).Where("code", "qris").First(ctx)
	if err != nil || qris.IsActive {
		t.Fatalf("metode di luar AidiPay harus nonaktif: %+v %v", qris, err)
	}
}

// AidiPay menganggap callback gagal bila dijawab selain 2xx. Callback yang
// bertanda tangan benar harus diterima walau bukan kabar pesanan toko, dan
// walau Callback URL disimpan dengan garis miring di ujung.
func TestAidiPayCallbackSelaluDiterima(t *testing.T) {
	e, _ := setupAidiPayToko(t)
	routes.Bungkus(e.app)
	for path, body := range map[string]map[string]any{
		"":                          {"transaction_uuid": "x", "reference_no": "R", "status": "PAID", "amount": 20000},
		"/":                         {"external_id": "TOPUP-1", "status": "PAID"},
		"//v1.0/qr/qr-mpm-notify":   {"external_id": "TOPUP-2", "status": "PAID"},
		"/v1.0/credit-card/notify":  {"external_id": "TOPUP-3", "status": "PAID"},
		"/v1.0/transfer-va/payment": {"trxId": "TOPUP-4"},
	} {
		e.apCallback(t, path, body, apSecret).AssertOK()
		e.apCallback(t, path, body, "salah").AssertStatus(401)
	}
}

// Callback QRIS dari produksi: format AidiPay tanpa nomor pesanan.
func TestAidiPayQRISTanpaNomorPesanan(t *testing.T) {
	for _, queryTahu := range []bool{true, false} {
		e, ap := setupAidiPayToko(t)
		s := e.seed(t)
		orderID, _ := e.mtOrder(t, pembeli(t, e), s.diamond.ID, s.qris.ID, "111")
		tr := e.tx(t, orderID)
		ref := deref(tr.AidiPayReference)
		ref = ref[strings.LastIndexByte(ref, '|')+1:]
		if !strings.HasPrefix(ref, "QR-") {
			t.Fatalf("referensi %q", deref(tr.AidiPayReference))
		}
		notice := func(reference string, amount float64) map[string]any {
			return map[string]any{"transaction_uuid": "u-1", "reference_no": reference, "external_id": "", "merchant_ref": "",
				"payment_method": "QRIS", "channel": "QRIS_MPM", "amount": amount, "status": "PAID",
				"additional_data": map[string]any{"partner_reference_no": ""}}
		}
		path := "/v1.0/qr/qr-mpm-notify"
		e.apCallback(t, path, notice(ref, tr.GrossAmount), "salah").AssertStatus(401)
		e.apCallback(t, path, notice("QR-999", tr.GrossAmount), apSecret).AssertOK()
		e.apCallback(t, path, notice(ref, tr.GrossAmount-100), apSecret).AssertOK()
		if e.tx(t, orderID).PaymentStatus != "pending" || e.vip.orderCount() != 0 {
			t.Fatal("referensi atau nominal lain tidak boleh melunasi")
		}
		// Sudah terlanjur ditutup sebagai kedaluwarsa: callback PAID membukanya lagi.
		if !queryTahu {
			if _, err := e.svc.ExpireOrder(context.Background(), orderID); err != nil {
				t.Fatal(err)
			}
		}
		if queryTahu {
			ap.mu.Lock()
			ap.paid[ref] = true
			ap.mu.Unlock()
		}
		for range 2 {
			e.apCallback(t, path, notice(ref, tr.GrossAmount), apSecret).AssertOK()
		}
		if tr = e.tx(t, orderID); tr.PaymentStatus != "settlement" || e.vip.orderCount() != 1 {
			t.Fatalf("query tahu=%v: %s, %d order", queryTahu, tr.PaymentStatus, e.vip.orderCount())
		}
	}
}

// AidiPay menjawab 502 untuk e-wallet: pembeli dapat pesan yang jelas.
func TestAidiPayGangguanGateway(t *testing.T) {
	e, _ := setupAidiPayToko(t)
	s := e.seed(t)
	ctx := context.Background()
	dana, err := database.For[models.PaymentMethod](e.app.DB).Where("code", "dana").First(ctx)
	if database.IsNotFound(err) {
		dana = s.qris
		dana.ID, dana.Code, dana.Name, dana.Type = 0, "dana", "DANA", "ewallet"
		err = database.For[models.PaymentMethod](e.app.DB).Create(ctx, &dana)
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.For[models.PaymentMethod](e.app.DB).Where("id", dana.ID).Update(ctx, map[string]any{"is_active": true}); err != nil {
		t.Fatal(err)
	}
	pembeli(t, e).JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86",
		"customer_no": "111", "payment_method_name": "DANA", "payment_method_id": dana.ID, "wa_pembeli": "081234567890"}).
		AssertStatus(502).AssertSee("sedang gangguan")
}

// gameLewatAidiPay: game memakai AidiPay dengan cadangan VIP (bukan bawaan).
func gameLewatAidiPay(t *testing.T, e *tokoEnv) {
	t.Helper()
	if err := e.svc.SimpanAturanKategori(context.Background(), map[string]toko.PilihanProvider{"game": {Utama: "aidipay", Cadangan: "vipreseller"}}); err != nil {
		t.Fatal(err)
	}
	cachedata.Bust()
}
