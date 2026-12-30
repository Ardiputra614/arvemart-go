package main

import (
	"context"
	"testing"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// AidiPay memberi operator "GAME": gamenya dibaca dari nama, lalu masuk ke
// layanan yang sudah dipakai produk VIP game itu tanpa mengubah layanannya.
func TestGameAidiPayMasukLayananVIP(t *testing.T) {
	e, ap := setupAidiPayToko(t)
	s := e.seed(t)
	ctx := context.Background()
	db := e.app.DB
	item := func(code, name string) map[string]any {
		return map[string]any{"provider_code": code, "category": "GAME", "operator": "GAME", "name": name,
			"billing_mode": "markup", "harga_jual": 1500, "status": "normal", "is_active": true}
	}
	ap.catalog = []map[string]any{item("M5", "MLBB 5 DIAMONDS"), item("M85", "MOBILE LEGEND 85 DIAMOND"),
		item("F5", "FF 5 DIAMOND"), item("X1", "Garena Shell 33")}

	svc := s.svc
	if _, err := database.For[models.Service](db).Where("id", svc.ID).Update(ctx, map[string]any{"name": "ML Diamonds", "logo": "poster.png"}); err != nil {
		t.Fatal(err)
	}
	add := func(p models.Product) {
		p.BuyerProductStatus, p.SellerProductStatus, p.IsActive = true, true, true
		p.StartCutOff, p.EndCutOff, p.Stock, p.MinQuantity, p.MaxQuantity = "00:00", "00:00", "0", 1, 1
		if err := database.For[models.Product](db).Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}
	add(models.Product{ProductName: "86 Diamonds", Slug: "mobile-legends", Category: "Mobile Legends A", Brand: "Mobile Legends A", Type: "Umum",
		ProductType: toko.SyncGameFeature, Provider: "vipreseller", BuyerSKUCode: "VML86", Price: 20000, SellingPrice: 21000})
	// Tersimpan oleh sync lama: brand GAME, slug dari nama.
	add(models.Product{ProductName: "MLBB 5 DIAMONDS", Slug: "mlbb-5-diamonds", Category: "Game", Brand: "GAME", Type: "Umum",
		ProductType: toko.SyncGameFeature, Provider: "aidipay", BuyerSKUCode: "AP-M5", Price: 1500, SellingPrice: 1500})

	sync := func() toko.SyncResult {
		r := e.svc.SyncProducts(ctx, toko.SyncPrepaid, "aidipay")
		if !r.OK {
			t.Fatalf("sync: %+v", r)
		}
		return r
	}
	get := func(sku string) models.Product {
		p, err := database.For[models.Product](db).Where("buyer_sku_code", sku).First(ctx)
		if err != nil {
			t.Fatal(sku, err)
		}
		return p
	}
	before, _ := database.For[models.Service](db).Count(ctx)
	r := sync()
	for _, sku := range []string{"AP-M5", "AP-M85"} {
		if p := get(sku); p.Brand != "Mobile Legends" || p.Slug != "mobile-legends" {
			t.Errorf("%s: brand=%q slug=%q", sku, p.Brand, p.Slug)
		}
	}
	// Belum ada layanan Free Fire: tidak dibuat di sini.
	if p := get("AP-F5"); p.Brand != "Free Fire" || p.Slug != "ff-5-diamond" {
		t.Errorf("free fire: brand=%q slug=%q", p.Brand, p.Slug)
	}
	if p := get("AP-X1"); p.Brand != "GAME" || p.Slug != "garena-shell-33" {
		t.Errorf("tidak dikenali: brand=%q slug=%q", p.Brand, p.Slug)
	}
	if after, _ := database.For[models.Service](db).Count(ctx); after != before {
		t.Errorf("sync membuat layanan: %d -> %d", before, after)
	}
	t.Log(r.Message)

	if _, err := e.svc.AutoServices(ctx, nil); err != nil {
		t.Fatal(err)
	}
	all, _ := database.For[models.Service](db).Get(ctx)
	for _, v := range all {
		if v.Name == "Game" {
			t.Error("layanan campuran Game terbuat")
		}
		if v.ID == svc.ID && (v.Name != "ML Diamonds" || v.Slug != "mobile-legends" || v.Logo == nil || *v.Logo != "poster.png") {
			t.Errorf("layanan lama berubah: %+v", v)
		}
	}
	if p := get("AP-X1"); p.Slug != "garena-shell-33" {
		t.Errorf("tidak dikenali dipindah: %q", p.Slug)
	}
}
