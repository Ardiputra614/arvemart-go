package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// API aplikasi Android admin (/api/app).

// appLogin mengirim login aplikasi seperti dari HP: JSON tanpa cookie.
func appLogin(t *testing.T, e *tokoEnv, body map[string]any) (*arvestest.Response, map[string]any) {
	t.Helper()
	req := newJSONRequest(t, "POST", "/api/app/login", body)
	r := arvestest.New(t, routesHandler(e.app)).Do(req)
	var out map[string]any
	r.AssertJSON(&out)
	return r, out
}

// appClient mengembalikan klien yang membawa token aplikasi, tanpa cookie.
func appClient(t *testing.T, e *tokoEnv, token string) *arvestest.Client {
	t.Helper()
	c := arvestest.New(t, routesHandler(e.app))
	c.Headers["Authorization"] = "Bearer " + token
	return c
}

func makeAdmin(t *testing.T, e *tokoEnv, email string) models.User {
	t.Helper()
	u := makeUser(t, e.app, email, "rahasia1", true, true)
	if _, err := models.Users().Where("id", u.ID).Update(context.Background(), map[string]any{"role": models.RoleSuperadmin}); err != nil {
		t.Fatal(err)
	}
	return u
}

func appToken(t *testing.T, e *tokoEnv, email string) string {
	t.Helper()
	r, out := appLogin(t, e, map[string]any{"email": email, "password": "rahasia1", "perangkat": "Pixel"})
	r.AssertOK()
	tok, _ := out["token"].(string)
	if !strings.HasPrefix(tok, "arv_") {
		t.Fatalf("tidak ada token: %s", r.Body)
	}
	return tok
}

func TestAppLoginHanyaAdmin(t *testing.T) {
	e := setupToko(t)
	makeUser(t, e.app, "biasa@toko.id", "rahasia1", true, true)
	makeAdmin(t, e, "admin@toko.id")

	r, out := appLogin(t, e, map[string]any{"email": "biasa@toko.id", "password": "rahasia1"})
	r.AssertStatus(403)
	if out["token"] != nil {
		t.Fatal("pengguna biasa mendapat token")
	}
	r, _ = appLogin(t, e, map[string]any{"email": "admin@toko.id", "password": "salah"})
	r.AssertStatus(401)
	tok := appToken(t, e, "ADMIN@toko.id")
	appClient(t, e, tok).Get("/api/app/saya").AssertOK().AssertSee("admin@toko.id")
}

func TestAppLoginDuaFaktor(t *testing.T) {
	e := setupToko(t)
	u := makeAdmin(t, e, "admin@toko.id")
	ctx := context.Background()
	secret, err := auth.SetupTwoFactor(ctx, e.app.DB, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	code, _ := auth.TOTPCode(secret, time.Now().Add(-30*time.Second))
	if _, ok, err := auth.EnableTwoFactor(ctx, e.app.DB, u.ID, code); !ok || err != nil {
		t.Fatal(ok, err)
	}
	r, out := appLogin(t, e, map[string]any{"email": "admin@toko.id", "password": "rahasia1"})
	r.AssertOK()
	if out["two_factor"] != true || out["token"] != nil {
		t.Fatalf("2FA tidak diminta: %s", r.Body)
	}
	r, _ = appLogin(t, e, map[string]any{"email": "admin@toko.id", "password": "rahasia1", "kode": "000000"})
	r.AssertStatus(401)
	good, _ := auth.TOTPCode(secret, time.Now())
	r, out = appLogin(t, e, map[string]any{"email": "admin@toko.id", "password": "rahasia1", "kode": good})
	r.AssertOK()
	if out["token"] == nil {
		t.Fatalf("tidak ada token: %s", r.Body)
	}
}

func TestAppLoginDibatasi(t *testing.T) {
	e := setupToko(t)
	makeAdmin(t, e, "admin@toko.id")
	for range 5 {
		r, _ := appLogin(t, e, map[string]any{"email": "admin@toko.id", "password": "salah"})
		r.AssertStatus(401)
	}
	r, _ := appLogin(t, e, map[string]any{"email": "admin@toko.id", "password": "rahasia1"})
	r.AssertStatus(429)
}

func TestAppAPIMenolakTanpaToken(t *testing.T) {
	e := setupToko(t)
	for _, path := range []string{"/api/app/saya", "/api/app/ringkasan", "/api/app/transaksi", "/api/app/produk", "/api/app/topup"} {
		arvestest.New(t, routesHandler(e.app)).Get(path).AssertStatus(401)
		appClient(t, e, "arv_palsu").Get(path).AssertStatus(401)
	}
	// Sesi web admin tidak berlaku di API aplikasi (tanpa token, tanpa CSRF).
	web, _ := adminClient(t, e)
	web.Get("/api/app/ringkasan").AssertStatus(401)
	// Token tanpa scope admin ditolak.
	u := makeAdmin(t, e, "lain@toko.id")
	tok, err := auth.IssueTokenWith(context.Background(), e.app.DB, u.ID, auth.TokenOptions{Name: "lain"})
	if err != nil {
		t.Fatal(err)
	}
	appClient(t, e, tok).Get("/api/app/ringkasan").AssertStatus(403)
}

func TestAppTokenDicabut(t *testing.T) {
	e := setupToko(t)
	u := makeAdmin(t, e, "admin@toko.id")
	ctx := context.Background()

	// Logout aplikasi.
	tok := appToken(t, e, "admin@toko.id")
	c := appClient(t, e, tok)
	c.JSON("POST", "/api/app/logout", map[string]any{}).AssertOK()
	c.Get("/api/app/saya").AssertStatus(401)

	// Akun dinonaktifkan atau bukan admin lagi.
	tok = appToken(t, e, "admin@toko.id")
	c = appClient(t, e, tok)
	c.Get("/api/app/saya").AssertOK()
	if _, err := models.Users().Where("id", u.ID).Update(ctx, map[string]any{"role": models.RoleUser}); err != nil {
		t.Fatal(err)
	}
	c.Get("/api/app/saya").AssertStatus(403)
	if _, err := models.Users().Where("id", u.ID).Update(ctx, map[string]any{"role": models.RoleSuperadmin}); err != nil {
		t.Fatal(err)
	}

	// Ganti password di web mencabut token.
	web, _ := loginAs(t, e, "admin2@toko.id", models.RoleSuperadmin)
	tok2 := appToken(t, e, "admin2@toko.id")
	web.Get("/profile").AssertOK()
	web.Post("/profile", arvestest.Form{"name": "Budi", "email": "admin2@toko.id", "no_hp": "0812",
		"current_password": "rahasia1", "password": "rahasiabaru1", "password_confirmation": "rahasiabaru1", "new_password": "rahasiabaru1"}).AssertStatus(303)
	appClient(t, e, tok2).Get("/api/app/saya").AssertStatus(401)

	// Cabut dari halaman keamanan.
	web3, u3 := loginAs(t, e, "admin3@toko.id", models.RoleSuperadmin)
	tok3 := appToken(t, e, "admin3@toko.id")
	web3.Get("/admin/keamanan").AssertOK().AssertSee("Pixel")
	rows, err := auth.Tokens(ctx, e.app.DB, u3.ID)
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	web3.Post("/admin/keamanan/perangkat/"+strconv.FormatInt(rows[0].ID, 10)+"/cabut", nil).AssertRedirect("/admin/keamanan")
	appClient(t, e, tok3).Get("/api/app/saya").AssertStatus(401)
}

func TestAppUrusanHarian(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	makeAdmin(t, e, "admin@toko.id")
	c := appClient(t, e, appToken(t, e, "admin@toko.id"))

	var first map[string]any
	c.Get("/api/app/notifikasi").AssertOK().AssertJSON(&first)
	since := first["now"].(string)

	paid := e.paidTx(t, s, "123456|1234")

	var sum map[string]any
	c.Get("/api/app/ringkasan").AssertOK().AssertJSON(&sum)
	if sum["today"].(map[string]any)["orders"].(float64) != 1 {
		t.Fatalf("ringkasan: %v", sum["today"])
	}
	time.Sleep(3100 * time.Millisecond) // jendela notifikasi per detik penuh, ditahan 1 detik
	var notif map[string]any
	c.Get("/api/app/notifikasi?sejak=" + url.QueryEscape(since)).AssertOK().AssertJSON(&notif)
	if len(notif["paid"].([]any)) != 1 {
		t.Fatalf("notifikasi: %v", notif)
	}
	// Pemeriksaan berikutnya tidak mengulang pesanan yang sama.
	var lagi map[string]any
	c.Get("/api/app/notifikasi?sejak=" + url.QueryEscape(notif["now"].(string))).AssertOK().AssertJSON(&lagi)
	if len(lagi["paid"].([]any)) != 0 {
		t.Fatalf("notifikasi terulang: %v", lagi)
	}
	c.Get("/api/app/transaksi").AssertOK().AssertSee(paid.OrderID)
	c.Get("/api/app/transaksi/" + paid.OrderID).AssertOK().AssertSee("123456|1234")
	c.Get("/api/app/monitor/antrean").AssertOK()

	// Nonaktifkan produk; kolom lain tidak bisa diubah lewat aplikasi.
	id := strconv.FormatInt(s.diamond.ID, 10)
	c.JSON("POST", "/api/app/produk/"+id+"/aktif", map[string]any{"aktif": false, "selling_price": 1}).AssertOK()
	p, err := database.For[models.Product](e.app.DB).Find(context.Background(), s.diamond.ID)
	if err != nil || p.IsActive || p.SellingPrice != s.diamond.SellingPrice {
		t.Fatalf("produk: %+v %v", p, err)
	}
	c.JSON("POST", "/api/app/produk/"+id+"/aktif", map[string]any{"aktif": true}).AssertOK()

	// Halaman yang tidak disediakan aplikasi tidak terbuka untuk token.
	c.JSON("POST", "/api/admin/users", map[string]any{"name": "x"}).AssertStatus(401)
}

func TestAppTopupTidakDobel(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	makeAdmin(t, e, "admin@toko.id")
	c := appClient(t, e, appToken(t, e, "admin@toko.id"))

	c.Get("/api/app/topup").AssertOK().AssertSee("mobile-legends")
	c.Get("/api/app/topup/mobile-legends").AssertOK().AssertSee("86 Diamonds", "Zone ID").AssertDontSee("Habis")
	body := map[string]any{"product_id": s.diamond.ID, "field1": "123456", "field2": "1234", "customer_name": "Budi",
		"agree": true, "request_id": "req-abcdef-1"}
	var a, b map[string]any
	c.JSON("POST", "/api/app/topup/mobile-legends", body).AssertStatus(201).AssertJSON(&a)
	c.JSON("POST", "/api/app/topup/mobile-legends", body).AssertOK().AssertJSON(&b)
	if a["data"].(map[string]any)["order_id"] != b["data"].(map[string]any)["order_id"] {
		t.Fatal(a, b)
	}
	n, err := database.For[models.Transaction](e.app.DB).Count(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("transaksi = %d %v", n, err)
	}
	body["request_id"], body["field1"] = "req-abcdef-2", ""
	c.JSON("POST", "/api/app/topup/mobile-legends", body).AssertStatus(400)

	// Harga custom dari aplikasi (angka).
	c.Get("/api/app/topup/mobile-legends").AssertOK().AssertSee(`"custom_price":true`)
	body["request_id"], body["field1"], body["custom_price"] = "req-abcdef-3", "123456", 19000.5
	c.JSON("POST", "/api/app/topup/mobile-legends", body).AssertStatus(400)
	body["custom_price"] = 19000
	var d map[string]any
	c.JSON("POST", "/api/app/topup/mobile-legends", body).AssertStatus(201).AssertJSON(&d)
	tr := e.tx(t, d["data"].(map[string]any)["order_id"].(string))
	if tr.SellingPrice != 19000 || tr.GrossAmount != 19000+tr.ApplicationFee {
		t.Fatalf("transaksi = %+v", tr)
	}
}

func TestAppLaporanDanHarga(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	makeAdmin(t, e, "admin@toko.id")
	c := appClient(t, e, appToken(t, e, "admin@toko.id"))
	paid := e.paidTx(t, s, "123456|1234")

	sum := jsonMap(t, c.Get("/api/app/ringkasan").AssertOK())
	week := sum["week"].([]any)
	hari := time.Now().In(time.FixedZone("WIB", 7*3600))
	last := week[len(week)-1].(map[string]any)
	if len(week) != 7 || last["date"] != hari.Format("2006-01-02") || last["orders"].(float64) != 1 || last["revenue"].(float64) <= 0 {
		t.Fatalf("grafik 7 hari: %v", week)
	}

	dari, sampai := hari.AddDate(0, 0, -6).Format("2006-01-02"), hari.Format("2006-01-02")
	q := "?dari=" + dari + "&sampai=" + sampai
	rep := jsonMap(t, c.Get("/api/app/laporan"+q).AssertOK())["data"].(map[string]any)
	days := rep["days"].([]any)
	if rep["orders"].(float64) != 1 || len(days) != 7 || days[6].(map[string]any)["orders"].(float64) != 1 {
		t.Fatalf("laporan: %v", rep)
	}
	c.Get("/api/app/laporan/csv"+q).AssertOK().AssertSee("LAPORAN TRANSAKSI", paid.OrderID, "Total Transaksi,1")
	c.Get("/api/app/laporan?dari=" + sampai + "&sampai=" + dari).AssertStatus(400)
	c.Get("/api/app/laporan/csv").AssertStatus(400)
	arvestest.New(t, routesHandler(e.app)).Get("/api/app/laporan/csv" + q).AssertStatus(401)

	// Harga: hanya nilai margin yang berubah, lalu harga jual dihitung ulang.
	m := models.ProductMargin{Provider: "vipreseller", Category: s.diamond.Category, MarginType: "flat", NominalMargin: 1000, IsActive: true}
	if err := database.For[models.ProductMargin](e.app.DB).Create(context.Background(), &m); err != nil {
		t.Fatal(err)
	}
	c.Get("/api/app/margin").AssertOK().AssertSee(s.diamond.Category)
	path := "/api/app/margin/" + strconv.FormatInt(int64(m.ID), 10)
	c.JSON("POST", path, map[string]any{"nominal_margin": 2500, "category": "Lain", "is_active": false}).AssertOK().AssertSee("harga produk diperbarui")
	got, err := database.For[models.ProductMargin](e.app.DB).Find(context.Background(), m.ID)
	if err != nil || got.NominalMargin != 2500 || got.Category != s.diamond.Category || !got.IsActive || got.MarginType != "flat" {
		t.Fatalf("margin: %+v %v", got, err)
	}
	p, err := database.For[models.Product](e.app.DB).Find(context.Background(), s.diamond.ID)
	if err != nil || p.SellingPrice != p.Price+2500 {
		t.Fatalf("harga: %+v %v", p, err)
	}
	c.JSON("POST", path, map[string]any{"nominal_margin": -1}).AssertStatus(422)
}

func newJSONRequest(t *testing.T, method, path string, body any) *http.Request {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	return req
}

// Cek nickname sebelum top up tunai dari aplikasi.
func TestAppCekAkun(t *testing.T) {
	e := setupToko(t)
	e.seed(t)
	makeAdmin(t, e, "admin@toko.id")
	c := appClient(t, e, appToken(t, e, "admin@toko.id"))

	c.Get("/api/app/topup/mobile-legends").AssertOK().AssertSee(`"check":"nickname"`, `"check_zone":true`)
	c.Get("/api/app/topup/instagram-followers").AssertOK().AssertSee(`"check":""`)
	c.JSON("POST", "/api/app/topup/mobile-legends/cek", map[string]any{"field1": "123 45", "field2": "2000"}).
		AssertOK().AssertSee(`"success":true`, "Itacimo mobile-legends 2000")
	c.JSON("POST", "/api/app/topup/mobile-legends/cek", map[string]any{"field1": "000", "field2": "2000"}).
		AssertOK().AssertSee(`"success":false`, "Nama akun belum bisa dicek, pastikan ID benar")
	c.JSON("POST", "/api/app/topup/mobile-legends/cek", map[string]any{"field1": "12345"}).AssertStatus(400)
	// Tanpa token ditolak.
	arvestest.New(t, routesHandler(e.app)).JSON("POST", "/api/app/topup/mobile-legends/cek", map[string]any{"field1": "1"}).AssertStatus(419)
}
