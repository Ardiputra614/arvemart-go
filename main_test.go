package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"

	"arvemart-go/app/models"
	"arvemart-go/routes"
)

// setup membuat app dengan SQLite di memori. env berisi pasangan nama dan
// nilai yang menimpa bawaan tes (mis. "APP_ENV", "production").
func setup(t testing.TB, env ...string) (*foundation.App, *arvestest.Client) {
	t.Helper()
	t.Setenv("DB_CONNECTION", "sqlite")
	t.Setenv("DB_DSN", "file:"+t.Name()+"?mode=memory&cache=shared")
	// TEST_DB_CONNECTION dan TEST_DB_DSN menjalankan tes di database asli
	// (MySQL/MariaDB/PostgreSQL kosong khusus tes: semua tabel dihapus).
	if conn := os.Getenv("TEST_DB_CONNECTION"); conn != "" {
		t.Setenv("DB_CONNECTION", conn)
		t.Setenv("DB_DSN", os.Getenv("TEST_DB_DSN"))
	}
	t.Setenv("APP_KEY", "base64:q83vEjRWeJCrze8SNFZ4kKvN7xI0VniQq83vEjRWeJA=")
	t.Setenv("APP_ENV", "testing")
	t.Setenv("MAIL_DRIVER", "log")
	t.Setenv("LOG_LEVEL", "error")
	for i := 0; i+1 < len(env); i += 2 {
		t.Setenv(env[i], env[i+1])
	}
	app, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	// Didaftarkan sebelum RefreshDatabase supaya ditutup setelah tabelnya
	// dihapus. Di database asli jumlah koneksinya terbatas.
	t.Cleanup(func() { _ = app.DB.Close() })
	arvestest.RefreshDatabase(t, app.DB)
	return app, arvestest.New(t, routes.Handler(app))
}

func hash(token string) string {
	s := sha256.Sum256([]byte(token))
	return hex.EncodeToString(s[:])
}

// makeUser membuat akun langsung di database, seperti akun lama ARVEMART.
func makeUser(t *testing.T, app *foundation.App, email, password string, verified, active bool) models.User {
	t.Helper()
	h, err := auth.Hash(password)
	if err != nil {
		t.Fatal(err)
	}
	u := models.User{Name: "Budi", Email: email, NoHp: "0812", Password: h, Role: models.RoleUser, IsActive: active, EmailVerified: verified}
	if err := database.For[models.User](app.DB).Create(context.Background(), &u); err != nil {
		t.Fatal(err)
	}
	return u
}

func TestPublicPagesAndSEO(t *testing.T) {
	_, c := setup(t)
	c.Get("/").AssertOK().AssertSee("<title>", "ARVEMART", `rel="canonical"`, "Login", "Cek Transaksi")
	c.Get("/login").AssertOK().AssertSee("noindex")
	c.Get("/register").AssertOK().AssertSee("no_hp")
	c.Get("/forgot-password").AssertOK()
	c.Get("/sitemap.xml").AssertOK().AssertSee("<loc>")
	c.Get("/robots.txt").AssertOK().AssertSee("User-agent")
	c.Get("/profile").AssertRedirect("/login")
}

func TestSchemaSeedsDefaults(t *testing.T) {
	app, _ := setup(t)
	ctx := context.Background()
	p := models.Profil(ctx)
	if p.ApplicationName != "ARVEMART" {
		t.Fatalf("profil = %q", p.ApplicationName)
	}
	rows, err := app.DB.Query(ctx, "SELECT name FROM providers")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatal("provider bawaan tidak dibuat")
	}
}

func TestRegisterVerifyLogin(t *testing.T) {
	app, c := setup(t)
	ctx := context.Background()
	c.Post("/register", arvestest.Form{"name": "Budi", "email": "Budi@Contoh.com", "no_hp": "08123", "password": "rahasia1"}).
		AssertRedirect("/verify-email?email=budi%40contoh.com")
	u, err := models.Users().Where("email", "budi@contoh.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if u.EmailVerified || u.Role != "user" || !u.IsActive || u.NoHp != "08123" {
		t.Fatalf("user baru salah: %+v", u)
	}
	// Email sama tidak boleh didaftarkan dua kali.
	c.Post("/register", arvestest.Form{"name": "B", "email": "budi@contoh.com", "no_hp": "1", "password": "rahasia1"}).AssertStatus(303)
	if n, _ := models.Users().Count(ctx); n != 1 {
		t.Fatalf("jumlah user = %d", n)
	}

	// Belum verifikasi: diarahkan ke halaman cek email.
	c.Post("/login", arvestest.Form{"email": "budi@contoh.com", "password": "rahasia1"}).
		AssertRedirect("/verify-email?email=budi%40contoh.com")

	// Ganti token yang dikirim email dengan token yang kita tahu.
	q := database.For[models.EmailVerification](app.DB)
	if _, err := q.Where("user_id", u.ID).Update(ctx, map[string]any{"token": hash("tok-ok")}); err != nil {
		t.Fatal(err)
	}
	c.Get("/verify?token=salah").AssertOK().AssertSee("Link tidak berlaku")
	c.Get("/verify?token=tok-ok").AssertOK().AssertSee("Email terverifikasi")
	c.Get("/verify?token=tok-ok").AssertOK().AssertSee("Link tidak berlaku")

	c.Post("/login", arvestest.Form{"email": "budi@contoh.com", "password": "salah"}).AssertRedirect("/login")
	c.Post("/login", arvestest.Form{"email": "budi@contoh.com", "password": "rahasia1"}).AssertRedirect("/")
	c.Get("/").AssertSee("Budi", "Logout", "History")
	c.Get("/profile").AssertOK().AssertSee("budi@contoh.com")
}

func TestExpiredVerifyToken(t *testing.T) {
	app, c := setup(t)
	u := makeUser(t, app, "a@b.com", "rahasia1", false, true)
	row := models.EmailVerification{UserID: u.ID, Token: hash("lama"), ExpiredAt: time.Now().Add(-time.Minute)}
	if err := database.For[models.EmailVerification](app.DB).Create(context.Background(), &row); err != nil {
		t.Fatal(err)
	}
	c.Get("/verify?token=lama").AssertSee("Link tidak berlaku")
}

func TestInactiveUserCannotLogin(t *testing.T) {
	app, c := setup(t)
	makeUser(t, app, "off@b.com", "rahasia1", true, false)
	c.Post("/login", arvestest.Form{"email": "off@b.com", "password": "rahasia1"}).AssertRedirect("/login")
	c.Get("/login").AssertSee("dinonaktifkan")
	c.Get("/profile").AssertRedirect("/login")
}

func TestProfileUpdateAndPassword(t *testing.T) {
	app, c := setup(t)
	ctx := context.Background()
	u := makeUser(t, app, "p@b.com", "rahasia1", true, true)
	c.Post("/login", arvestest.Form{"email": "p@b.com", "password": "rahasia1"}).AssertRedirect("/")
	c.Get("/profile")
	c.Post("/profile", arvestest.Form{"name": "Budi Baru", "no_hp": "0899", "current_password": "salah", "new_password": "barubaru"}).AssertRedirect("/profile")
	c.Get("/profile").AssertSee("Password lama salah")
	c.Post("/profile", arvestest.Form{"name": "Budi Baru", "no_hp": "0899", "current_password": "rahasia1", "new_password": "barubaru"}).AssertRedirect("/profile")
	got, _ := models.Users().Find(ctx, u.ID)
	if got.Name != "Budi Baru" || got.NoHp != "0899" || !auth.Check(got.Password, "barubaru") {
		t.Fatalf("profil tidak tersimpan: %+v", got)
	}
}

func TestResetPassword(t *testing.T) {
	app, c := setup(t)
	ctx := context.Background()
	u := makeUser(t, app, "r@b.com", "rahasia1", true, true)
	c.Get("/forgot-password")
	c.Post("/forgot-password", arvestest.Form{"email": "r@b.com"}).AssertRedirect("/forgot-password")
	c.Post("/forgot-password", arvestest.Form{"email": "tidak@ada.com"}).AssertRedirect("/forgot-password")
	q := database.For[models.PasswordReset](app.DB)
	if _, err := q.Where("user_id", u.ID).Update(ctx, map[string]any{"token": hash("reset-ok")}); err != nil {
		t.Fatal(err)
	}
	c.Get("/reset-password?token=reset-ok").AssertOK()
	c.Post("/reset-password", arvestest.Form{"token": "reset-ok", "password": "passbaru", "password_confirmation": "passbaru"}).AssertRedirect("/login")
	// Link hanya bisa dipakai sekali.
	c.Get("/reset-password?token=reset-ok")
	c.Post("/reset-password", arvestest.Form{"token": "reset-ok", "password": "lagi1234", "password_confirmation": "lagi1234"}).AssertStatus(303)
	got, _ := models.Users().Find(ctx, u.ID)
	if !auth.Check(got.Password, "passbaru") {
		t.Fatal("password baru tidak tersimpan")
	}
}

// Hash bcrypt dari arvemart-nextjs (bcryptjs memakai prefix $2b$) harus tetap bisa login.
func TestLegacyBcryptHash(t *testing.T) {
	h, err := auth.Hash("rahasia")
	if err != nil {
		t.Fatal(err)
	}
	legacy := "$2b$" + h[4:]
	if !auth.Check(legacy, "rahasia") {
		t.Fatalf("hash $2b$ tidak diterima: %s", legacy)
	}
}
