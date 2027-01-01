package main

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"

	"arvemart-go/app/cachedata"
	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

func md5hex(s string) string { h := md5.Sum([]byte(s)); return hex.EncodeToString(h[:]) }

func routesHandler(app *foundation.App) http.Handler { return app.Handler() }

func TestCatalogAPIShapes(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	c := arvestest.New(t, routesHandler(e.app))

	var cats struct {
		Message string           `json:"message"`
		Data    []map[string]any `json:"data"`
	}
	c.Get("/api/categories").AssertOK().AssertJSON(&cats)
	if cats.Message != "Berhasil" || len(cats.Data) != 2 || cats.Data[0]["name"] != "Games" || cats.Data[0]["is_active"] != true {
		t.Fatalf("categories = %+v", cats)
	}

	var svcs struct {
		Data []map[string]any `json:"data"`
		Meta map[string]any   `json:"meta"`
	}
	c.Get(fmt.Sprintf("/api/services?page=1&limit=2&category_id=%d", s.cat.ID)).AssertOK().AssertJSON(&svcs)
	if len(svcs.Data) != 2 || svcs.Meta["total"].(float64) != 2 || svcs.Meta["total_page"].(float64) != 1 || svcs.Meta["limit"].(float64) != 2 {
		t.Fatalf("services = %+v", svcs)
	}
	if cat, ok := svcs.Data[0]["category"].(map[string]any); !ok || cat["name"] != "Games" {
		t.Fatalf("layanan tanpa objek kategori: %+v", svcs.Data[0])
	}
	for _, sv := range svcs.Data {
		if sv["slug"] == "layanan-mati" {
			t.Fatal("layanan tidak aktif ikut tampil")
		}
	}

	var search struct{ Data []map[string]any }
	c.Get("/api/services/search?q=legend").AssertOK().AssertJSON(&search)
	if len(search.Data) != 1 || search.Data[0]["category_name"] != "Games" {
		t.Fatalf("search = %+v", search)
	}
	c.Get("/api/services/search?q=pln").AssertOK().AssertJSON(&search) // cocok lewat nama kategori
	if len(search.Data) != 1 || search.Data[0]["slug"] != "token-pln" {
		t.Fatalf("search kategori = %+v", search)
	}
	c.Get("/api/services/search?q=%25").AssertOK().AssertJSON(&search)
	if len(search.Data) != 0 {
		t.Fatalf("%% harus dicari apa adanya: %+v", search)
	}
	c.Get("/api/services/search").AssertOK().AssertSee(`"data":[]`)

	var pop struct{ Data []map[string]any }
	c.Get("/api/services/popular").AssertOK().AssertJSON(&pop)
	if len(pop.Data) != 1 || pop.Data[0]["slug"] != "mobile-legends" {
		t.Fatalf("popular = %+v", pop)
	}

	var one struct {
		Message string
		Data    map[string]any
	}
	c.Get("/api/service/mobile-legends").AssertOK().AssertJSON(&one)
	if one.Data["field2_label"] != "Zone ID" || one.Data["category"].(map[string]any)["id"].(float64) != float64(s.cat.ID) {
		t.Fatalf("service = %+v", one)
	}
	c.Get("/api/service/tidak-ada").AssertStatus(404).AssertSee(`"message":"Data tidak ada"`)

	var prods struct{ Data []models.Product }
	c.Get("/api/products/mobile-legends").AssertOK().AssertJSON(&prods)
	if len(prods.Data) != 2 || prods.Data[0].ProductName != "5 Diamonds" || prods.Data[1].ProductName != "86 Diamonds" {
		t.Fatalf("products = %+v", prods.Data)
	}
	c.Get("/api/products/mobile-legends").AssertSee(`"product_name":"5 Diamonds"`, `"selling_price":1500`, `"min_quantity":1`)

	var pasca struct{ Data []map[string]any }
	c.Get("/api/pasca/pln-pasca").AssertOK().AssertJSON(&pasca)
	if len(pasca.Data) != 1 || pasca.Data[0]["desc"] != "PLN" {
		t.Fatalf("pasca = %+v", pasca)
	}

	var pm struct{ Data []models.PaymentMethod }
	c.Get("/api/payment-method").AssertOK().AssertJSON(&pm)
	if len(pm.Data) != 4 || pm.Data[0].Code != "qris" {
		t.Fatalf("payment-method = %+v", pm.Data)
	}
}

func TestPriceListPage(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	if _, err := database.For[models.Product](e.app.DB).Where("id", s.diamond2.ID).Update(ctx, map[string]any{"gangguan": true}); err != nil {
		t.Fatal(err)
	}
	// Halaman awal hanya nama layanan; produk belum ikut.
	e.c.Get("/daftar-harga").AssertOK().AssertSee("Mobile Legends", "Token PLN", `name="q"`,
		`data-src="/daftar-harga/layanan/mobile-legends"`, `data-src="/daftar-harga/saran"`, `href="/daftar-harga?layanan=mobile-legends#l-mobile-legends"`).
		AssertDontSee("86 Diamonds", "Layanan Mati", `href="/daftar-harga"`)
	e.c.Get("/daftar-harga/layanan/mobile-legends").AssertOK().AssertSee("86 Diamonds", "Rp 20.000",
		">Tersedia<", `href="/mobile-legends"`).
		AssertDontSee("5 Diamonds<", ">Habis<", ">Gangguan<", ">Tidak tersedia<", "VIPayment", "ML86", "19.000", "<html")
	e.c.Get("/daftar-harga/layanan/instagram-followers").AssertOK().AssertSee("Rp 15 / item")
	e.c.Get("/daftar-harga/layanan/layanan-mati").AssertStatus(404)
	e.c.Get("/daftar-harga/saran?q=mobile").AssertOK().AssertSee(`data-saran="mobile-legends"`, `data-produk=""`).AssertDontSee("<html")
	e.c.Get("/daftar-harga/saran?q=86+diamonds").AssertOK().AssertSee(`data-produk="86 Diamonds"`, "Rp 20.000").
		AssertDontSee("VIPayment", "ML86")
	e.c.Get("/daftar-harga/saran?q=zzz").AssertOK().AssertSee("Tidak ditemukan")
	// Tanpa JavaScript.
	e.c.Get("/daftar-harga?layanan=mobile-legends").AssertOK().AssertSee("86 Diamonds")
	e.c.Get("/daftar-harga?q=diamonds").AssertOK().AssertSee(`value="diamonds"`, "86 Diamonds")
}

// Barang yang sama tampil sekali (yang termurah dan bisa dibeli) di halaman
// pesan dan daftar harga; PROMO tetap terpisah.
func TestNominalSamaTampilSekali(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	for sku, v := range map[string]struct {
		name  string
		harga int64
		ada   bool
	}{"MURAH": {"86 Diamonds (86 + 0) Instant", 19500, true}, "KOSONG": {"86 Diamonds (86 + 0)", 19100, false}, "PROMO": {"86 Diamonds PROMO", 19600, true}} {
		p := s.diamond
		p.ID, p.ProductName, p.BuyerSKUCode, p.SellingPrice, p.SellerProductStatus = 0, v.name, sku, v.harga, v.ada
		if err := database.For[models.Product](e.app.DB).Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}
	lihat := func() []string {
		var out struct{ Data []models.Product }
		e.c.Get("/api/products/mobile-legends").AssertOK().AssertJSON(&out)
		return kodeSKU(t, e, out.Data)
	}
	if got := strings.Join(lihat(), ","); got != "ML5,MURAH,PROMO" {
		t.Fatalf("tampil: %s", got)
	}
	e.c.Get("/daftar-harga/layanan/mobile-legends").AssertOK().AssertSee("Rp 19.500", "PROMO").AssertDontSee("Rp 20.000", "Rp 19.100")
	// Yang termurah habis: berikutnya yang tampil.
	if _, err := database.For[models.Product](e.app.DB).Where("buyer_sku_code", "MURAH").Update(ctx, map[string]any{"gangguan": true}); err != nil {
		t.Fatal(err)
	}
	cachedata.Bust()
	if got := strings.Join(lihat(), ","); got != "ML5,PROMO,ML86" {
		t.Fatalf("sesudah habis: %s", got)
	}
}

// Barang percobaan katalog tidak dijual, dan produk sosmed tidak tampil di
// layanan isi ulang bermerek sama.
func TestLayananTanpaUjiDanSosmedNyasar(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	for sku, v := range map[string]struct{ name, jenis string }{
		"UJI": {"86 Diamonds Tested", s.diamond.ProductType}, "IKUT": {"Shopee Followers Indonesia", s.diamond.ProductType}, "NYASAR": {"Followers Indonesia", toko.SyncSocialMedia}, "BIASA": {"Contest Pack", s.diamond.ProductType},
	} {
		p := s.diamond
		p.ID, p.ProductName, p.BuyerSKUCode, p.ProductType, p.SellingPrice = 0, v.name, sku, v.jenis, 100
		if err := database.For[models.Product](e.app.DB).Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}
	var out struct{ Data []models.Product }
	e.c.Get("/api/products/mobile-legends").AssertOK().AssertJSON(&out)
	skus := kodeSKU(t, e, out.Data)
	if got := strings.Join(skus, ","); got != "BIASA,ML5,ML86" {
		t.Fatalf("tampil: %s", got)
	}

	// "Buat otomatis" tidak memasukkan followers ke layanan saldo bermerek sama.
	db := e.app.DB
	svc := models.Service{Name: "Shopee Pay", Slug: "shopee", CategoryID: s.cat.ID, CustomerNoFormat: "satu_input", Field1Label: "Nomor", IsActive: true}
	if err := database.For[models.Service](db).Create(ctx, &svc); err != nil {
		t.Fatal(err)
	}
	produk := func(sku, jenis, brand, category, name, slug string) models.Product {
		p := s.diamond
		p.ID, p.BuyerSKUCode, p.ProductType, p.Brand, p.Category, p.ProductName, p.Slug = 0, sku, jenis, brand, category, name, slug
		p.NormalizedName = nil
		if err := database.For[models.Product](db).Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	produk("SP10", toko.SyncPrepaid, "SHOPEE", "E-Money", "Saldo Shopee 10K", "shopee")
	f := produk("FOL", toko.SyncSocialMedia, "-", "Shopee Followers", "Shopee Followers Indonesia", toko.Slug("Shopee Followers Indonesia"))
	if _, err := e.svc.AutoServices(ctx, nil); err != nil {
		t.Fatal(err)
	}
	f, err := database.For[models.Product](db).Where("id", f.ID).First(ctx)
	if err != nil || f.Slug == "shopee" {
		t.Fatalf("followers masuk layanan saldo: %q %v", f.Slug, err)
	}
}

// Nominal game yang hanya beda titik ribuan tampil sekali, yang termurah.
func TestNominalGameBedaTitik(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	for sku, v := range map[string]struct {
		name  string
		harga int64
	}{"C1": {"4680 Coins", 15724}, "C2": {"4.680 Coins", 15890}, "Z1": {"4680 ZEMs", 90000}} {
		p := s.diamond
		p.ID, p.ProductName, p.BuyerSKUCode, p.SellingPrice = 0, v.name, sku, v.harga
		if err := database.For[models.Product](e.app.DB).Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}
	var out struct{ Data []models.Product }
	e.c.Get("/api/products/mobile-legends").AssertOK().AssertJSON(&out)
	skus := kodeSKU(t, e, out.Data)
	if got := strings.Join(skus, ","); got != "ML5,C1,ML86,Z1" {
		t.Fatalf("tampil: %s", got)
	}
}

func TestServicePageSEOAndSitemap(t *testing.T) {
	e := setupToko(t)
	e.seed(t)
	c := e.c
	c.Get("/mobile-legends").AssertOK().AssertSee(
		"<title>Mobile Legends - Top Up Murah, Cepat &amp; Aman - ARVEMART</title>",
		`rel="canonical" href="http://localhost:8080/mobile-legends"`, `og:image`, `application/ld+json`,
		`"@type":"AggregateOffer"`, "86 Diamonds", "5 Diamonds", "Zone ID", "Pilih Nominal", "Metode Pembayaran",
		"QRIS", "BCA VA", "Virtual Account", "Pesan Sekarang", "Masukkan User ID dan Zone ID").
		AssertDontSee("Habis", "Mati")
	c.Get("/token-pln").AssertOK().AssertSee("Cek PLN", "Data PLN")
	// Tanpa logo: kotak inisial, latar polos tanpa banner promo, link berversi.
	c.Get("/instagram-followers").AssertOK().AssertSee(">IF</div>", "/assets/app.css?v=").AssertDontSee("banner-bawaan")
	c.Get("/mobile-legends/pascabayar").AssertOK().AssertSee("Bayar Tagihan", `/mobile-legends/pascabayar`)
	c.Get("/tidak-ada").AssertStatus(404).AssertSee("Service tidak ditemukan", "noindex")
	c.Get("/").AssertOK().AssertSee("Populer Sekarang", "Mobile Legends", "Games", "Cek Transaksi", "BCA VA")
	c.Get("/?q=legend").AssertOK().AssertSee("Hasil pencarian")
	c.Get("/sitemap.xml").AssertOK().AssertSee("http://localhost:8080/mobile-legends</loc>", "/token-pln</loc>", "/cek-transaksi</loc>", "/daftar-harga</loc>").AssertDontSee("layanan-mati")
}

// Pulsa dan kuota dalam satu layanan dikelompokkan menurut jenis produk.
func TestProductTypeHeadings(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	for i, v := range []struct{ name, jenis string }{{"Kuota 3 GB", "paket-internet"}, {"Pulsa 5.000", "pulsa-reguler"}} {
		p := s.diamond
		p.ID, p.ProductName, p.Type, p.Category, p.Slug, p.BuyerSKUCode = 0, v.name, v.jenis, "Umum", "token-pln", fmt.Sprintf("J%d", i)
		if err := database.For[models.Product](e.app.DB).Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := database.For[models.Product](e.app.DB).Where("id", s.token.ID).Update(ctx, map[string]any{"type": "pulsa-reguler", "category": "Umum"}); err != nil {
		t.Fatal(err)
	}
	body := e.c.Get("/token-pln").AssertOK().Body
	pulsa, kuota := strings.Index(body, ">Pulsa</h4>"), strings.Index(body, ">Paket Data</h4>")
	if pulsa < 0 || kuota < pulsa || strings.Contains(body, `role="tab"`) {
		t.Fatalf("judul jenis: pulsa=%d kuota=%d", pulsa, kuota)
	}
}

// Kartu nominal memakai ikon service; logo game tidak pernah dipakai di sana.
func TestNominalIcon(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	cards := func(slug string) string {
		body := e.c.Get("/" + slug).AssertOK().Body
		return body[strings.Index(body, `id="nominal"`):strings.Index(body, `id="pembayaran"`)]
	}
	// Mobile Legends punya logo tetapi belum punya ikon: kartu tanpa gambar.
	if got := cards("mobile-legends"); strings.Contains(got, "<img") {
		t.Fatal("tanpa ikon masih ada gambar di kartu")
	}
	if _, err := database.For[models.Service](e.app.DB).Where("id", s.plnSvc.ID).
		Update(context.Background(), map[string]any{"icon": "/uploads/services/petir.png", "logo": "/uploads/services/sampul.png"}); err != nil {
		t.Fatal(err)
	}
	if got := cards("token-pln"); !strings.Contains(got, "petir.png") || strings.Contains(got, "sampul.png") {
		t.Fatal("ikon service tidak tampil di kartu nominal")
	}
}

func TestBuyFromServicePage(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	c := e.c
	c.Get("/mobile-legends")
	// Form kurang lengkap kembali ke halaman layanan dengan pesan.
	c.Post("/mobile-legends", arvestest.Form{"field1": "123"}).AssertRedirect("/mobile-legends#pesan")
	c.Get("/mobile-legends").AssertSee("Wajib diisi", "Pilih produk terlebih dahulu", "Nomor WhatsApp wajib diisi", "Setujui syarat")

	res := c.Post("/mobile-legends", arvestest.Form{
		"field1": "12345 678", "field2": "(2001)", "product_id": fmt.Sprint(s.diamond.ID), "payment_method_id": fmt.Sprint(s.qris.ID),
		"customer_name": "Budi", "wa_pembeli": "081234567", "email": "budi@contoh.com", "agreed": "1",
		"selling_price": "1", // harga dari browser diabaikan
	})
	loc := res.Header.Get("Location")
	if res.Code != 303 || !strings.HasPrefix(loc, "/history/ORD-") {
		t.Fatalf("checkout: %d %s\n%s", res.Code, loc, res.Body)
	}
	orderID := strings.TrimPrefix(loc, "/history/")
	tr := e.tx(t, orderID)
	// 20000 + QRIS 0,7% (140) + biaya layanan 1000
	if tr.CustomerNo != "12345678(2001)" || tr.SellingPrice != 20000 || tr.PurchasePrice != 19000 || tr.Fee != 140 || tr.ApplicationFee != 1000 || tr.GrossAmount != 21140 {
		t.Fatalf("harga transaksi salah: %+v", tr)
	}
	if tr.PaymentStatus != "pending" || deref(tr.IpaymuQRString) == "" || tr.IpaymuExpiry == nil || tr.UserID != nil || deref(tr.PaymentType) != "qris" {
		t.Fatalf("data pembayaran salah: %+v", tr)
	}
	req := e.ip.last()
	if req["amount"].(float64) != 21140 || req["referenceId"] != orderID || req["paymentMethod"] != "qris" ||
		req["notifyUrl"] != "http://localhost:8080/api/webhook/ipaymu" || req["phone"] != "6281234567" {
		t.Fatalf("permintaan iPaymu salah: %+v", req)
	}
	e.svc.Wait()
	if m := e.wa.find("PEMBAYARAN PENDING"); len(m) != 1 || m[0]["to"] != "6281234567" || m[0]["ref"] != "arvemart:"+orderID+":pending" || !strings.Contains(m[0]["text"], "Rp 21.140") ||
		!strings.Contains(m[0]["text"], "Link pembayaran: http://localhost:8080/history/"+orderID) {
		t.Fatalf("WA pending = %+v", e.wa.msgs)
	}
	// Pembuat pesanan (tamu, browser yang sama) melihat detail lengkap.
	c.Get(loc).AssertOK().AssertSee("Menunggu Pembayaran", "QRIS", "/history/"+orderID+"/qr.png", "12345678(2001)", "Rp 21.140", "Berhasil membuat transaksi", "noindex")
	qr := c.Get(loc + "/qr.png").AssertOK()
	if qr.Header.Get("Content-Type") != "image/png" || !strings.HasPrefix(qr.Body, "\x89PNG") {
		t.Fatal("QR bukan PNG")
	}
	c.Get(loc+"/invoice").AssertOK().AssertSee("INVOICE", orderID, "Rp 21.140", "noindex")
	// Tanpa QR (atau VA/kode) halaman tetap memberi tombol Bayar.
	setPay := func(v map[string]any) {
		if _, err := database.For[models.Transaction](e.app.DB).Where("id", tr.ID).Update(context.Background(), v); err != nil {
			t.Fatal(err)
		}
	}
	setPay(map[string]any{"ipaymu_qr_string": nil, "ipaymu_response": nil, "ipaymu_payment_url": "https://bayar.contoh/x"})
	c.Get(loc).AssertSee("Bayar Sekarang", "https://bayar.contoh/x")
	setPay(map[string]any{"ipaymu_qr_string": tr.IpaymuQRString, "ipaymu_response": tr.IpaymuResponse, "ipaymu_payment_url": tr.IpaymuPaymentURL})
	c.Get(loc + "?partial=1").AssertOK().AssertSee("Informasi Transaksi").AssertDontSee("<html")

	// Sosmed: jumlah di luar batas ditolak, di dalam batas dikali harga.
	c.Get("/instagram-followers")
	c.Post("/instagram-followers", arvestest.Form{"field1": "akun", "product_id": fmt.Sprint(s.follower.ID), "payment_method_id": fmt.Sprint(s.va.ID),
		"quantity": "50", "customer_name": "B", "wa_pembeli": "081234567890", "agreed": "1"}).AssertRedirect("/instagram-followers#pesan")
	c.Get("/instagram-followers").AssertSee("Jumlah pesanan harus antara 100 dan 1000")
	res = c.Post("/instagram-followers", arvestest.Form{"field1": "akun", "product_id": fmt.Sprint(s.follower.ID), "payment_method_id": fmt.Sprint(s.va.ID),
		"quantity": "200", "customer_name": "B", "wa_pembeli": "081234567890", "agreed": "1"})
	ig := e.tx(t, strings.TrimPrefix(res.Header.Get("Location"), "/history/"))
	if ig.Quantity != 200 || ig.SellingPrice != 3000 || ig.PurchasePrice != 2000 || ig.Fee != 4000 || ig.GrossAmount != 8000 || deref(ig.IpaymuVa) != "8808123456789" {
		t.Fatalf("sosmed = %+v", ig)
	}

	// PLN: nama pelanggan diambil dari cek nomor ke VIP Reseller.
	c.Get("/token-pln")
	res = c.Post("/token-pln", arvestest.Form{"field1": "5512", "product_id": fmt.Sprint(s.token.ID), "payment_method_id": fmt.Sprint(s.wallet.ID),
		"wa_pembeli": "081234567890", "agreed": "1"})
	pln := e.tx(t, strings.TrimPrefix(res.Header.Get("Location"), "/history/"))
	if deref(pln.CustomerName) != "BUDI PLN" || deref(pln.IpaymuPaymentURL) == "" {
		t.Fatalf("pln = %+v", pln)
	}
	c.Get("/token-pln")
	c.Post("/token-pln", arvestest.Form{"field1": "999", "product_id": fmt.Sprint(s.token.ID), "payment_method_id": fmt.Sprint(s.wallet.ID),
		"wa_pembeli": "081234567890", "agreed": "1"}).AssertRedirect("/token-pln#pesan")
	c.Get("/token-pln").AssertSee("Nomor PLN tidak ditemukan")

	// Produk dari layanan lain tidak bisa dipesan lewat halaman ini.
	c.Get("/mobile-legends")
	c.Post("/mobile-legends", arvestest.Form{"field1": "1", "field2": "2", "product_id": fmt.Sprint(s.token.ID), "payment_method_id": fmt.Sprint(s.qris.ID),
		"customer_name": "B", "wa_pembeli": "081234567890", "agreed": "1"}).AssertRedirect("/mobile-legends#pesan")
}

func TestCreateTransactionAPI(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ext := pembeli(t, e)
	var out map[string]any
	ext.JSON("POST", "/api/create-transaction", map[string]any{
		"product_id": s.diamond.ID, "product_name": "86 Diamonds", "customer_no": "111", "payment_method_name": "DANA",
		"payment_method_id": s.wallet.ID, "payment_type": "ewallet", "payment_method_code": "dana",
		"selling_price": 1, "purchase_price": 1, "fee": 0, "gross_amount": 1, "user_id": 99, "wa_pembeli": "0812",
	}).AssertOK().AssertJSON(&out)
	if out["payment_url"] != "https://sandbox.ipaymu.com/payment/sess-abc" || !strings.HasPrefix(out["order_id"].(string), "ORD-") || len(out) != 2 {
		t.Fatalf("jawaban = %+v", out)
	}
	tr := e.tx(t, out["order_id"].(string))
	// DANA: mixed 500 + 1,5% dari 20000 = 800
	if tr.UserID != nil || tr.GrossAmount != 21800 || tr.Fee != 800 || deref(tr.IpaymuSessionID) != "sess-abc" {
		t.Fatalf("transaksi API = %+v", tr)
	}
	req := e.ip.last()
	if req["paymentMethod"] != "redirect" || req["paymentChannel"] != "dana" || req["returnUrl"] != "http://localhost:8080/history/"+tr.OrderID {
		t.Fatalf("redirect iPaymu = %+v", req)
	}

	ext.JSON("POST", "/api/create-transaction", map[string]any{"customer_no": "1"}).AssertStatus(400).AssertSee(`"error":"Invalid request"`, `"message":"Invalid request"`)
	ext.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "x", "customer_no": "1",
		"payment_method_name": "QRIS", "payment_type": "cash", "is_admin": true}).AssertStatus(403)
	ext.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "x", "customer_no": "1",
		"payment_method_name": "Mati", "payment_method_code": "mandiri"}).AssertStatus(400).AssertSee("Metode pembayaran tidak tersedia")
	e.ip.mu.Lock()
	e.ip.fail = true
	e.ip.mu.Unlock()
	ext.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "x", "customer_no": "1",
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID}).AssertStatus(500).AssertSee("channel tidak aktif")

	// Halaman toko sendiri (dengan cookie sesi) wajib membawa token CSRF.
	c := arvestest.New(t, routesHandler(e.app))
	c.Get("/")
	req2 := httptest.NewRequest("POST", "/api/create-transaction", strings.NewReader(`{}`))
	req2.Header.Set("Content-Type", "application/json")
	if r := c.Do(req2); r.Code != 419 {
		t.Fatalf("tanpa token CSRF = %d", r.Code)
	}
}

func TestWebhookIpaymuToVIP(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ext := pembeli(t, e)
	var out map[string]any
	ext.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86", "customer_no": "555",
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID, "wa_pembeli": "0812"}).AssertOK().AssertJSON(&out)
	orderID := out["order_id"].(string)
	body := []byte(`{"reference_id":"` + orderID + `","trx_id":777001,"status":"berhasil","sid":"sess","via":"qris","total":"21140"}`)
	send := func(sig string, raw []byte) *arvestest.Response {
		req := httptest.NewRequest("POST", "/api/webhook/ipaymu", strings.NewReader(string(raw)))
		req.Header.Set("Content-Type", "application/json")
		if sig != "" {
			req.Header.Set("X-Signature", sig)
		}
		return ext.Do(req)
	}

	// Tanda tangan salah ditolak, status tidak berubah.
	send("salah", body).AssertStatus(401)
	if tr := e.tx(t, orderID); tr.PaymentStatus != "pending" || e.vip.orderCount() != 0 {
		t.Fatalf("tanda tangan salah tetap diproses: %+v", tr)
	}
	// iPaymu menjawab pending (0) saat dicek: belum lunas.
	e.ip.mu.Lock()
	e.ip.status["777001"] = 0
	e.ip.mu.Unlock()
	send(ipCallbackSign("VA123", "KEYIPAYMU", body), body).AssertOK().AssertSee(`"status":"pending"`)
	if e.vip.orderCount() != 0 {
		t.Fatal("pesanan dikirim sebelum lunas")
	}
	// Referensi transaksi iPaymu milik pesanan lain ditolak.
	e.ip.mu.Lock()
	e.ip.status["777001"], e.ip.refs["777001"] = 1, "ORD-LAIN"
	e.ip.mu.Unlock()
	send("", body).AssertStatus(400)
	e.ip.mu.Lock()
	e.ip.refs["777001"] = orderID
	e.ip.mu.Unlock()

	// Tanda tangan benar + iPaymu menyatakan lunas: order dikirim ke VIP.
	saldo := e.saldo(t)
	send(ipCallbackSign("VA123", "KEYIPAYMU", body), body).AssertOK().AssertSee(`"status":"settlement"`, `"message":"iPaymu callback processed"`)
	tr := e.tx(t, orderID)
	if tr.PaymentStatus != "settlement" || tr.PaidAt == nil || deref(tr.TransactionID) != "777001" || deref(tr.IpaymuReference) != "777001" {
		t.Fatalf("pembayaran = %+v", tr)
	}
	if e.vip.orderCount() != 1 || e.vip.orders[0].Get("service") != "ML86" || e.vip.orders[0].Get("data_no") != "555" || e.vip.orders[0].Get("type") != "order" {
		t.Fatalf("order VIP = %+v", e.vip.orders)
	}
	if deref(tr.ProviderTrxID) != "VIP-1" || deref(tr.LastErrorCode) != toko.CodeVIPPending || tr.DigiflazzStatus != "pending" || tr.SaldoDebitedAt == nil || tr.NextRetryAt != nil {
		t.Fatalf("setelah order = %+v", tr)
	}
	if got := e.saldo(t); got != saldo-19000 {
		t.Fatalf("saldo = %v, ingin %v", got, saldo-19000)
	}
	// Callback berulang tidak memesan dua kali dan tidak memotong saldo lagi.
	send("", body).AssertOK()
	if e.vip.orderCount() != 1 || e.saldo(t) != saldo-19000 {
		t.Fatalf("pesanan dobel: %d order, saldo %v", e.vip.orderCount(), e.saldo(t))
	}
	if err := e.svc.RunDueRetries(context.Background()); err != nil || e.vip.orderCount() != 1 {
		t.Fatalf("retry terjadwal memesan ulang: %v %d", err, e.vip.orderCount())
	}

	// Form-urlencoded (format callback iPaymu) juga diterima.
	var out2 map[string]any
	ext.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond2.ID, "product_name": "5", "customer_no": "556",
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID}).AssertOK().AssertJSON(&out2)
	e.ip.mu.Lock()
	e.ip.status["777002"] = 1
	e.ip.mu.Unlock()
	req := httptest.NewRequest("POST", "/api/webhook/ipaymu", strings.NewReader("reference_id="+out2["order_id"].(string)+"&trx_id=777002&status=berhasil"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	ext.Do(req).AssertOK().AssertSee("settlement")
	ext.JSON("POST", "/api/webhook/ipaymu", map[string]any{"reference_id": "ORD-TIDAK-ADA", "trx_id": 1}).AssertStatus(404)
	ext.JSON("POST", "/api/webhook/ipaymu", map[string]any{"trx_id": 1}).AssertStatus(400).AssertSee("reference_id is empty")
}

func TestWebhookVIP(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	tr := e.paidTx(t, s, "777")
	ext := pembeli(t, e)
	hook := func(sig string, data string) *arvestest.Response {
		req := httptest.NewRequest("POST", "/api/webhook/vipreseller", strings.NewReader(`{"data":`+data+`}`))
		req.Header.Set("Content-Type", "application/json")
		if sig != "" {
			req.Header.Set("X-Client-Signature", sig)
		}
		return ext.Do(req)
	}
	hook("salah", `{"trxid":"VIP-1","status":"success","data":"SN1"}`).AssertStatus(403)
	if e.tx(t, tr.OrderID).DigiflazzStatus == "success" {
		t.Fatal("tanda tangan salah diproses")
	}

	// Sosmed sebagian: dicatat, tanpa WA ke pembeli.
	hook(vipSign(), `{"trxid":"VIP-1","status":"processing","remain":40,"count":60}`).AssertOK().AssertSee(`"status":"ok"`)
	hook(vipSign(), `{"trxid":"VIP-1","status":"processing","remain":"40","count":"60"}`).AssertOK()
	e.svc.Wait()
	got := e.tx(t, tr.OrderID)
	if got.PartialCount == nil || *got.PartialCount != 60 || *got.PartialRemain != 40 || deref(got.DigiflazzCallback) == "" {
		t.Fatalf("partial = %+v", got)
	}
	if n := len(e.wa.find("SEBAGIAN")); n != 0 {
		t.Fatalf("WA sebagian terkirim %d kali", n)
	}

	// Sukses: SN tersimpan, WA ke pembeli.
	hook(vipSign(), `{"trxid":"VIP-1","status":"success","data":"1234-5678/1,5 KWH","note":"ok"}`).AssertOK()
	e.svc.Wait()
	got = e.tx(t, tr.OrderID)
	if got.DigiflazzStatus != "success" || deref(got.SerialNumber) != "1234-5678/1,5 KWH" || got.LastErrorCode != nil {
		t.Fatalf("sukses = %+v", got)
	}
	if m := e.wa.find("TOPUP BERHASIL"); len(m) != 1 || !strings.Contains(m[0]["text"], "SN / Voucher:* 1234-5678/1,5 KWH") {
		t.Fatalf("WA sukses = %+v", e.wa.msgs)
	}
	// Callback lain setelah sukses tidak menurunkan status.
	hook(vipSign(), `{"trxid":"VIP-1","status":"error","note":"x"}`).AssertOK()
	if e.tx(t, tr.OrderID).DigiflazzStatus != "success" {
		t.Fatal("status sukses berubah")
	}
	hook(vipSign(), `{"trxid":"TIDAK-ADA","status":"success"}`).AssertOK().AssertSee(`"status":"ok"`)
	ext.Do(httptest.NewRequest("POST", "/api/webhook/vipreseller", strings.NewReader("bukan json"))).AssertStatus(400)
}

func TestWebhookVIPErrorTidakDiulang(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	tr := e.paidTx(t, s, "888")
	start := e.saldo(t) + 19000 // saldo sebelum dipotong
	ext := pembeli(t, e)
	hookErr := func(trx string) {
		req := httptest.NewRequest("POST", "/api/webhook/vipreseller", strings.NewReader(`{"data":{"trxid":"`+trx+`","status":"error","note":"Gangguan"}}`))
		req.Header.Set("X-Client-Signature", vipSign())
		ext.Do(req).AssertOK()
	}
	// Error dari provider: tidak diulang, saldo dikembalikan sekali.
	hookErr("VIP-1")
	got := e.tx(t, tr.OrderID)
	if got.SaldoDebitedAt != nil || e.saldo(t) != start || got.NextRetryAt != nil || got.DigiflazzStatus != "pending" || deref(got.LastErrorCode) != "VIP_ERR" || e.vip.orderCount() != 1 {
		t.Fatalf("setelah error: %+v (order %d, saldo %v)", got, e.vip.orderCount(), e.saldo(t))
	}
	// Callback berulang dan job yang terpanggil lagi tidak memesan ulang.
	hookErr("VIP-1")
	_ = e.svc.ProcessTopup(context.Background(), tr.ID)
	if e.vip.orderCount() != 1 || e.saldo(t) != start {
		t.Fatalf("memesan ulang: order %d, saldo %v", e.vip.orderCount(), e.saldo(t))
	}
	// Admin meminta kirim ulang; kabar error untuk transaksi lama diabaikan.
	e.vip.mu.Lock()
	e.vip.orderResp = `{"result":true,"message":"ok","data":{"trxid":"VIP-2","status":"waiting"}}`
	e.vip.mu.Unlock()
	if _, _, err := e.svc.ForceRetry(context.Background(), tr.ID); err != nil {
		t.Fatal(err)
	}
	hookErr("VIP-1")
	got = e.tx(t, tr.OrderID)
	if e.vip.orderCount() != 2 || deref(got.ProviderTrxID) != "VIP-2" || deref(got.LastErrorCode) != toko.CodeVIPPending || e.saldo(t) != start-19000 {
		t.Fatalf("kirim ulang admin: %+v (order %d, saldo %v)", got, e.vip.orderCount(), e.saldo(t))
	}
	// Ditolak saat dikirim ulang juga tidak diulang.
	e.vip.mu.Lock()
	e.vip.orderResp = `{"result":false,"message":"Saldo provider habis"}`
	e.vip.mu.Unlock()
	hookErr("VIP-2")
	if _, _, err := e.svc.ForceRetry(context.Background(), tr.ID); err != nil {
		t.Fatal(err)
	}
	got = e.tx(t, tr.OrderID)
	if got.SaldoDebitedAt != nil || e.saldo(t) != start || got.NextRetryAt != nil || deref(got.LastErrorCode) != "VIP_FAILED" || e.vip.orderCount() != 3 {
		t.Fatalf("ditolak: %+v (order %d, saldo %v)", got, e.vip.orderCount(), e.saldo(t))
	}
	e.svc.Wait()
	if len(e.wa.find("[INTERNAL] ERROR TOPUP")) == 0 {
		t.Fatal("admin tidak diberi tahu")
	}
	// "Gangguan" dan "Saldo provider habis" urusan internal: pembeli tidak
	// dikirimi apa pun.
	if m := e.wa.find("PESANAN BELUM BERHASIL"); len(m) != 0 {
		t.Fatalf("alasan internal terkirim ke pembeli: %v", m)
	}
	// Ditolak karena tujuan: pembeli diminta mengecek; ref yang sama membuat
	// wa-gateway hanya mengirim sekali.
	e.vip.mu.Lock()
	e.vip.orderResp = `{"result":false,"message":"User ID tidak ditemukan"}`
	e.vip.mu.Unlock()
	for range 2 {
		if _, _, err := e.svc.ForceRetry(context.Background(), tr.ID); err != nil {
			t.Fatal(err)
		}
		e.svc.Wait()
	}
	cek := e.wa.find("PESANAN BELUM BERHASIL")
	if len(cek) == 0 {
		t.Fatal("pembeli tidak diberi tahu")
	}
	for _, m := range cek {
		if m["ref"] != "arvemart:"+tr.OrderID+":cek-tujuan" || !strings.Contains(m["text"], tr.OrderID) ||
			!strings.Contains(m["text"], "ID akun: "+tr.CustomerNo) || strings.Contains(m["text"], "tidak ditemukan") {
			t.Fatalf("pesan pembeli: %v", m)
		}
	}
	n := e.vip.orderCount()
	_ = e.svc.ProcessTopup(context.Background(), tr.ID)
	_ = e.svc.RunDueRetries(context.Background())
	if e.saldo(t) != start || e.vip.orderCount() != n {
		t.Fatal("saldo dikembalikan dua kali")
	}
}

func TestVIPWebhookProductionIPAndInsufficientSaldo(t *testing.T) {
	e := setupToko(t, "APP_ENV", "production", "APP_DEBUG", "false", "VIP_RESELLER_WEBHOOK_IPS", "203.0.113.9")
	s := e.seed(t)
	ext := pembeli(t, e)
	req := httptest.NewRequest("POST", "/api/webhook/vipreseller", strings.NewReader(`{"data":{"trxid":"X","status":"success"}}`))
	ext.Do(req).AssertStatus(403)
	req = httptest.NewRequest("POST", "/api/webhook/vipreseller", strings.NewReader(`{"data":{"trxid":"X","status":"success"}}`))
	req.RemoteAddr = "203.0.113.9:4000"
	ext.Do(req).AssertOK()

	// Saldo berkurang setelah pesanan dibuat (misalnya habis sinkron): tidak
	// dipotong, dijadwalkan ulang dengan kode INSUFF.
	tr := e.pendingTx(t, s, "1")
	if _, err := database.For[models.ProfilAplikasi](e.app.DB).Where("id", ">", 0).Update(context.Background(), map[string]any{"saldo_vip": 100}); err != nil {
		t.Fatal(err)
	}
	tr = e.payTx(t, tr)
	if deref(tr.LastErrorCode) != "INSUFF" || tr.RetryCount != 1 || tr.SaldoDebitedAt != nil || tr.NextRetryAt == nil || e.vip.orderCount() != 0 || e.saldo(t) != 100 || len(e.later) != 1 {
		t.Fatalf("saldo kurang: %+v", tr)
	}
}

func TestCutoffDelaysOrder(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	now := time.Now().In(e.svc.Loc)
	start := now.Add(-time.Hour).Format("15:04")
	end := now.Add(time.Hour).Format("15:04")
	if _, err := database.For[models.Product](e.app.DB).Where("id", s.diamond.ID).Update(context.Background(), map[string]any{"start_cut_off": start, "end_cut_off": end}); err != nil {
		t.Fatal(err)
	}
	tr := e.paidTx(t, s, "1")
	if deref(tr.LastErrorCode) != "CUTOFF" || tr.NextRetryAt == nil || e.vip.orderCount() != 0 || tr.SaldoDebitedAt != nil {
		t.Fatalf("cut off: %+v", tr)
	}
	if !strings.Contains(deref(tr.StatusMessage), "sedang cut off ("+start+" - "+end+")") {
		t.Fatalf("pesan cut off: %s", deref(tr.StatusMessage))
	}
	var ps map[string]any
	arvestest.New(t, routesHandler(e.app)).Get("/api/payment-status/" + tr.OrderID).AssertOK().AssertJSON(&ps)
	data := ps["data"].(map[string]any)
	if data["cut_off"].(map[string]any)["status"] != "ditunda" || data["next_retry"] == nil || data["digiflazz_status"] != "pending" {
		t.Fatalf("payment-status = %+v", ps)
	}
}

func TestCutoffRules(t *testing.T) {
	at := func(hm string) time.Time {
		tm, _ := time.Parse("2006-01-02 15:04", "2026-12-20 "+hm)
		return tm
	}
	cases := []struct {
		start, end, now string
		in              bool
	}{
		{"23:00", "00:30", "23:30", true}, {"23:00", "00:30", "00:10", true}, {"23:00", "00:30", "12:00", false},
		{"01:00", "02:00", "01:30", true}, {"01:00", "02:00", "02:01", false}, {"00:00", "00:00", "10:00", false},
		{"00:00", "23:59", "10:00", true}, {"x", "02:00", "01:00", false},
	}
	for _, c := range cases {
		if got := toko.InCutoff(c.start, c.end, at(c.now)); got != c.in {
			t.Errorf("InCutoff(%s-%s @%s) = %v", c.start, c.end, c.now, got)
		}
	}
	if next := toko.CutoffEnd("23:00", "00:30", at("23:30")); next == nil || next.Format("2006-01-02 15:04") != "2026-12-21 00:35" {
		t.Fatalf("CutoffEnd malam = %v", next)
	}
	if next := toko.CutoffEnd("01:00", "02:00", at("01:10")); next == nil || next.Format("15:04") != "02:05" {
		t.Fatalf("CutoffEnd = %v", next)
	}
	if toko.CutoffEnd("01:00", "02:00", at("05:00")) != nil {
		t.Fatal("CutoffEnd di luar cut off harus nil")
	}
}

func TestVoucherValidateAndUse(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	now := time.Now().UTC()
	mk := func(v models.Voucher) {
		if err := database.For[models.Voucher](e.app.DB).Create(ctx, &v); err != nil {
			t.Fatal(err)
		}
	}
	mk(models.Voucher{Code: "HEMAT10", DiscountType: "percentage", DiscountValue: 10, MinPurchase: 10000, MaxUses: 1, ValidFrom: now.Add(-time.Hour), ValidUntil: now.Add(time.Hour), IsActive: true})
	mk(models.Voucher{Code: "POTONG", DiscountType: "flat", DiscountValue: 50000, ValidFrom: now.Add(-time.Hour), ValidUntil: now.Add(time.Hour), IsActive: true})
	mk(models.Voucher{Code: "MATI", DiscountType: "flat", DiscountValue: 1, ValidFrom: now.Add(-time.Hour), ValidUntil: now.Add(time.Hour)})
	mk(models.Voucher{Code: "LAMA", DiscountType: "flat", DiscountValue: 1, ValidFrom: now.Add(-2 * time.Hour), ValidUntil: now.Add(-time.Hour), IsActive: true})
	mk(models.Voucher{Code: "NANTI", DiscountType: "flat", DiscountValue: 1, ValidFrom: now.Add(time.Hour), ValidUntil: now.Add(2 * time.Hour), IsActive: true})

	c := pembeli(t, e)
	val := func(code string, total float64) map[string]any {
		var out map[string]any
		c.JSON("POST", "/api/vouchers/validate", map[string]any{"code": code, "total_amount": total}).AssertJSON(&out)
		return out
	}
	if v := val("HEMAT10", 21140); v["valid"] != true || v["code"].(float64) != 200 || v["data"].(map[string]any)["discount"].(float64) != 2114 {
		t.Fatalf("HEMAT10 = %+v", v)
	}
	if v := val("POTONG", 20000); v["data"].(map[string]any)["discount"].(float64) != 20000 {
		t.Fatalf("potongan flat harus dibatasi total: %+v", v)
	}
	for code, msg := range map[string]string{"MATI": "Voucher sudah tidak aktif", "LAMA": "Voucher sudah kedaluwarsa", "NANTI": "Voucher belum berlaku"} {
		if v := val(code, 50000); v["valid"] != false || v["message"] != msg || v["code"].(float64) != 400 {
			t.Fatalf("%s = %+v", code, v)
		}
	}
	if v := val("HEMAT10", 5000); v["message"] != "Minimal belanja Rp10.000 untuk menggunakan voucher ini" {
		t.Fatalf("min purchase = %+v", v)
	}
	c.JSON("POST", "/api/vouchers/validate", map[string]any{"code": "TIDAK"}).AssertStatus(404).AssertSee(`"valid":false`, "Kode voucher tidak ditemukan")
	c.JSON("POST", "/api/vouchers/validate", map[string]any{}).AssertStatus(400)

	// Voucher dipakai saat checkout; kuota 1 habis setelah dipakai sekali.
	var out map[string]any
	c.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86", "customer_no": "1",
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID, "voucher_code": "HEMAT10", "voucher_discount": 1}).AssertOK().AssertJSON(&out)
	tr := e.tx(t, out["order_id"].(string))
	if tr.VoucherDiscount != 2114 || math.Abs(tr.GrossAmount-19026) > 0.001 || deref(tr.VoucherCode) != "HEMAT10" {
		t.Fatalf("voucher di transaksi: %+v", tr)
	}
	c.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86", "customer_no": "1",
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID, "voucher_code": "HEMAT10", "voucher_discount": 1}).AssertStatus(400).AssertSee("Kuota voucher sudah habis")
	// Gagal membuat pembayaran: kuota voucher dikembalikan.
	e.ip.mu.Lock()
	e.ip.fail = true
	e.ip.mu.Unlock()
	c.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86", "customer_no": "1",
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID, "voucher_code": "POTONG", "voucher_discount": 1}).AssertStatus(500)
	v, _ := toko.FindVoucher(ctx, e.app.DB, "POTONG")
	if v.UsedCount != 0 {
		t.Fatalf("kuota tidak dikembalikan: %d", v.UsedCount)
	}
}

func TestMarginRulesAndRecalc(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	flat := models.ProductMargin{MarginType: "flat", NominalMargin: 500}
	pct := models.ProductMargin{MarginType: "percentage", PercentageMargin: 2.5}
	mixed := models.ProductMargin{MarginType: "mixed", NominalMargin: 100, PercentageMargin: 10}
	if toko.SellingPrice(10000, &flat) != 10500 || toko.SellingPrice(10000, &pct) != 10250 || toko.SellingPrice(1001, &mixed) != 1201 ||
		toko.SellingPrice(10000, nil) != 10000 || toko.SellingPrice(0, &flat) != 0 || toko.SellingPrice(999.5, nil) != 1000 {
		t.Fatal("SellingPrice salah")
	}
	if _, err := toko.RecalcPrices(ctx, e.app.DB, "vipreseller", ""); err != toko.ErrNoMarginRules {
		t.Fatalf("tanpa aturan = %v", err)
	}
	for _, m := range []models.ProductMargin{
		{Provider: "vipreseller", Category: "diamond", MarginType: "flat", NominalMargin: 1000, IsActive: true},
		{Provider: "vipreseller", Category: "*", MarginType: "percentage", PercentageMargin: 10, IsActive: true},
		{Provider: "vipreseller", Category: "Instagram", MarginType: "flat", NominalMargin: 99, IsActive: false},
	} {
		if err := database.For[models.ProductMargin](e.app.DB).Create(ctx, &m); err != nil {
			t.Fatal(err)
		}
	}
	rules, err := toko.LoadMarginRules(ctx, e.app.DB, "VIPRESELLER")
	if err != nil || rules.Rule("Diamond", "").NominalMargin != 1000 || rules.Rule("Instagram", "").Category != "*" || rules.Price(10, "Instagram", "") != 11 {
		t.Fatalf("rules = %+v %v", rules, err)
	}
	res, err := toko.RecalcPrices(ctx, e.app.DB, "vipreseller", "")
	if err != nil || res.Total != 5 || !res.UsesDefaultMargin {
		t.Fatalf("recalc = %+v %v", res, err)
	}
	p, _ := database.For[models.Product](e.app.DB).Find(ctx, s.diamond.ID)
	f, _ := database.For[models.Product](e.app.DB).Find(ctx, s.follower.ID)
	if p.SellingPrice != 20000 || f.SellingPrice != 11 {
		t.Fatalf("harga baru: diamond %d follower %d", p.SellingPrice, f.SellingPrice)
	}
	if strings.Join(res.CategoriesWithoutMargin, ",") != "Instagram,PLN" {
		t.Fatalf("tanpa margin = %v", res.CategoriesWithoutMargin)
	}
}

func TestHistoryOnlyOwnAndPublicCheckHidesPrivateData(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	a := makeUser(t, e.app, "a@b.com", "rahasia1", true, true)
	makeUser(t, e.app, "b@b.com", "rahasia1", true, true)

	ca := arvestest.New(t, routesHandler(e.app))
	ca.Post("/login", arvestest.Form{"email": "a@b.com", "password": "rahasia1"}).AssertRedirect("/")
	ca.Get("/")
	var out map[string]any
	ca.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86", "customer_no": "08123456789",
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID, "wa_pembeli": "081299990000", "email": "rahasia@a.com", "customer_name": "Pemilik A"}).
		AssertOK().AssertJSON(&out)
	orderA := out["order_id"].(string)
	if tr := e.tx(t, orderA); tr.UserID == nil || *tr.UserID != a.ID {
		t.Fatalf("user_id tidak dari sesi: %+v", tr.UserID)
	}
	// SN dan status sukses supaya terlihat bedanya.
	if _, err := e.svc.Transactions().Where("order_id", orderA).Update(context.Background(), map[string]any{
		"payment_status": "settlement", "digiflazz_status": "success", "serial_number": "SN-RAHASIA-1"}); err != nil {
		t.Fatal(err)
	}
	var hist struct {
		Data       []map[string]any
		Total      int
		TotalPages int `json:"total_pages"`
	}
	ca.Get("/api/history?limit=5").AssertOK().AssertJSON(&hist)
	if hist.Total != 1 || hist.Data[0]["order_id"] != orderA || hist.Data[0]["wa_pembeli"] != nil || hist.TotalPages != 1 {
		t.Fatalf("riwayat A = %+v", hist)
	}
	ca.Get("/history").AssertOK().AssertSee(orderA, "Riwayat Transaksi", "Sukses")
	ca.Get("/history/"+orderA).AssertOK().AssertSee("SN-RAHASIA-1", "08123456789", "Salin Token")
	ca.Get("/api/history/"+orderA).AssertOK().AssertSee("SN-RAHASIA-1", "6281299990000", "rahasia@a.com")

	cb := arvestest.New(t, routesHandler(e.app))
	cb.Post("/login", arvestest.Form{"email": "b@b.com", "password": "rahasia1"}).AssertRedirect("/")
	cb.Get("/api/history").AssertOK().AssertSee(`"total":0`).AssertDontSee(orderA)
	cb.Get("/history").AssertOK().AssertSee("Belum ada transaksi").AssertDontSee(orderA)
	// Orang lain yang tahu order id hanya melihat status tanpa data pribadi.
	for _, client := range []*arvestest.Client{cb, arvestest.New(t, routesHandler(e.app))} {
		client.Get("/api/history/"+orderA).AssertOK().AssertSee(`"customer_no":"********789"`, `"payment_status":"settlement"`).
			AssertDontSee("SN-RAHASIA-1", "081299990000", "rahasia@a.com", "Pemilik A", "purchase_price", "08123456789")
		client.Get("/history/"+orderA).AssertOK().AssertSee("Pembayaran Berhasil", "********789").
			AssertDontSee("SN-RAHASIA-1", "081299990000", "08123456789", "Pemilik A")
		client.Get("/history/"+orderA+"/invoice").AssertOK().AssertDontSee("SN-RAHASIA-1", "08123456789")
	}
	guest := arvestest.New(t, routesHandler(e.app))
	guest.Get("/api/history").AssertStatus(401).AssertSee(`"success":false`, "Unauthorized")
	guest.Get("/history").AssertRedirect("/login")
	guest.Get("/api/history/ORD-TIDAK").AssertStatus(404)
	guest.Get("/history/ORD-TIDAK").AssertStatus(404).AssertSee("Transaksi tidak ditemukan")

	// Cek transaksi publik: hanya data yang disamarkan.
	var recent struct {
		Code int
		Data []toko.PublicRow
	}
	guest.Get("/api/transactions/recent").AssertOK().AssertJSON(&recent)
	if recent.Code != 200 || len(recent.Data) != 1 || recent.Data[0].CustomerNo != "********789" || strings.Contains(recent.Data[0].OrderID, orderA[6:]) ||
		!strings.HasPrefix(recent.Data[0].GrossAmount, "IDR 21") {
		t.Fatalf("recent = %+v", recent)
	}
	guest.Get("/cek-transaksi").AssertOK().AssertSee("Cek Status Transaksi", "Transaksi Terbaru", "********789").
		AssertDontSee("08123456789", "081299990000", orderA)
	guest.Get("/cek-transaksi?order_id=" + orderA).AssertRedirect("/history/" + orderA)
	b, _ := json.Marshal(recent)
	if strings.Contains(string(b), "wa_pembeli") || strings.Contains(string(b), "email") {
		t.Fatal("recent membocorkan data")
	}
}

func TestRetryWithNumberAndExpire(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	tr := e.paidTx(t, s, "salah")
	other := arvestest.New(t, routesHandler(e.app))
	// Transaksi tamu dibuat klien lain: orang lain tidak boleh mengubah nomornya.
	other.Get("/")
	other.JSON("POST", "/api/transaction/"+tr.OrderID+"/retry-with-number", map[string]any{"customer_no": "1"}).AssertStatus(403)

	// Pemilik (login, transaksi miliknya) boleh memperbaiki nomor untuk RC 54.
	u := makeUser(t, e.app, "o@b.com", "rahasia1", true, true)
	if _, err := e.svc.Transactions().Where("id", tr.ID).Update(ctx, map[string]any{"user_id": u.ID, "last_error_code": "40"}); err != nil {
		t.Fatal(err)
	}
	c := arvestest.New(t, routesHandler(e.app))
	c.Post("/login", arvestest.Form{"email": "o@b.com", "password": "rahasia1"})
	c.Get("/")
	c.JSON("POST", "/api/transaction/"+tr.OrderID+"/retry-with-number", map[string]any{"customer_no": "1"}).AssertStatus(400).
		AssertSee(`"error":"RC tidak bisa di-retry"`, `"last_rc":"40"`, `"allowed":["54","02"]`)
	if _, err := e.svc.Transactions().Where("id", tr.ID).Update(ctx, map[string]any{"last_error_code": "54", "digiflazz_status": "pending"}); err != nil {
		t.Fatal(err)
	}
	c.Get("/history/"+tr.OrderID).AssertSee("Nomor Tujuan Salah", "Perbaiki Nomor Tujuan")
	before := e.vip.orderCount()
	c.JSON("POST", "/api/transaction/"+tr.OrderID+"/retry-with-number", map[string]any{"customer_no": "08999"}).AssertOK().
		AssertSee("Nomor tujuan diperbarui, transaksi akan diproses ulang")
	got := e.tx(t, tr.OrderID)
	if got.CustomerNo != "08999" || e.vip.orderCount() != before+1 || e.vip.orders[before].Get("data_no") != "08999" {
		t.Fatalf("retry = %+v", got)
	}
	// Lewat form halaman detail.
	if _, err := e.svc.Transactions().Where("id", tr.ID).Update(ctx, map[string]any{"last_error_code": "54", "digiflazz_status": "pending", "provider_trx_id": nil}); err != nil {
		t.Fatal(err)
	}
	c.Get("/history/" + tr.OrderID)
	c.Post("/history/"+tr.OrderID+"/retry", arvestest.Form{"field1": "0877"}).AssertRedirect("/history/" + tr.OrderID)
	if e.tx(t, tr.OrderID).CustomerNo != "0877" {
		t.Fatal("form retry tidak menyimpan nomor")
	}

	// Kedaluwarsa: hanya pemilik, hanya yang pending.
	var out map[string]any
	c.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86", "customer_no": "1",
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID}).AssertOK().AssertJSON(&out)
	id := out["order_id"].(string)
	other.JSON("POST", "/transaction/"+id+"/expire", nil).AssertStatus(401)
	c.JSON("POST", "/transaction/"+id+"/expire", nil).AssertOK().AssertSee(`"payment_status":"expired"`, `"digiflazz_status":"Gagal"`)
	c.JSON("POST", "/transaction/"+id+"/expire", nil).AssertStatus(400).AssertSee("Transaksi sudah tidak pending")
	if got := e.tx(t, id); got.PaymentStatus != "expired" || deref(got.StatusMessage) != "Pembayaran kadaluarsa" {
		t.Fatalf("expire = %+v", got)
	}

	// Job kedaluwarsa otomatis.
	c.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86", "customer_no": "1",
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID}).AssertOK().AssertJSON(&out)
	id2 := out["order_id"].(string)
	if _, err := e.svc.Transactions().Where("order_id", id2).Update(ctx, map[string]any{"ipaymu_expiry": time.Now().UTC().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ExpireOverdue(ctx); err != nil || e.tx(t, id2).PaymentStatus != "expired" {
		t.Fatalf("ExpireOverdue: %v %s", err, e.tx(t, id2).PaymentStatus)
	}
}

func TestPaymentStatusUpdateAdminOnlyAndMe(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	tr := e.paidTx(t, s, "1")
	u := makeUser(t, e.app, "u@b.com", "rahasia1", true, true)
	c := arvestest.New(t, routesHandler(e.app))
	c.Get("/api/me").AssertStatus(401)
	c.Post("/login", arvestest.Form{"email": "u@b.com", "password": "rahasia1"})
	c.Get("/api/me").AssertOK().AssertSee(`"success":true`, `"email":"u@b.com"`).AssertDontSee("password")
	c.Get("/")
	c.JSON("PUT", "/api/me", map[string]any{"name": "Baru", "new_password": "x"}).AssertStatus(400).AssertSee("Password saat ini wajib diisi")
	c.JSON("PUT", "/api/me", map[string]any{"name": "Baru", "no_hp": "0899"}).AssertOK().AssertSee(`"name":"Baru"`, "Profil berhasil diperbarui")
	// Endpoint lama yang bisa mengetik status sesukanya sudah ditutup.
	c.JSON("POST", "/api/payment-status/update", map[string]any{"order_id": tr.OrderID, "payment_status": "settlement", "digiflazz_status": "success"}).AssertStatus(405)
	if _, err := models.Users().Where("id", u.ID).Update(context.Background(), map[string]any{"role": "superadmin"}); err != nil {
		t.Fatal(err)
	}
	// Admin boleh transaksi cash: langsung lunas dan diproses.
	var out map[string]any
	c.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond2.ID, "product_name": "5", "customer_no": "321",
		"payment_method_name": "CASH", "payment_type": "cash"}).AssertOK().AssertJSON(&out)
	id := out["data"].(map[string]any)["transaction"].(map[string]any)["order_id"].(string)
	if got := e.tx(t, id); got.PaymentStatus != "settlement" || !got.IsAdmin || got.SellingPrice != 1500 || deref(got.ProviderTrxID) != "VIP-1" {
		t.Fatalf("cash = %+v", got)
	}
}

func TestInquiryAPIs(t *testing.T) {
	e := setupToko(t)
	e.seed(t)
	c := pembeli(t, e)
	c.JSON("POST", "/api/inquiry-pln", map[string]any{}).AssertStatus(400)
	var pln map[string]any
	c.JSON("POST", "/api/inquiry-pln", map[string]any{"customer_no": "5512"}).AssertOK().AssertJSON(&pln)
	if pln["success"] != true || pln["name"] != "BUDI PLN" || pln["customer_no"] != "5512" || pln["meter_no"] != "5512" || pln["total"].(float64) != 52500 || pln["raw"] != nil {
		t.Fatalf("inquiry-pln = %+v", pln)
	}
	c.JSON("POST", "/api/inquiry-pln", map[string]any{"customer_no": "999"}).AssertOK().AssertSee(`"success":false`, "Nomor PLN tidak ditemukan")
	c.JSON("POST", "/api/inquiry", map[string]any{"customer_no": "5512", "buyer_sku_code": "PLNPASCA"}).AssertOK().AssertSee(`"success":true`, `"BUDI PLN"`)
	c.JSON("POST", "/api/inquiry", map[string]any{"customer_no": "999", "buyer_sku_code": "PLNPASCA"}).AssertOK().AssertSee(`"success":false`, `"rc":"14"`)
	c.JSON("POST", "/api/inquiry", map[string]any{}).AssertStatus(400)
}

func TestCekNama(t *testing.T) {
	dg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]string
		_ = json.NewDecoder(r.Body).Decode(&in)
		if r.URL.Path != "/inquiry-pln" || in["sign"] != md5hex("usrdg"+"keydg"+in["customer_no"]) {
			_, _ = w.Write([]byte(`{"data":{"status":"Gagal","rc":"41","message":"Signature salah"}}`))
			return
		}
		if in["customer_no"] == "999" {
			_, _ = w.Write([]byte(`{"data":{"status":"Gagal","rc":"14","message":"IP 10.1.2.3 belum terdaftar"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"status":"Sukses","rc":"00","name":"SITI TOKEN","customer_no":"` + in["customer_no"] + `","meter_no":"140001","segment_power":"R1/900"}}`))
	}))
	t.Cleanup(dg.Close)
	e := setupToko(t, "DIGIFLAZZ_BASE_URL", dg.URL, "DIGIFLAZZ_USERNAME", "usrdg", "DIGIFLAZZ_API_KEY", "keydg")
	e.seed(t)
	c := pembeli(t, e)
	// Token: nama dari Digiflazz. Tagihan pascabayar: tetap dari VIP.
	c.JSON("POST", "/api/inquiry-pln", map[string]any{"customer_no": "5512"}).AssertOK().AssertSee(`"SITI TOKEN"`, `"140001"`)
	c.JSON("POST", "/api/inquiry-pln", map[string]any{"customer_no": "5512", "pasca": "1"}).AssertOK().AssertSee(`"BUDI PLN"`)
	c.JSON("POST", "/api/inquiry-pln", map[string]any{"customer_no": "999"}).AssertOK().
		AssertSee("Nomor PLN tidak ditemukan", "belum terdaftar", "(alamat server)").AssertDontSee("10.1.2.3")
	c.Get("/mobile-legends").AssertOK().AssertSee(`data-nick="mobile-legends"`, `data-nick-zone="1"`, "data-nick-result")
	c.Get("/token-pln").AssertOK().AssertDontSee("data-nick-result")
	// Aplikasi admin: cek nama PLN lewat token.
	makeAdmin(t, e, "admin@toko.id")
	app := appClient(t, e, appToken(t, e, "admin@toko.id"))
	app.Get("/api/app/topup/token-pln").AssertOK().AssertSee(`"check":"pln"`)
	app.JSON("POST", "/api/app/topup/token-pln/cek", map[string]any{"field1": "5512"}).AssertOK().AssertSee("SITI TOKEN", "R1/900")
	c.JSON("POST", "/api/cek-nickname", map[string]any{"service": "tidak-ada", "target": "1"}).AssertStatus(404)
	// Cek region gagal (saldo kurang) lalu jatuh ke cek nickname biasa.
	c.JSON("POST", "/api/cek-nickname", map[string]any{"service": "mobile-legends", "target": "12345", "zone": "2000"}).
		AssertOK().AssertSee(`"success":true`, "Itacimo mobile-legends 2000")
	// Zone yang ditulis "(2000)" dikirim ke VIP tanpa kurung.
	c.JSON("POST", "/api/cek-nickname", map[string]any{"service": "mobile-legends", "target": "12345", "zone": "(2000)"}).
		AssertOK().AssertSee("2000").AssertDontSee("(2000)")
	c.JSON("POST", "/api/cek-nickname", map[string]any{"service": "mobile-legends", "target": "000", "zone": "2000"}).
		AssertOK().AssertSee(`"success":false`, "Nama akun belum bisa dicek, pastikan ID benar").AssertDontSee("Data tidak ditemukan")
	c.JSON("POST", "/api/cek-nickname", map[string]any{"service": "mobile-legends", "target": "12345"}).AssertStatus(400)

	for name, want := range map[string]string{"Mobile Legends": "mobile-legends", "Free Fire MAX": "free-fire", "PUBG Mobile (Global)": "pubgm",
		"Mobile Legends Adventure": "", "Higgs Domino": "", "Telkomsel": ""} {
		if code, _, _ := toko.NicknameGame(name); code != want {
			t.Errorf("NicknameGame(%q) = %q, mau %q", name, code, want)
		}
	}
}

func TestProductSyncAndSaldo(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	m := models.ProductMargin{Provider: "vipreseller", Category: "*", MarginType: "flat", NominalMargin: 100, IsActive: true}
	if err := database.For[models.ProductMargin](e.app.DB).Create(ctx, &m); err != nil {
		t.Fatal(err)
	}
	// Admin menonaktifkan produk yang sudah ada; sync tidak boleh menimpanya.
	if _, err := database.For[models.Product](e.app.DB).Where("id", s.diamond.ID).Update(ctx, map[string]any{"is_active": false, "description": "catatan admin"}); err != nil {
		t.Fatal(err)
	}
	e.vip.catalog["/prepaid"] = `{"result":true,"data":[
	 {"code":"ML86","name":"MOBILE LEGENDS 86 Diamonds","brand":"MOBILE LEGENDS","category":"Games","price":{"basic":19500},"status":"available","maintenace":"23:00 - 00:30","prepost":"prepaid","type":"Umum"},
	 {"code":"TSEL5","name":"Telkomsel 5.000","brand":"TELKOMSEL","category":"Pulsa","price":{"basic":5100},"status":"empty","prepost":"prepaid"},
	 {"code":"TSEL5","name":"Telkomsel 5rb","brand":"TELKOMSEL","category":"Pulsa","price":{"basic":5200},"status":"empty","prepost":"prepaid"},
	 {"code":"PLNPASCA","name":"PLN Pasca","category":"PLN","price":{"basic":0},"prepost":"postpaid"},
	 {"code":"","name":"tanpa kode"}]}`
	e.vip.catalog["/game-feature"] = `{"result":true,"data":[
	 {"code":"FF100","name":"Free Fire 100","game":"Free Fire","price":{"basic":"14000"},"status":"available"},
	 {"code":"JK1","name":"Joki Rank Epic","game":"Mobile Legends","price":{"basic":50000},"status":"available"}]}`
	e.vip.catalog["/social-media"] = `{"result":true,"data":[{"id":"9","name":"IG Likes","category":"Instagram","price":{"basic":5},"status":"available","min":50,"max":5000}]}`

	r := e.svc.SyncProducts(ctx, toko.SyncPrepaid, "")
	if !r.OK || r.Data.Inserted != 1 || r.Data.Updated != 1 || r.Data.Skipped != 3 || r.Data.Total != 5 {
		t.Fatalf("sync prepaid = %+v", r)
	}
	p, _ := database.For[models.Product](e.app.DB).Find(ctx, s.diamond.ID)
	if p.Price != 19500 || p.SellingPrice != 19600 || p.IsActive || deref(p.Description) != "catatan admin" || p.Slug != "mobile-legends" ||
		p.StartCutOff != "23:00" || p.EndCutOff != "00:30" || p.Category != "Games" {
		t.Fatalf("produk lama setelah sync = %+v", p)
	}
	ts, err := database.For[models.Product](e.app.DB).Where("buyer_sku_code", "TSEL5").First(ctx)
	if ts.StartCutOff != "00:00" || ts.EndCutOff != "00:00" {
		t.Fatalf("tanpa jadwal maintenance harus tanpa cut off: %s-%s", ts.StartCutOff, ts.EndCutOff)
	}
	if err != nil || ts.Price != 5200 || ts.BuyerProductStatus || !ts.IsActive || ts.Slug != "telkomsel-5rb" || ts.LastSyncAt == nil || ts.SellingPrice != 5300 {
		t.Fatalf("produk baru = %+v %v", ts, err)
	}
	r = e.svc.SyncProducts(ctx, toko.SyncGameFeature, "vipreseller")
	ff, err := database.For[models.Product](e.app.DB).Where("buyer_sku_code", "FF100").First(ctx)
	if !r.OK || r.Data.Inserted != 1 || err != nil || ff.Category != "Free Fire" || ff.UnlimitedStock || ff.Price != 14000 {
		t.Fatalf("gamefeature = %+v %+v", r, ff)
	}
	if n, _ := database.For[models.Product](e.app.DB).Where("buyer_sku_code", "JK1").Count(ctx); n != 0 {
		t.Fatal("joki ikut di-import")
	}
	r = e.svc.SyncProducts(ctx, toko.SyncSocialMedia, "")
	ig, err := database.For[models.Product](e.app.DB).Where("buyer_sku_code", "9").First(ctx)
	if !r.OK || err != nil || ig.MinQuantity != 50 || ig.MaxQuantity != 5000 || ig.ProductType != "socialmedia" {
		t.Fatalf("socialmedia = %+v %+v", r, ig)
	}
	// Sync kedua tanpa perubahan tidak menulis ulang.
	if r = e.svc.SyncProducts(ctx, toko.SyncPrepaid, ""); r.Data.Updated != 0 || r.Data.Inserted != 0 {
		t.Fatalf("sync ulang = %+v", r)
	}
	if r = e.svc.SyncProducts(ctx, toko.SyncPrepaid, "digiflazz"); r.OK {
		t.Fatal("provider lain harus ditolak")
	}
	pc, _ := database.For[models.ProviderCategory](e.app.DB).Where("category", "Pulsa").First(ctx)
	if pc.ProductCount != 1 || !pc.IsActive {
		t.Fatalf("provider_categories = %+v", pc)
	}
	if !toko.SyncTypeEnabled(toko.SyncPrepaid) || toko.SyncTypeEnabled(toko.SyncPostpaid) {
		t.Fatal("postpaid harus mati tanpa VIP_RESELLER_POSTPAID_ENABLED")
	}

	sal, err := e.svc.SyncSaldo(ctx, true)
	if err != nil || sal.Balance != 250000 || sal.FullName != "Toko" || e.saldo(t) != 250000 {
		t.Fatalf("saldo = %+v %v", sal, err)
	}
}

func TestRealtimeEventsCarryNoPrivateData(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ev, stop := e.app.Hub.Subscribe("transactions")
	defer stop()
	var out map[string]any
	pembeli(t, e).JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86",
		"customer_no": "08123456789", "payment_method_name": "QRIS", "payment_method_id": s.qris.ID, "wa_pembeli": "0812777"}).AssertOK().AssertJSON(&out)
	select {
	case m := <-ev:
		b, _ := json.Marshal(m)
		if strings.Contains(string(b), "08123456789") || strings.Contains(string(b), "0812777") || !strings.Contains(string(b), "********789") {
			t.Fatalf("event publik = %s", b)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("tidak ada event realtime")
	}
	// Channel tak dikenal ditolak.
	arvestest.New(t, routesHandler(e.app)).Get("/realtime?channel=private-x").AssertStatus(403)
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func TestPostpaidSyncKeepsSlug(t *testing.T) {
	e := setupToko(t, "VIP_RESELLER_POSTPAID_ENABLED", "true")
	e.seed(t)
	ctx := context.Background()
	e.vip.catalog["/postpaid"] = `{"result":true,"data":[
	 {"code":"PLNPASCA","name":"PLN Pascabayar Baru","brand":"PLN","category":"PLN","price":{"basic":0},"status":"available","prepost":"postpaid"},
	 {"code":"BPJS","name":"BPJS Kesehatan","brand":"BPJS","category":"BPJS","price":{"basic":0},"status":"available","prepost":"postpaid"}]}`
	r := e.svc.SyncProducts(ctx, toko.SyncPostpaid, "")
	if !r.OK || r.Data.Inserted != 1 || r.Data.Updated != 1 {
		t.Fatalf("sync postpaid = %+v", r)
	}
	pl, _ := database.For[models.ProductPasca](e.app.DB).Where("buyer_sku_code", "PLNPASCA").First(ctx)
	if pl.Slug != "pln-pasca" || pl.ProductName != "PLN Pascabayar Baru" {
		t.Fatalf("pasca = %+v", pl)
	}
	if r = e.svc.SyncProducts(ctx, toko.SyncPostpaid, ""); r.Data.Updated != 0 {
		t.Fatalf("sync ulang pasca = %+v", r)
	}
}

func TestLostQueueJobIsPickedUpBySchedule(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	process := e.svc.Dispatch
	e.svc.Dispatch = func(context.Context, int64, time.Duration) {} // job hilang (server restart)
	tr := e.paidTx(t, s, "123")
	if tr.PaymentStatus != "settlement" || tr.NextRetryAt == nil || e.vip.orderCount() != 0 {
		t.Fatalf("setelah lunas = %+v", tr)
	}
	e.svc.Dispatch = process
	_ = e.svc.RunDueRetries(context.Background())
	if e.vip.orderCount() != 0 {
		t.Fatal("jadwal cadangan berjalan terlalu cepat")
	}
	e.svc.Now = func() time.Time { return time.Now().Add(toko.SafetyRetry + time.Minute) }
	_ = e.svc.RunDueRetries(context.Background())
	got := e.tx(t, tr.OrderID)
	if e.vip.orderCount() != 1 || deref(got.LastErrorCode) != toko.CodeVIPPending || got.NextRetryAt != nil {
		t.Fatalf("jadwal cadangan tidak memproses: %+v", got)
	}
}

func TestLongQRStringKeptOutOfColumn(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	long := "000201" + strings.Repeat("9", 300)
	e.ip.mu.Lock()
	e.ip.qr = long
	e.ip.mu.Unlock()
	c := e.c
	c.Get("/mobile-legends")
	res := c.Post("/mobile-legends", arvestest.Form{"field1": "1", "field2": "2", "product_id": fmt.Sprint(s.diamond.ID),
		"payment_method_id": fmt.Sprint(s.qris.ID), "customer_name": "B", "wa_pembeli": "081234567890", "agreed": "1"})
	loc := res.Header.Get("Location")
	tr := e.tx(t, strings.TrimPrefix(loc, "/history/"))
	if tr.IpaymuQRString != nil || toko.QRString(tr) != long {
		t.Fatalf("QR panjang: kolom %v", tr.IpaymuQRString)
	}
	c.Get(loc).AssertOK().AssertSee(loc + "/qr.png")
	c.Get(loc + "/qr.png").AssertOK()
	c.Get("/api/history/" + strings.TrimPrefix(loc, "/history/")).AssertOK().AssertSee(long)
}

// Semua kelompok metode bayar memakai name yang sama, jadi browser hanya
// membuka satu kelompok sekaligus.
func TestPaymentGroupsOpenOneAtATime(t *testing.T) {
	e := setupToko(t)
	e.seed(t)
	body := e.c.Get("/mobile-legends").AssertOK().Body
	all := strings.Count(body, `<details class="acc"`)
	if all < 2 {
		t.Fatalf("kelompok metode bayar = %d, butuh minimal 2", all)
	}
	if named := strings.Count(body, `<details class="acc" name="metode-bayar"`); named != all {
		t.Errorf("kelompok bernama metode-bayar = %d dari %d", named, all)
	}
}

// kodeSKU mencari kode SKU produk yang dikirim API publik (hanya id-nya yang
// ikut dikirim).
func kodeSKU(t *testing.T, e *tokoEnv, data []models.Product) []string {
	t.Helper()
	var out []string
	for _, p := range data {
		row, err := database.For[models.Product](e.app.DB).Find(context.Background(), p.ID)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, row.BuyerSKUCode)
	}
	return out
}
