package main

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"

	"arvemart-go/app/models"
)

// dariIP adalah browser baru di alamat IP lain.
func dariIP(t *testing.T, app *foundation.App, ip string) *arvestest.Client {
	h := routesHandler(app)
	return arvestest.New(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = ip + ":4000"
		h.ServeHTTP(w, r)
	}))
}

func cobaMasuk(c *arvestest.Client, email, password string) *arvestest.Response {
	c.Get("/login")
	return c.Post("/login", arvestest.Form{"email": email, "password": password})
}

// Batas per IP saja tidak cukup: penebak dengan banyak alamat juga
// dihentikan, tetapi pemilik akun tidak bisa dikunci dari akunnya sendiri.
func TestAttackPasswordGuessingFromManyAddresses(t *testing.T) {
	app, _ := setup(t)
	u := makeUser(t, app, "a@b.com", "rahasia1", true, true)
	makeUser(t, app, "lain@b.com", "rahasia1", true, true)

	laptop := dariIP(t, app, "198.51.100.1")
	masuk(t, laptop, "a@b.com", "rahasia1") // browser ini dikenal
	laptop.Get("/profile")
	laptop.Post("/logout", nil)

	satu := dariIP(t, app, "203.0.113.1")
	for range 5 {
		cobaMasuk(satu, "a@b.com", "salah-salah")
		satu.Get("/login").AssertSee("Email atau password salah")
	}
	cobaMasuk(satu, "A@B.com ", "rahasia1").AssertRedirect("/login")
	satu.Get("/login").AssertSee("Terlalu banyak percobaan. Coba lagi 15 menit lagi.")
	masuk(t, satu, "lain@b.com", "rahasia1") // akun lain tidak ikut berhenti

	for i := 2; i <= 10; i++ {
		c := dariIP(t, app, "203.0.113."+strconv.Itoa(i))
		for range 5 {
			cobaMasuk(c, "a@b.com", "salah-salah")
		}
	}
	baru := dariIP(t, app, "203.0.113.99")
	cobaMasuk(baru, "a@b.com", "rahasia1")
	if sudahMasuk(baru) {
		t.Fatal("50 password salah dari 10 alamat tidak menghentikan tebakan berikutnya")
	}

	masuk(t, laptop, "a@b.com", "rahasia1") // pemilik tetap bisa masuk di browsernya

	// Di browser yang belum dikenal, reset lewat email membuka jalan masuk.
	hp := dariIP(t, app, "203.0.113.1")
	if err := database.For[models.PasswordReset](app.DB).Create(context.Background(),
		&models.PasswordReset{UserID: u.ID, Token: hash("tok"), ExpiredAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	hp.Get("/reset-password?token=tok")
	hp.Post("/reset-password", arvestest.Form{"token": "tok", "password": "rahasia2", "password_confirmation": "rahasia2"}).AssertRedirect("/login")
	masuk(t, hp, "a@b.com", "rahasia2")
}

// Akun yang tidak ada dihentikan dengan cara yang sama, jadi jawabannya
// tidak membocorkan email mana yang terdaftar.
func TestLoginLimitDoesNotRevealAccounts(t *testing.T) {
	app, _ := setup(t)
	c := dariIP(t, app, "203.0.113.1")
	for range 6 {
		cobaMasuk(c, "tidak-ada@b.com", "salah-salah")
	}
	c.Get("/login").AssertSee("Terlalu banyak percobaan")
}

// Sesi yang dicuri tidak bisa dipakai menebak password lama. Semua tempat
// yang meminta password lagi memakai hitungan yang sama.
func TestAttackGuessPasswordInsideSession(t *testing.T) {
	const tunggu = "Terlalu banyak percobaan"
	ganti := func(lama string) arvestest.Form {
		return arvestest.Form{"name": "Budi", "email": "admin@toko.id", "no_hp": "0812", "current_password": lama, "new_password": "rahasia2"}
	}
	tempat := map[string]func(c *arvestest.Client, password string) string{
		"profil": func(c *arvestest.Client, p string) string {
			c.Post("/profile", ganti(p))
			return c.Get("/profile").Body
		},
		"api": func(c *arvestest.Client, p string) string {
			return c.JSON("PUT", "/api/me", map[string]any{"current_password": p, "new_password": "rahasia2"}).Body
		},
		"profil admin": func(c *arvestest.Client, p string) string { return c.Post("/admin/profile", ganti(p)).Body },
		"nyalakan 2FA": func(c *arvestest.Client, p string) string {
			return c.Post("/admin/keamanan/nyalakan", arvestest.Form{"password": p, "kode": "123456"}).Body
		},
		"matikan 2FA": func(c *arvestest.Client, p string) string {
			return c.Post("/admin/keamanan/matikan", arvestest.Form{"password": p, "kode": "123456"}).Body
		},
	}
	for nama, coba := range tempat {
		t.Run(nama, func(t *testing.T) {
			e := setupToko(t)
			c, u := adminClient(t, e)
			for i := range 5 {
				if body := coba(c, "salah-salah"); !strings.Contains(body, " salah") || strings.Contains(body, tunggu) {
					t.Fatalf("percobaan %d: %.200s", i+1, body)
				}
			}
			if body := coba(c, "rahasia1"); !strings.Contains(body, tunggu) {
				t.Fatalf("percobaan ke-6 tidak dihentikan: %.200s", body)
			}
			if got, err := models.Users().Find(t.Context(), u.ID); err != nil || got.Password != u.Password {
				t.Fatalf("password terganti: %v", err)
			}
			// Hitungannya milik pengguna, bukan satu halaman.
			for lain, coba := range tempat {
				if body := coba(c, "rahasia1"); !strings.Contains(body, tunggu) {
					t.Errorf("%s masih menerima tebakan: %.200s", lain, body)
				}
			}
		})
	}
}
