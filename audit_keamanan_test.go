package main

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/foundation"

	"arvemart-go/app/services/toko"
)

// Serangan CSRF: jalur tanpa CSRF di routes.Handler hanya untuk klien tanpa
// cookie sesi. Browser korban yang membawa cookie sesi (asli, kedaluwarsa
// atau palsu) tetap wajib token, termasuk varian path dengan garis miring.
func TestAttackCSRFBypassWithSessionCookie(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	body := `{"product_id":` + itoa(s.diamond.ID) + `,"product_name":"86","customer_no":"1","payment_method_name":"QRIS","payment_method_id":` + itoa(s.qris.ID) + `,"code":"X","total_amount":1}`
	logged := arvestest.New(t, routesHandler(e.app))
	logged.Get("/")
	for _, path := range []string{"/api/create-transaction", "/api/inquiry", "/api/inquiry-pln", "/api/vouchers/validate", "/api/create-transaction/"} {
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if r := logged.Do(req); r.Code == 200 {
			t.Errorf("%s dengan cookie sesi tanpa token diproses (%d)", path, r.Code)
		}
		forged := httptest.NewRequest("POST", path, strings.NewReader(body))
		forged.Header.Set("Content-Type", "application/json")
		forged.AddCookie(&http.Cookie{Name: "arves_session", Value: "palsu"})
		rec := httptest.NewRecorder()
		routesHandler(e.app).ServeHTTP(rec, forged)
		if rec.Code == 200 {
			t.Errorf("%s dengan cookie palsu diproses tanpa token", path)
		}
	}
	if n := e.ip.last(); n != nil {
		t.Fatalf("pembayaran dibuat lewat permintaan tanpa token CSRF: %v", n)
	}
	// Jalur tanpa cookie tidak membuka aksi admin: transaksi cash ditolak.
	ext := arvestest.New(t, routesHandler(e.app))
	ext.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "x", "customer_no": "1",
		"payment_method_name": "QRIS", "payment_type": "cash", "is_admin": true}).AssertStatus(403)
	// Rute pengubah lain tidak ikut jalur tanpa CSRF.
	for _, path := range []string{"/api/payment-status/update", "/api/admin/users", "/transaction/ORD-1/expire", "/api/transaction/ORD-1/retry-with-number"} {
		req := httptest.NewRequest("POST", path, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		if r := ext.Do(req); r.Code == 200 {
			t.Errorf("%s tanpa sesi diproses", path)
		}
	}
}

// Jawaban jalur cepat (webhook, API tanpa cookie) juga membawa header
// keamanan, sama seperti jawaban router.
func TestFrontPathsHaveSecurityHeaders(t *testing.T) {
	e := setupToko(t)
	e.seed(t)
	ext := arvestest.New(t, routesHandler(e.app))
	for _, r := range []*arvestest.Response{
		ext.JSON("POST", "/api/webhook/ipaymu", map[string]any{"trx_id": 1}),
		ext.JSON("POST", "/api/create-transaction", map[string]any{}),
	} {
		h := r.Header
		if h.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(h.Get("Content-Security-Policy"), "default-src 'none'") || h.Get("X-Frame-Options") == "" {
			t.Fatalf("header keamanan hilang: %v", h)
		}
	}
}

// Mode perawatan (arves down) juga menutup pesanan dari klien luar; webhook
// pembayaran tetap diterima.
func TestMaintenanceClosesExternalOrders(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	if err := os.MkdirAll("storage/framework", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(foundation.MaintenanceFile, []byte("rahasia"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll("storage") })
	ext := arvestest.New(t, routesHandler(e.app))
	ext.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86", "customer_no": "1",
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID}).AssertStatus(503)
	ext.JSON("POST", "/api/webhook/ipaymu", map[string]any{"trx_id": 1}).AssertStatus(400)
}

// Subdomain blog.* menampilkan halaman /blog seperti middleware.ts Next.
func TestBlogSubdomainRewrite(t *testing.T) {
	app, _ := setup(t)
	h := routesHandler(app)
	cek := func(url string, code int, see string) {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
		if rec.Code != code || !strings.Contains(rec.Body.String(), see) {
			t.Errorf("GET %s = %d, ingin %d berisi %q", url, rec.Code, code, see)
		}
	}
	cek("http://blog.arvemart.test/", 200, `canonical" href="http://localhost:8080/blog"`)
	cek("http://blog.arvemart.test/story", 200, `canonical" href="http://localhost:8080/blog/story"`)
	cek("http://blog.arvemart.test/blog", 200, `canonical" href="http://localhost:8080/blog"`)
	cek("http://blog.arvemart.test/robots.txt", 200, "User-agent")
	cek("http://blog.arvemart.test/tidak-ada-artikel", 404, "")
	cek("http://arvemart.test/story", 404, "")
}

// Setelah login, pengguna hanya dialihkan ke path lokal.
func TestAttackOpenRedirectAfterLogin(t *testing.T) {
	app, c := setup(t)
	makeUser(t, app, "r@b.com", "rahasia1", true, true)
	for _, target := range []string{"//evil.test/x", "/\\evil.test", "https://evil.test"} {
		c.Get(target)
	}
	c.Get("/login?redirect=https://evil.test&next=//evil.test")
	r := c.Post("/login", arvestest.Form{"email": "r@b.com", "password": "rahasia1", "redirect": "https://evil.test", "next": "//evil.test"})
	if loc := r.Header.Get("Location"); loc == "" || strings.Contains(loc, "evil") || strings.HasPrefix(loc, "//") {
		t.Fatalf("login mengalihkan ke %q", loc)
	}
}

// Login dibatasi supaya password tidak bisa ditebak beruntun.
func TestLoginRateLimited(t *testing.T) {
	_, c := setup(t)
	var last *arvestest.Response
	for range 11 {
		last = c.Post("/login", arvestest.Form{"email": "x@b.com", "password": "salah-salah"})
	}
	last.AssertStatus(429)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// Galat jaringan ke iPaymu atau galat database tidak membocorkan alamat
// server atau teks SQL ke pembeli.
func TestErrorsDoNotLeakInternals(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ext := arvestest.New(t, routesHandler(e.app))
	e.ip.srv.Close() // iPaymu mati
	r := ext.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86", "customer_no": "1",
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID})
	r.AssertStatus(502).AssertSee("Layanan pembayaran tidak dapat dihubungi").AssertDontSee("127.0.0.1", "dial", "http://")
	// Database rusak: tabel produk hilang.
	if _, err := e.app.DB.Exec(context.Background(), "DROP TABLE products"); err != nil {
		t.Fatal(err)
	}
	ext.Get("/api/products/mobile-legends").AssertStatus(500).AssertDontSee("products", "SELECT", "no such table")
	ext.Get("/api/services/search?q=mobile").AssertDontSee("SELECT", "no such table")
}

// Akun dari arvemart-nextjs (bcryptjs, awalan $2a$ atau $2b$) tetap bisa
// masuk tanpa reset password.
func TestOldBcryptHashesCanLogin(t *testing.T) {
	app, _ := setup(t)
	for i, h := range []string{"$2a$12$gwCWr9sbfC87zOHXepRhyeg80DKakZa4gVOgbcgVXoSU6BSQ6Kt2m", "$2b$12$gwCWr9sbfC87zOHXepRhyeg80DKakZa4gVOgbcgVXoSU6BSQ6Kt2m"} {
		email := "lama" + strconv.Itoa(i) + "@contoh.id"
		u := makeUser(t, app, email, "sementara1", true, true)
		if _, err := app.DB.Exec(context.Background(), toko.Rebind(app.DB, "UPDATE users SET password = ? WHERE id = ?"), h, u.ID); err != nil {
			t.Fatal(err)
		}
		c := arvestest.New(t, routesHandler(app))
		c.Post("/login", arvestest.Form{"email": email, "password": "rahasia123"}).AssertRedirect("/")
		c.Get("/profile").AssertOK()
	}
}

// .env dari arvemart-nextjs memakai APP_ENV=PRODUCTION; tetap dianggap
// production (bukan mode development yang menampilkan galat rinci dan
// membuka webhook VIP untuk IP mana pun).
func TestUppercaseProductionEnv(t *testing.T) {
	app, c := setup(t, "APP_ENV", "PRODUCTION")
	if !app.Config.IsProduction() || app.Config.Debug {
		t.Fatalf("APP_ENV=PRODUCTION tidak dianggap production: %q debug=%v", app.Config.Env, app.Config.Debug)
	}
	c.JSON("POST", "/api/webhook/vipreseller", map[string]any{"data": map[string]any{"trxid": "X"}}).AssertStatus(403)
}

// /readyz melaporkan database mati dengan 503 tanpa membocorkan detail.
func TestReadyzReportsDatabase(t *testing.T) {
	app, c := setup(t)
	c.Get("/readyz").AssertOK().AssertSee(`"database":"ok"`)
	_ = app.DB.SQL().Close()
	c.Get("/readyz").AssertStatus(503).AssertSee(`"database":"fail"`).AssertDontSee("sql:")
}

// Menebak order id beruntun di halaman detail dibatasi.
func TestAttackOrderIDGuessingRateLimited(t *testing.T) {
	_, c := setup(t)
	limited := false
	for i := range 320 {
		if r := c.Get("/history/ORD-1797000000" + strconv.Itoa(1000+i)); r.Code == 429 {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("320 tebakan order id per menit tidak dibatasi")
	}
}

func TestUTCDSN(t *testing.T) {
	for _, c := range []struct{ conn, in, want string }{
		{"postgres", "postgres://u:p@h:5432/db?sslmode=disable", "postgres://u:p@h:5432/db?sslmode=disable&timezone=UTC"},
		{"postgres", "postgres://u:p@h/db", "postgres://u:p@h/db?timezone=UTC"},
		{"postgres", "host=h dbname=db", "host=h dbname=db timezone=UTC"},
		{"postgres", "postgres://h/db?TimeZone=Asia/Jakarta", "postgres://h/db?TimeZone=Asia/Jakarta"},
		{"mysql", "u:p@tcp(h:3306)/db?parseTime=true", "u:p@tcp(h:3306)/db?parseTime=true&time_zone=%27%2B00%3A00%27"},
		{"mariadb", "u:p@tcp(h)/db", "u:p@tcp(h)/db?time_zone=%27%2B00%3A00%27"},
		{"mysql", "u@tcp(h)/db?time_zone=%27%2B07%3A00%27", "u@tcp(h)/db?time_zone=%27%2B07%3A00%27"},
		{"sqlite", "file:x.db", "file:x.db"},
	} {
		if got := utcDSN(c.conn, c.in); got != c.want {
			t.Errorf("utcDSN(%s, %s) = %s, ingin %s", c.conn, c.in, got, c.want)
		}
	}
}

// Upload admin: berkas HTML/SVG ditolak walau bernama .png; berkas PNG yang
// diberi nama .html disimpan sebagai .png dan disajikan sebagai gambar
// dengan nosniff, jadi tidak bisa dijalankan sebagai halaman.
func TestAttackUploadPolyglot(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("UPLOAD_DIR", dir)
	t.Setenv("CLOUDINARY_CLOUD_NAME", "")
	e := setupToko(t)
	e.seed(t)
	c, _ := adminClient(t, e)
	send := func(filename string, data []byte) *arvestest.Response {
		token := csrfToken(t, c)
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		_ = w.WriteField("title", "Uji")
		part, _ := w.CreateFormFile("image", filename)
		_, _ = part.Write(data)
		_ = w.Close()
		req := httptest.NewRequest("POST", "/api/admin/banners", &b)
		req.Header.Set("Content-Type", w.FormDataContentType())
		req.Header.Set("X-CSRF-Token", token)
		req.Header.Set("Accept", "application/json")
		return c.Do(req)
	}
	send("gambar.png", []byte("<html><script>alert(1)</script></html>")).AssertStatus(400)
	send("gambar.png", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`)).AssertStatus(400)
	r := send("halaman.html", append(append([]byte{}, pngBytes...), []byte("<script>alert(1)</script>")...)).AssertStatus(201)
	img := jsonMap(t, r)["data"].(map[string]any)["image"].(string)
	if strings.HasSuffix(img, ".html") {
		t.Fatalf("berkas disimpan dengan ekstensi asli: %s", img)
	}
	got := arvestest.New(t, routesHandler(e.app)).Get(img).AssertOK()
	if ct := got.Header.Get("Content-Type"); !strings.HasPrefix(ct, "image/") || got.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("disajikan sebagai %q nosniff=%q", ct, got.Header.Get("X-Content-Type-Options"))
	}
}
