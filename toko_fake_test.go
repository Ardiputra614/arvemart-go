package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// fakeIpaymu meniru API iPaymu: membuat pembayaran dan cek status.
type fakeIpaymu struct {
	mu       sync.Mutex
	srv      *httptest.Server
	requests []map[string]any
	badSigs  int
	status   map[string]int    // trx id -> 1/2/3
	refs     map[string]string // trx id -> ReferenceId yang dijawab saat cek status
	fail     bool
	qr       string // QrString jawaban QRIS (kosong = bawaan)
	nextTrx  int    // TransactionId pembayaran berikutnya (naik satu per pembayaran)
	amounts  map[string]float64
	noRef    bool // cek status tidak mengirim ReferenceId (iPaymu lama)
	// onCheck (jika diisi) dipanggil sebelum menjawab cek status, di luar
	// kunci; nilai >= -2 menimpa Status jawaban. Dipakai menguji callback
	// yang datang bersamaan.
	onCheck func(id string) int
}

func newFakeIpaymu(t *testing.T) *fakeIpaymu {
	f := &fakeIpaymu{status: map[string]int{}, refs: map[string]string{}, amounts: map[string]float64{}, nextTrx: 777001}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		override := -99
		if r.URL.Path == "/transaction" {
			f.mu.Lock()
			hook := f.onCheck
			f.mu.Unlock()
			if hook != nil {
				var b map[string]any
				_ = json.Unmarshal(raw, &b)
				id, _ := b["transactionId"].(string)
				override = hook(id)
			}
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("signature") != ipSign("VA123", "KEYIPAYMU", raw) || r.Header.Get("va") != "VA123" {
			f.badSigs++
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"Status":401,"Message":"unauthorized"}`))
			return
		}
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		f.requests = append(f.requests, body)
		if f.fail {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"Status":400,"Message":"channel tidak aktif"}`))
			return
		}
		data := map[string]any{}
		switch {
		case r.URL.Path == "/transaction":
			// Cek transaksi iPaymu v2: Status -2 kedaluwarsa, 0 pending,
			// 1 berhasil, 2 batal, 3 refund, 4 error, 5 gagal, 6 berhasil
			// belum settle, 7 escrow.
			id, _ := body["transactionId"].(string)
			data["TransactionId"] = id
			st := f.status[id]
			if override >= -2 {
				st = override
			}
			data["Status"] = st
			data["StatusDesc"] = map[int]string{-2: "Expired", 0: "Pending", 1: "Berhasil", 2: "Batal", 5: "Gagal"}[st]
			if ref := f.refs[id]; ref != "" && !f.noRef {
				data["ReferenceId"] = ref
			}
			if amt, ok := f.amounts[id]; ok {
				data["Amount"] = amt
			}
		case r.URL.Path == "/payment/direct":
			id := f.nextTrx
			f.nextTrx++
			data["TransactionId"] = id
			data["ReferenceId"] = body["referenceId"]
			f.refs[strconv.Itoa(id)], _ = body["referenceId"].(string)
			if amt, ok := body["amount"].(float64); ok {
				f.amounts[strconv.Itoa(id)] = amt
			}
			data["Expired"] = "2099-01-01 10:00:00"
			switch body["paymentMethod"] {
			case "va":
				data["PaymentNo"] = "8808123456789"
			case "qris":
				data["QrString"] = "00020101021226670016COM.NOBUBANK.WWW"
				if f.qr != "" {
					data["QrString"] = f.qr
				}
			case "cstore":
				data["PaymentNo"] = "ALFA12345"
			}
		default:
			data["SessionID"] = "sess-abc"
			data["Url"] = "https://sandbox.ipaymu.com/payment/sess-abc"
			data["ReferenceId"] = body["referenceId"]
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"Status": 200, "Message": "success", "Data": data})
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeIpaymu) last() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		return nil
	}
	return f.requests[len(f.requests)-1]
}

// fakeVIP meniru API VIP Reseller.
type fakeVIP struct {
	mu        sync.Mutex
	srv       *httptest.Server
	orders    []url.Values
	orderResp string // JSON jawaban order berikutnya
	status    string // JSON jawaban type=status
	catalog   map[string]string
	badAuth   int
	onOrder   func() // dipanggil sebelum menjawab order, di luar kunci
}

func newFakeVIP(t *testing.T) *fakeVIP {
	f := &fakeVIP{catalog: map[string]string{}}
	f.orderResp = `{"result":true,"message":"Pesanan dibuat","data":{"trxid":"VIP-1","data":"","status":"waiting","note":"","price":10000}}`
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if t := r.PostForm.Get("type"); t == "order" || t == "pay-pasca" {
			f.mu.Lock()
			hook := f.onOrder
			f.mu.Unlock()
			if hook != nil {
				hook()
			}
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.PostForm.Get("key") != "KEYVIP-0123456789abcdefghij" || r.PostForm.Get("sign") != vipSign() {
			f.badAuth++
			_, _ = w.Write([]byte(`{"result":false,"message":"API Key not registered."}`))
			return
		}
		switch r.PostForm.Get("type") {
		case "order", "pay-pasca":
			f.orders = append(f.orders, r.PostForm)
			_, _ = w.Write([]byte(f.orderResp))
		case "status":
			_, _ = w.Write([]byte(f.status))
		case "services", "service":
			_, _ = w.Write([]byte(f.catalog[r.URL.Path]))
		case "get-nickname":
			switch {
			case r.PostForm.Get("code") == "mobile-legends-region" || r.PostForm.Get("target") == "000":
				_, _ = w.Write([]byte(`{"result":false,"message":"Data tidak ditemukan"}`))
			default:
				_, _ = w.Write([]byte(`{"result":true,"data":"Itacimo ` + r.PostForm.Get("code") + ` ` + r.PostForm.Get("additional_target") + `","message":"Success."}`))
			}
		case "inq-pasca":
			if r.PostForm.Get("data_no") == "999" {
				_, _ = w.Write([]byte(`{"result":false,"message":"Nomor tidak ditemukan","data":{"rc":"14"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"result":true,"message":"ok","data":{"account":{"no":"` + r.PostForm.Get("data_no") + `","name":"BUDI PLN"},"service":"PLN","price":{"bill":50000,"admin":2500,"total":52500}}}`))
		default:
			if r.URL.Path == "/profile" {
				_, _ = w.Write([]byte(`{"result":true,"data":{"full_name":"Toko","balance":250000,"level":"basic"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"result":false,"message":"type tidak dikenal"}`))
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func vipSign() string { return md5hex("APIIDVIP" + "KEYVIP-0123456789abcdefghij") }

func (f *fakeVIP) orderCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.orders)
}

// fakeWA meniru wa-gateway.
type fakeWA struct {
	mu   sync.Mutex
	srv  *httptest.Server
	msgs []map[string]string
}

func newFakeWA(t *testing.T) *fakeWA {
	f := &fakeWA{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/messages" || r.Header.Get("Authorization") != "Bearer WAKEY" {
			w.WriteHeader(401)
			return
		}
		var m map[string]string
		_ = json.NewDecoder(r.Body).Decode(&m)
		f.mu.Lock()
		f.msgs = append(f.msgs, m)
		f.mu.Unlock()
		w.WriteHeader(202)
		_, _ = w.Write([]byte(`{"message":{"status":"queued"},"duplicate":false}`))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeWA) find(sub string) []map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []map[string]string
	for _, m := range f.msgs {
		if strings.Contains(m["text"], sub) {
			out = append(out, m)
		}
	}
	return out
}

type tokoEnv struct {
	app   *foundation.App
	c     *arvestest.Client
	svc   *toko.Service
	ip    *fakeIpaymu
	vip   *fakeVIP
	wa    *fakeWA
	later []int64 // transaksi yang dijadwalkan ulang dengan jeda
	mu    sync.Mutex
}

// setupToko menyiapkan app dengan iPaymu, VIP Reseller dan wa-gateway palsu.
// Job topup dijalankan langsung (bukan lewat queue) supaya tes pasti.
func setupToko(t *testing.T, extraEnv ...string) *tokoEnv {
	t.Helper()
	e := &tokoEnv{ip: newFakeIpaymu(t), vip: newFakeVIP(t), wa: newFakeWA(t)}
	t.Setenv("IPAYMU_BASE_URL", e.ip.srv.URL)
	t.Setenv("IPAYMU_VA", "VA123")
	t.Setenv("IPAYMU_API_KEY", "KEYIPAYMU")
	t.Setenv("VIP_RESELLER_BASE_URL", e.vip.srv.URL)
	t.Setenv("VIP_RESELLER_API_ID", "APIIDVIP")
	t.Setenv("VIP_RESELLER_API_KEY", "KEYVIP-0123456789abcdefghij")
	t.Setenv("VIP_RESELLER_SIGN", "")
	t.Setenv("GOPAY_GAMES", "off") // tes tidak boleh memanggil situs asli
	t.Setenv("WA_GATEWAY_URL", e.wa.srv.URL)
	t.Setenv("WA_GATEWAY_KEY", "WAKEY")
	t.Setenv("WA_ADMIN", "6281100000000")
	e.app, e.c = setup(t, extraEnv...)
	e.svc = toko.Of(e.app)
	e.svc.Dispatch = func(ctx context.Context, id int64, delay time.Duration) {
		if delay > 0 {
			e.mu.Lock()
			e.later = append(e.later, id)
			e.mu.Unlock()
			return
		}
		if err := e.svc.ProcessTopup(context.WithoutCancel(ctx), id); err != nil {
			t.Errorf("ProcessTopup(%d): %v", id, err)
		}
	}
	t.Cleanup(e.svc.Wait)
	return e
}

// seed mengisi kategori, layanan, produk, metode bayar dan saldo.
type seeded struct {
	cat      models.Category
	pln      models.Category
	svc      models.Service
	plnSvc   models.Service
	sosmed   models.Service
	diamond  models.Product
	diamond2 models.Product
	follower models.Product
	token    models.Product
	qris     models.PaymentMethod
	va       models.PaymentMethod
	wallet   models.PaymentMethod
	shop     models.PaymentMethod
}

func ptr[T any](v T) *T { return &v }

func (e *tokoEnv) seed(t *testing.T) seeded {
	t.Helper()
	ctx := context.Background()
	db := e.app.DB
	var s seeded
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s.cat = models.Category{Name: "Games", IsActive: true}
	must(database.For[models.Category](db).Create(ctx, &s.cat))
	s.pln = models.Category{Name: "PLN", IsActive: true}
	must(database.For[models.Category](db).Create(ctx, &s.pln))
	s.svc = models.Service{Name: "Mobile Legends", Slug: "mobile-legends", CategoryID: s.cat.ID, CustomerNoFormat: "dua_input",
		Field1Label: "User ID", Field1Placeholder: "Masukkan User ID", Field2Label: ptr("Zone ID"), Field2Placeholder: ptr("Zone"),
		Logo: ptr("https://res.cloudinary.com/demo/ml.png"), Description: ptr("Top up diamond Mobile Legends"),
		HowToTopup: ptr("Masukkan User ID dan Zone ID"), IsActive: true, IsPopular: true}
	must(database.For[models.Service](db).Create(ctx, &s.svc))
	s.plnSvc = models.Service{Name: "Token PLN", Slug: "token-pln", CategoryID: s.pln.ID, CustomerNoFormat: "satu_input",
		Field1Label: "Nomor Meter", Field1Placeholder: "Nomor meter", IsActive: true}
	must(database.For[models.Service](db).Create(ctx, &s.plnSvc))
	s.sosmed = models.Service{Name: "Instagram Followers", Slug: "instagram-followers", CategoryID: s.cat.ID, CustomerNoFormat: "satu_input",
		Field1Label: "Username", Field1Placeholder: "username", IsActive: true}
	must(database.For[models.Service](db).Create(ctx, &s.sosmed))
	off := models.Service{Name: "Layanan Mati", Slug: "layanan-mati", CategoryID: s.cat.ID, CustomerNoFormat: "satu_input", Field1Label: "ID", Field1Placeholder: "ID"}
	must(database.For[models.Service](db).Create(ctx, &off))

	base := models.Product{Category: "Diamond", Brand: "MOBILE LEGENDS", Type: "Umum", ProductType: "prepaid", SellerName: "VIPayment",
		BuyerProductStatus: true, SellerProductStatus: true, IsActive: true, Stock: "0", MinQuantity: 1, MaxQuantity: 1,
		StartCutOff: "00:00", EndCutOff: "00:00", Provider: "vipreseller", UnlimitedStock: true, MaxRetry: 3, RetryInterval: 5}
	s.diamond = base
	s.diamond.ProductName, s.diamond.Slug, s.diamond.Price, s.diamond.SellingPrice, s.diamond.BuyerSKUCode = "86 Diamonds", "mobile-legends", 19000, 20000, "ML86"
	must(database.For[models.Product](db).Create(ctx, &s.diamond))
	s.diamond2 = base
	s.diamond2.ProductName, s.diamond2.Slug, s.diamond2.Price, s.diamond2.SellingPrice, s.diamond2.BuyerSKUCode = "5 Diamonds", "mobile-legends", 1300, 1500, "ML5"
	must(database.For[models.Product](db).Create(ctx, &s.diamond2))
	hidden := base
	hidden.ProductName, hidden.Slug, hidden.Price, hidden.SellingPrice, hidden.BuyerSKUCode, hidden.SellerProductStatus = "Habis", "mobile-legends", 1, 2, "MLX", false
	must(database.For[models.Product](db).Create(ctx, &hidden))
	s.follower = base
	s.follower.ProductName, s.follower.Slug, s.follower.Price, s.follower.SellingPrice, s.follower.BuyerSKUCode = "IG Followers", "instagram-followers", 10, 15, "IGF1"
	s.follower.ProductType, s.follower.Category, s.follower.MinQuantity, s.follower.MaxQuantity = "socialmedia", "Instagram", 100, 1000
	must(database.For[models.Product](db).Create(ctx, &s.follower))
	s.token = base
	s.token.ProductName, s.token.Slug, s.token.Price, s.token.SellingPrice, s.token.BuyerSKUCode = "Token 20.000", "token-pln", 20100, 21000, "PLN20"
	s.token.Category = "PLN"
	must(database.For[models.Product](db).Create(ctx, &s.token))
	pasca := models.ProductPasca{ProductName: "PLN Pascabayar", Slug: "pln-pasca", Category: "PLN", Brand: "PLN", Type: "Umum", ProductType: "postpaid",
		SellerName: "VIPayment", BuyerSKUCode: "PLNPASCA", BuyerProductStatus: true, SellerProductStatus: true, StartCutOff: "00:00", EndCutOff: "00:00", Admin: 2500, Desc: "PLN"}
	must(database.For[models.ProductPasca](db).Create(ctx, &pasca))

	s.qris = models.PaymentMethod{Name: "QRIS", Code: "qris", Type: "qris", FeeType: "percentage", PercentageFee: 0.7, IsActive: true, SortOrder: 1}
	must(database.For[models.PaymentMethod](db).Create(ctx, &s.qris))
	s.va = models.PaymentMethod{Name: "BCA VA", Code: "bca", Type: "bank_transfer", FeeType: "flat", NominalFee: 4000, IsActive: true, SortOrder: 2}
	must(database.For[models.PaymentMethod](db).Create(ctx, &s.va))
	s.wallet = models.PaymentMethod{Name: "DANA", Code: "dana", Type: "ewallet", FeeType: "mixed", NominalFee: 500, PercentageFee: 1.5, IsActive: true, SortOrder: 3}
	must(database.For[models.PaymentMethod](db).Create(ctx, &s.wallet))
	s.shop = models.PaymentMethod{Name: "Alfamart", Code: "alfamart", Type: "cstore", FeeType: "flat", NominalFee: 2500, IsActive: true, SortOrder: 4}
	must(database.For[models.PaymentMethod](db).Create(ctx, &s.shop))
	off2 := models.PaymentMethod{Name: "Mati", Code: "mandiri", Type: "bank_transfer", FeeType: "flat", IsActive: false}
	must(database.For[models.PaymentMethod](db).Create(ctx, &off2))

	_, err := database.For[models.ProfilAplikasi](db).Where("id", ">", 0).Update(ctx, map[string]any{"saldo_vip": 100000, "application_fee": "1000", "no_wa": "0812-3456"})
	must(err)
	return s
}

// tx mengambil transaksi berdasarkan order id.
func (e *tokoEnv) tx(t *testing.T, orderID string) models.Transaction {
	t.Helper()
	tr, err := e.svc.LoadOrder(context.Background(), orderID)
	if err != nil {
		t.Fatalf("transaksi %s: %v", orderID, err)
	}
	return tr
}

// saldo membaca saldo_vip profil aplikasi.
func (e *tokoEnv) saldo(t *testing.T) float64 {
	t.Helper()
	return models.Profil(context.Background()).SaldoVip
}

// paidTx membuat transaksi QRIS lewat API lalu menandainya lunas lewat
// webhook iPaymu (tanpa tanda tangan, seperti callback iPaymu biasa).
func (e *tokoEnv) paidTx(t *testing.T, s seeded, customerNo string) models.Transaction {
	t.Helper()
	return e.payTx(t, e.pendingTx(t, s, customerNo))
}

// pendingTx membuat transaksi QRIS lewat API yang belum dibayar.
func (e *tokoEnv) pendingTx(t *testing.T, s seeded, customerNo string) models.Transaction {
	t.Helper()
	var out map[string]any
	ext := pembeli(t, e)
	ext.JSON("POST", "/api/create-transaction", map[string]any{
		"product_id": s.diamond.ID, "product_name": s.diamond.ProductName, "customer_no": customerNo,
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID, "payment_type": "qris", "wa_pembeli": "081234",
		"customer_name": "Budi",
	}).AssertOK().AssertJSON(&out)
	return e.tx(t, out["order_id"].(string))
}

// payTx menandai transaksi lunas lewat webhook iPaymu.
func (e *tokoEnv) payTx(t *testing.T, tr models.Transaction) models.Transaction {
	t.Helper()
	orderID := tr.OrderID
	ext := pembeli(t, e)
	trx := deref(tr.IpaymuSessionID)
	e.ip.mu.Lock()
	e.ip.status[trx] = 1
	e.ip.mu.Unlock()
	ext.JSON("POST", "/api/webhook/ipaymu", map[string]any{"reference_id": orderID, "trx_id": trx, "status": "berhasil", "sid": "s"}).AssertOK()
	return e.tx(t, orderID)
}

// pembeli adalah pengunjung toko: sudah membuka halaman, jadi punya cookie
// sesi dan token CSRF untuk POST API publik.
func pembeli(t *testing.T, e *tokoEnv) *arvestest.Client {
	t.Helper()
	c := arvestest.New(t, routesHandler(e.app))
	// Di mode production cookie sesi ber-Secure, sedangkan arvestest memakai
	// http, jadi cookie itu dikirim lewat header.
	var kuki []string
	for _, ck := range (&http.Response{Header: c.Get("/").AssertOK().Header}).Cookies() {
		if ck.Secure {
			kuki = append(kuki, ck.Name+"="+ck.Value)
		}
	}
	if len(kuki) > 0 {
		c.Headers["Cookie"] = strings.Join(kuki, "; ")
	}
	return c
}
