package main

import (
	"context"
	"testing"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// Sesi yang dicuri tidak boleh cukup untuk mengganti email (lalu reset
// password lewat email baru): butuh password saat ini.
func TestAttackChangeEmailWithoutPassword(t *testing.T) {
	app, c := setup(t)
	ctx := context.Background()
	u := makeUser(t, app, "a@b.com", "rahasia1", true, true)
	masuk(t, c, "a@b.com", "rahasia1")
	c.Get("/profile")
	c.JSON("PUT", "/api/me", map[string]any{"email": "pencuri@b.com"}).AssertStatus(400)
	c.JSON("PUT", "/api/me", map[string]any{"email": "pencuri@b.com", "current_password": "salah"}).AssertStatus(400)
	if got, _ := models.Users().Find(ctx, u.ID); got.Email != "a@b.com" {
		t.Fatalf("email diganti tanpa password: %s", got.Email)
	}
	c.JSON("PUT", "/api/me", map[string]any{"email": "baru@b.com", "current_password": "rahasia1"}).AssertOK()
	if got, _ := models.Users().Find(ctx, u.ID); got.Email != "baru@b.com" {
		t.Fatalf("email tidak terganti: %s", got.Email)
	}
}

func TestAttackAdminChangeEmailWithoutPassword(t *testing.T) {
	e := setupToko(t)
	c, u := adminClient(t, e)
	form := func(password string) arvestest.Form {
		return arvestest.Form{"name": "Budi", "email": "pencuri@toko.id", "no_hp": "0812", "current_password": password}
	}
	c.Get("/admin/profile")
	c.Post("/admin/profile", form(""))
	if got, _ := models.Users().Find(context.Background(), u.ID); got.Email != u.Email {
		t.Fatalf("email admin diganti tanpa password: %s", got.Email)
	}
	c.Post("/admin/profile", form("rahasia1"))
	if got, _ := models.Users().Find(context.Background(), u.ID); got.Email != "pencuri@toko.id" {
		t.Fatalf("email admin tidak terganti dengan password benar: %s", got.Email)
	}
}

// Minta reset berulang dari banyak alamat tidak membanjiri kotak masuk: token
// lama tidak diganti dan email baru tidak dikirim selama beberapa menit.
func TestAttackFloodResetEmail(t *testing.T) {
	app, _ := setup(t)
	u := makeUser(t, app, "a@b.com", "rahasia1", true, true)
	token := func() string {
		r, err := database.For[models.PasswordReset](app.DB).Where("user_id", u.ID).First(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return r.Token
	}
	minta := func(ip string) {
		c := dariIP(t, app, ip)
		c.Get("/forgot-password")
		c.Post("/forgot-password", arvestest.Form{"email": "a@b.com"}).AssertRedirect("/forgot-password")
	}
	minta("203.0.113.1")
	pertama := token()
	minta("203.0.113.2")
	if token() != pertama {
		t.Fatal("email reset kedua dikirim dalam hitungan detik")
	}
}

// Produk tanpa harga jual tidak bisa dipesan pembeli (toko akan membayar
// modalnya ke provider).
func TestAttackBuyProductWithoutPrice(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	if _, err := database.For[models.Product](e.app.DB).Where("id", s.diamond.ID).
		Update(context.Background(), map[string]any{"selling_price": 0}); err != nil {
		t.Fatal(err)
	}
	pembeli(t, e).JSON("POST", "/api/create-transaction", map[string]any{
		"product_id": s.diamond.ID, "product_name": s.diamond.ProductName, "customer_no": "123456781234",
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID, "payment_type": "qris", "wa_pembeli": "081234",
	}).AssertStatus(400)
	if n, _ := database.For[models.Transaction](e.app.DB).Count(context.Background()); n != 0 {
		t.Fatalf("transaksi dibuat untuk produk tanpa harga: %d", n)
	}
}
