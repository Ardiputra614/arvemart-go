package main

import (
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"

	"arvemart-go/app/models"
)

// seedRealistic mengisi data seukuran toko sungguhan: 6 kategori,
// 50 layanan, 2000 produk (40 per layanan), 10 metode bayar, 3 banner.
func seedRealistic(tb testing.TB, app *foundation.App) {
	tb.Helper()
	ctx := context.Background()
	db := app.DB
	must := func(err error) {
		tb.Helper()
		if err != nil {
			tb.Fatal(err)
		}
	}
	var cats []models.Category
	for i := range 6 {
		c := models.Category{Name: fmt.Sprintf("Kategori %d", i+1), IsActive: true}
		must(database.For[models.Category](db).Create(ctx, &c))
		cats = append(cats, c)
	}
	for i := range 50 {
		slug := fmt.Sprintf("layanan-%02d", i+1)
		s := models.Service{Name: fmt.Sprintf("Layanan %02d", i+1), Slug: slug, CategoryID: cats[i%len(cats)].ID, CustomerNoFormat: "satu_input",
			Field1Label: "User ID", Field1Placeholder: "Masukkan User ID", Logo: ptr("https://res.cloudinary.com/demo/" + slug + ".png"),
			Description: ptr("Top up " + slug + " murah dan cepat"), IsActive: true, IsPopular: i < 8}
		must(database.For[models.Service](db).Create(ctx, &s))
		for j := range 40 {
			p := models.Product{Category: "Game", Brand: strings.ToUpper(slug), Type: "Umum", ProductType: "prepaid", SellerName: "VIPayment",
				BuyerProductStatus: true, SellerProductStatus: true, IsActive: true, Stock: "0", MinQuantity: 1, MaxQuantity: 1,
				StartCutOff: "00:00", EndCutOff: "00:00", Provider: "vipreseller", UnlimitedStock: true, MaxRetry: 3, RetryInterval: 5,
				ProductName: fmt.Sprintf("%d Diamonds", (j+1)*10), Slug: slug, Price: int64(1000 * (j + 1)), SellingPrice: int64(1100 * (j + 1)),
				BuyerSKUCode: fmt.Sprintf("SKU-%02d-%02d", i, j)}
			must(database.For[models.Product](db).Create(ctx, &p))
		}
	}
	for i := range 10 {
		m := models.PaymentMethod{Name: fmt.Sprintf("Metode %d", i), Code: fmt.Sprintf("m%d", i), Type: "qris", FeeType: "percentage", PercentageFee: 0.7,
			IsActive: true, SortOrder: i, Logo: ptr("https://res.cloudinary.com/demo/m.png")}
		must(database.For[models.PaymentMethod](db).Create(ctx, &m))
	}
	for i := range 3 {
		b := models.Banner{Title: fmt.Sprintf("Promo %d", i), Image: ptr("https://res.cloudinary.com/demo/b.png"), IsActive: true}
		must(database.For[models.Banner](db).Create(ctx, &b))
	}
}

// queriesFor menjalankan GET path dan mengembalikan jumlah query per SQL.
func queriesFor(tb testing.TB, h http.Handler, path string) (int, map[string]int) {
	tb.Helper()
	ctx := database.TrackQueries(context.Background())
	req := httptest.NewRequest("GET", path, nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		tb.Fatalf("GET %s = %d", path, rec.Code)
	}
	return rec.Body.Len(), database.QueryCounts(ctx)
}

// Tidak ada query yang berulang di satu halaman (N+1), dan halaman yang
// sering dibuka cukup memakai sedikit query.
func TestNoNPlusOneOnMainPages(t *testing.T) {
	// APP_DEBUG=false: detektor N+1 bawaan ARVES memasang penghitung
	// sendiri yang menutupi penghitung tes.
	app, _ := setup(t, "APP_DEBUG", "false")
	seedRealistic(t, app)
	h := routesHandler(app)
	for path, maxTotal := range map[string]int{"/": 8, "/layanan-01": 8, "/api/services": 4, "/api/categories": 3, "/api/products/layanan-01": 2,
		"/api/payment-method": 2, "/blog": 10, "/cek-transaksi": 6, "/sitemap.xml": 8} {
		queriesFor(t, h, path) // isi cache
		_, counts := queriesFor(t, h, path)
		total := 0
		for q, n := range counts {
			total += n
			if n > 2 {
				t.Errorf("%s: query berulang %d kali: %s", path, n, q)
			}
		}
		if total > maxTotal {
			t.Errorf("%s: %d query, batas %d: %v", path, total, maxTotal, counts)
		}
	}
}

// Index untuk kueri utama ada setelah migrasi (juga di database lama).
func TestMainQueryIndexes(t *testing.T) {
	app, _ := setup(t)
	want := map[string]string{"idx_products_slug": "products", "idx_transactions_provider_trx_id": "transactions",
		"idx_transactions_next_retry_at": "transactions", "idx_transactions_created_at": "transactions"}
	for name, table := range want {
		var q string
		switch app.DB.Dialect.Name() {
		case "mysql", "mariadb":
			q = "SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = '" + table + "' AND index_name = '" + name + "'"
		case "postgres":
			q = "SELECT COUNT(*) FROM pg_indexes WHERE tablename = '" + table + "' AND indexname = '" + name + "'"
		default:
			q = "SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = '" + name + "'"
		}
		rows, err := app.DB.Query(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		var n int
		if rows.Next() {
			_ = rows.Scan(&n)
		}
		rows.Close()
		if n == 0 {
			t.Errorf("index %s tidak ada", name)
		}
	}
}

func benchPage(b *testing.B, path string) {
	app, _ := setup(b, "LOG_LEVEL", "error", "APP_DEBUG", "false", "APP_ENV", "production")
	seedRealistic(b, app)
	h := routesHandler(app)
	size, _ := queriesFor(b, h, path)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 200 {
			b.Fatalf("GET %s = %d", path, rec.Code)
		}
	}
	b.ReportMetric(float64(size), "bytes/page")
}

// go test -run XXX -bench . -benchmem .
func BenchmarkHomePage(b *testing.B)    { benchPage(b, "/") }
func BenchmarkServicePage(b *testing.B) { benchPage(b, "/layanan-01") }

// Cache tampilan dibuang saat admin mengubah data: perubahan langsung
// terlihat di halaman publik.
func TestAdminChangeBustsPageCache(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	pub := arvestest.New(t, routesHandler(e.app))
	pub.Get("/mobile-legends").AssertOK().AssertSee("86 Diamonds", "BCA VA")
	pub.Get("/").AssertOK().AssertSee("Mobile Legends")
	c, _ := adminClient(t, e)
	c.JSON("PUT", fmt.Sprintf("/api/admin/payment-method/%d", s.va.ID), map[string]any{"is_active": ""}).AssertOK()
	c.JSON("PUT", fmt.Sprintf("/api/admin/products/%d", s.diamond.ID), map[string]any{"product_name": "86 Diamonds Baru"}).AssertOK()
	pub.Get("/mobile-legends").AssertOK().AssertSee("86 Diamonds Baru").AssertDontSee("BCA VA")
}

// Halaman, CSS dan JSON dikompres gzip bila browser memintanya; gambar,
// SSE dan jawaban kecil tidak.
func TestGzipCompression(t *testing.T) {
	app, _ := setup(t, "APP_DEBUG", "false")
	seedRealistic(t, app)
	h := routesHandler(app)
	get := func(path string, gz bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		if gz {
			req.Header.Set("Accept-Encoding", "gzip, br")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	for _, path := range []string{"/", "/layanan-01", "/assets/app.css", "/api/services", "/sitemap.xml"} {
		plain := get(path, false)
		rec := get(path, true)
		if rec.Header().Get("Content-Encoding") != "gzip" || rec.Header().Get("Content-Length") != "" {
			t.Errorf("%s tidak dikompres: %v", path, rec.Header())
			continue
		}
		size := rec.Body.Len()
		zr, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(zr)
		// halaman HTML memuat token CSRF yang berbeda tiap permintaan
		if err != nil || len(body) != plain.Body.Len() {
			t.Errorf("%s: isi gzip berbeda (%v, %d vs %d)", path, err, len(body), plain.Body.Len())
		}
		t.Logf("%s: %d byte -> %d byte gzip", path, plain.Body.Len(), size)
	}
	if rec := get("/assets/placeholder.svg", true); rec.Code != 200 {
		t.Fatalf("svg = %d", rec.Code)
	}
	if rec := get("/healthz", true); rec.Header().Get("Content-Encoding") != "" {
		t.Errorf("jawaban kecil ikut dikompres")
	}
	if rec := get("/api/products/layanan-01", true); rec.Header().Get("Content-Encoding") != "gzip" {
		t.Errorf("JSON produk tidak dikompres")
	}
}

// BenchmarkServicePageGzip mengukur halaman layanan dengan kompresi gzip.
func BenchmarkServicePageGzip(b *testing.B) {
	app, _ := setup(b, "LOG_LEVEL", "error", "APP_DEBUG", "false", "APP_ENV", "production")
	seedRealistic(b, app)
	h := routesHandler(app)
	b.ReportAllocs()
	for b.Loop() {
		req := httptest.NewRequest("GET", "/layanan-01", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			b.Fatalf("status %d", rec.Code)
		}
	}
}
