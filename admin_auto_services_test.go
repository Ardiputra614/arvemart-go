package main

import (
	"context"
	"testing"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

func TestAdminCreatesServicesFromProducts(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	c, _ := adminClient(t, e)
	ctx := context.Background()
	db := e.app.DB

	add := func(sku, name, slug, category, brand, ptype string) {
		p := models.Product{ProductName: name, Slug: slug, Category: category, Brand: brand, Type: "Umum", ProductType: ptype,
			SellerName: "VIPayment", BuyerSKUCode: sku, Price: 1000, SellingPrice: 1500, BuyerProductStatus: true, SellerProductStatus: true,
			IsActive: true, Stock: "0", MinQuantity: 1, MaxQuantity: 1, StartCutOff: "00:00", EndCutOff: "00:00", Provider: "vipreseller", UnlimitedStock: true}
		if err := database.For[models.Product](db).Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}
	// Data contoh menyalin brand Mobile Legends ke token PLN.
	if _, err := database.For[models.Product](db).Where("slug", "token-pln").Update(ctx, map[string]any{"brand": "PLN"}); err != nil {
		t.Fatal(err)
	}
	add("T5", "Telkomsel 5.000", "telkomsel-5-000", "Pulsa", "TELKOMSEL", "prepaid")
	add("TD1", "Telkomsel Data 1GB", "telkomsel-data-1gb", "Data", "TELKOMSEL", "prepaid")
	add("FF70", "Free Fire 70", "free-fire-70", "Free Fire", "Free Fire", "gamefeature")
	add("ML9", "9 Diamonds", "9-diamonds", "Games", "MOBILE LEGENDS", "prepaid")
	add("IG1", "IG Likes Murah", "ig-likes-murah", "Instagram Likes", "-", "socialmedia")
	add("AX5", "Axis 5.000", "promo-admin", "Pulsa", "AXIS", "prepaid") // slug diatur admin

	slugOf := func(sku string) string {
		p, err := database.For[models.Product](db).Where("buyer_sku_code", sku).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return p.Slug
	}
	services := func() int64 {
		n, err := database.For[models.Service](db).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := services()
	c.Get("/admin/services").AssertOK().AssertSee("Buat otomatis dari produk")
	c.Post("/admin/services/auto", nil).AssertRedirect("/admin/services")

	for sku, want := range map[string]string{"T5": "telkomsel", "TD1": "telkomsel", "FF70": "free-fire", "IG1": "instagram",
		"ML9": "mobile-legends", "AX5": "promo-admin", "ML86": "mobile-legends", "IGF1": "instagram-followers"} {
		if got := slugOf(sku); got != want {
			t.Errorf("%s: slug %q, mau %q", sku, got, want)
		}
	}
	if got := services() - before; got != 3 {
		t.Fatalf("layanan baru = %d, mau 3 (telkomsel, free-fire, instagram)", got)
	}
	tsel, err := database.For[models.Service](db).Where("slug", "telkomsel").First(ctx)
	if err != nil || tsel.Name != "Telkomsel" || tsel.Field1Label != "Nomor HP" || !tsel.IsActive {
		t.Fatalf("telkomsel = %+v %v", tsel, err)
	}
	cat, err := database.For[models.Category](db).Find(ctx, tsel.CategoryID)
	if err != nil || cat.Name != "Pulsa" {
		t.Fatalf("kategori telkomsel = %+v %v", cat, err)
	}
	ff, err := database.For[models.Service](db).Where("slug", "free-fire").First(ctx)
	if err != nil || ff.CategoryID != s.cat.ID || ff.Field1Label != "Player ID" { // kategori "Games" lama dipakai
		t.Fatalf("free fire = %+v %v", ff, err)
	}
	c.Get("/telkomsel").AssertOK().AssertSee("Telkomsel 5.000", "Telkomsel Data 1GB")

	// Diulang tidak menggandakan; layanan yang dihapus tidak dibuat lagi.
	if _, err := database.For[models.Service](db).Where("slug", "free-fire").Delete(ctx); err != nil {
		t.Fatal(err)
	}
	c.Post("/admin/services/auto", nil).AssertRedirect("/admin/services")
	if got := services() - before; got != 2 {
		t.Fatalf("sesudah diulang = %d, mau 2", got)
	}
}
