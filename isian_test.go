package main

import (
	"context"
	"strings"
	"testing"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Riot ID boleh berspasi di nama; nomor lain tetap tanpa spasi, dan nomor HP
// berawalan 62 disamakan menjadi 08.
func TestRapikanNomor(t *testing.T) {
	for in, want := range map[string]string{" 1234 5678 ": "12345678", "Si  Budi #1234": "Si Budi#1234", "0812 3456": "08123456"} {
		if got := toko.JoinCustomerNo("prepaid", in, ""); got != want {
			t.Errorf("JoinCustomerNo(%q) = %q, mau %q", in, got, want)
		}
	}
	pulsa := models.Product{ProductType: "prepaid", Category: "Pulsa", Brand: "TELKOMSEL"}
	game := models.Product{ProductType: "gamefeature", Brand: "FREE FIRE"}
	for in, want := range map[string]string{"+6281234567890": "081234567890", "6281234567890": "081234567890",
		"081234567890": "081234567890", "6212345": "6212345"} {
		if got := toko.NomorHP(pulsa, in); got != want {
			t.Errorf("NomorHP(%q) = %q, mau %q", in, got, want)
		}
	}
	if got := toko.NomorHP(game, "6281234567890"); got != "6281234567890" {
		t.Errorf("ID game tidak boleh diubah: %q", got)
	}
}

// Rapikan layanan memberi TV, aplikasi premium dan voucher isian yang benar,
// dan menulis ulang teks otomatis yang masih menyebut label lama.
func TestRapikanIsianKhusus(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	cases := []struct{ name, slug, brand, label, hint, want string }{
		{"Netflix Premium", "netflix-premium", "NETFLIX", "User ID", "Masukkan User ID", "Email atau Nomor WhatsApp"},
		{"Orange Tv", "orange-tv", "ORANGE TV", "Nomor Tujuan", "Masukkan nomor tujuan", "ID Pelanggan"},
		{"Google Play Us Region", "google-play-us-region", "GOOGLE PLAY US REGION", "User ID", "Masukkan User ID", "Nomor HP Penerima"},
	}
	for _, c := range cases {
		svc := models.Service{Name: c.name, Slug: c.slug, CategoryID: s.cat.ID, CustomerNoFormat: "satu_input",
			Field1Label: c.label, Field1Placeholder: c.hint, IsActive: true,
			HowToTopup: ptr("1. Masukkan " + c.label + ".\n2. Pesanan diproses otomatis setelah pembayaran berhasil."),
			Notes:      ptr("Catatan buatan admin")}
		if err := database.For[models.Service](e.app.DB).Create(ctx, &svc); err != nil {
			t.Fatal(err)
		}
		p := s.diamond
		p.ID, p.Slug, p.Brand, p.Category, p.BuyerSKUCode = 0, c.slug, c.brand, "Umum", c.slug
		if err := database.For[models.Product](e.app.DB).Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.svc.TidyServices(ctx); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		got, err := database.For[models.Service](e.app.DB).Where("slug", c.slug).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if got.Field1Label != c.want {
			t.Errorf("%s: label %q, mau %q", c.name, got.Field1Label, c.want)
		}
		if h := deref(got.HowToTopup); !strings.Contains(h, "Masukkan "+c.want) {
			t.Errorf("%s: cara top up %q", c.name, h)
		}
		if deref(got.Notes) != "Catatan buatan admin" {
			t.Errorf("%s: catatan admin berubah: %q", c.name, deref(got.Notes))
		}
	}
}
