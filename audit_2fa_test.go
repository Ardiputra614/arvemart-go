package main

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/auth"

	"arvemart-go/app/models"
)

// Admin dengan 2FA tidak bisa masuk hanya dengan password.
func TestAdminTwoFactor(t *testing.T) {
	e := setupToko(t)
	c, u := adminClient(t, e)
	c.Get("/admin/dashboard").AssertSee("/admin/keamanan", "verifikasi dua langkah")
	body := c.Get("/admin/keamanan").AssertOK().AssertSee("data:image/png;base64,").Body
	m := regexp.MustCompile(`<code>([A-Z2-7]{32})</code>`).FindStringSubmatch(body)
	if m == nil {
		t.Fatal("kunci tidak tampil")
	}
	// Kode saat ini tetap diterima walau pergantian 30 detik terjadi di tengah
	// permintaan; kode yang lebih lama tidak.
	code := func() string { s, _ := auth.TOTPCode(m[1], time.Now()); return s }
	c.Post("/admin/keamanan/nyalakan", arvestest.Form{"password": "salah", "kode": code()}).AssertStatus(422).AssertSee("Password salah")
	r := c.Post("/admin/keamanan/nyalakan", arvestest.Form{"password": "rahasia1", "kode": code()}).AssertOK().AssertSee("Simpan kode cadangan")
	// Satu kode per baris: token acak formulir bisa mirip kode.
	var cadangan []string
	for _, k := range regexp.MustCompile(`(?m)(?:^|>)([A-Z0-9]{5}-[A-Z0-9]{5})$`).FindAllStringSubmatch(r.Body, -1) {
		cadangan = append(cadangan, k[1])
	}
	if len(cadangan) != 8 || strings.Contains(r.Body, m[1]) {
		t.Fatalf("kode cadangan %d", len(cadangan))
	}
	if body := c.Get("/admin/keamanan").AssertOK().AssertSee("menyala", "8").Body; strings.Contains(body, cadangan[0]) || strings.Contains(body, m[1]) {
		t.Fatal("rahasia tampil lagi")
	}
	c.Get("/admin/dashboard").AssertOK().AssertDontSee("belum memakai verifikasi")

	lain := arvestest.New(t, routesHandler(e.app))
	lain.Get("/login/kode").AssertRedirect("/login")
	lain.Get("/login")
	lain.Post("/login", arvestest.Form{"email": u.Email, "password": "rahasia1"}).AssertRedirect("/login/kode")
	lain.Get("/admin/dashboard").AssertRedirect("/login") // password saja belum masuk
	lain.Get("/login/kode").AssertOK().AssertSee("Kode verifikasi")
	lain.Post("/login/kode", arvestest.Form{"kode": "123"}).AssertStatus(303)
	lain.Get("/login/kode").AssertSee("Kode salah")
	lain.Post("/login/kode", arvestest.Form{"kode": cadangan[0]}).AssertRedirect("/")
	lain.Get("/admin/dashboard").AssertOK()

	c.Get("/admin/keamanan")
	c.Post("/admin/keamanan/matikan", arvestest.Form{"password": "rahasia1", "kode": cadangan[0]}).AssertStatus(422) // sudah dipakai
	c.Post("/admin/keamanan/matikan", arvestest.Form{"password": "rahasia1", "kode": cadangan[1]}).AssertRedirect("/admin/keamanan")
	if on, err := auth.TwoFactorOn(t.Context(), e.app.DB, u.ID); on || err != nil {
		t.Fatalf("masih menyala: %v %v", on, err)
	}
	if lain.Get("/admin/dashboard").Code == 200 {
		t.Fatal("perangkat lain tidak dikeluarkan")
	}
	if n := count[models.AuditLog](t, e); n < 2 {
		t.Fatalf("audit log %d", n)
	}
}

// Menebak kode dihentikan per akun, juga dari browser baru.
func TestAttackTwoFactorGuessing(t *testing.T) {
	e := setupToko(t)
	_, u := adminClient(t, e)
	secret, err := auth.SetupTwoFactor(t.Context(), e.app.DB, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	first, _ := auth.TOTPCode(secret, time.Now())
	if _, ok, err := auth.EnableTwoFactor(t.Context(), e.app.DB, u.ID, first); !ok || err != nil {
		t.Fatal(ok, err)
	}
	for i := 0; i < 5; i++ {
		if ok, _ := auth.CheckTwoFactor(t.Context(), e.app.DB, u.ID, "salah"); ok {
			t.Fatal("kode salah diterima")
		}
	}
	c := arvestest.New(t, routesHandler(e.app))
	c.Get("/login")
	c.Post("/login", arvestest.Form{"email": u.Email, "password": "rahasia1"}).AssertRedirect("/login/kode")
	good, _ := auth.TOTPCode(secret, time.Now().Add(30*time.Second)) // benar dan belum dipakai
	c.Get("/login/kode")
	c.Post("/login/kode", arvestest.Form{"kode": good}).AssertStatus(303)
	c.Get("/login/kode").AssertSee("Terlalu banyak kode salah")
	c.Get("/admin/dashboard").AssertRedirect("/login")
}
