package main

import (
	"context"
	"testing"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// AidiPay menaruh saldo ShopeePay di kategori GAME. Sync menjadikannya e-money,
// tanpa mengubah saklar Is Active milik admin, dan memasangkannya dengan VIP.
func TestSaldoDompetAidiPayJadiEMoney(t *testing.T) {
	e, ap := setupAidiPayToko(t)
	e.seed(t)
	ctx := context.Background()
	db := e.app.DB
	item := func(code, name string) map[string]any {
		return map[string]any{"provider_code": code, "category": "GAME", "operator": "GAME", "name": name,
			"billing_mode": "markup", "harga_jual": 20500, "status": "normal", "is_active": true}
	}
	ap.catalog = []map[string]any{item("SHOP20H", "SALDO SHOPEE PAY 20K"), item("SHOP25H", "SALDO SHOPEE PAY 25K"),
		item("DRV20", "SALDO SHOPEE PAY DRIVER 20K")}

	add := func(p models.Product) {
		p.BuyerProductStatus, p.SellerProductStatus, p.UnlimitedStock = true, true, true
		p.StartCutOff, p.EndCutOff, p.Stock, p.MinQuantity, p.MaxQuantity = "00:00", "00:00", "0", 1, 1
		if err := database.For[models.Product](db).Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}
	add(models.Product{ProductName: "SHOPEE PAY 20.000", Slug: "shopee-pay", Category: "E-Money", Brand: "SHOPEE PAY", Type: "Umum",
		ProductType: toko.SyncPrepaid, Provider: "vipreseller", BuyerSKUCode: "SHP20", Price: 20200, SellingPrice: 21700, IsActive: true})
	// Keadaan yang tersimpan oleh sync sebelumnya.
	add(models.Product{ProductName: "SALDO SHOPEE PAY 20K", Slug: "saldo-shopee-pay-20k", Category: "Game", Brand: "GAME", Type: "Umum",
		ProductType: toko.SyncGameFeature, Provider: "aidipay", BuyerSKUCode: "AP-SHOP20H", Price: 20500, SellingPrice: 21525, IsActive: true})
	// Baris lama yang dimatikan admin.
	add(models.Product{ProductName: "SALDO SHOPEE PAY 25K", Slug: "saldo-shopee-pay-25k", Category: "Game", Brand: "GAME", Type: "Umum",
		ProductType: toko.SyncGameFeature, Provider: "aidipay", BuyerSKUCode: "AP-SHOP25H", Price: 20500, SellingPrice: 21525})

	if err := database.For[models.Provider](db).Create(ctx, &models.Provider{Name: "aidipay", DisplayName: "AidiPay", ApiURL: "https://x.example", IsActive: true}); err != nil {
		t.Fatal(err)
	}

	get := func(sku string) models.Product {
		p, err := database.For[models.Product](db).Where("buyer_sku_code", sku).First(ctx)
		if err != nil {
			t.Fatal(sku, err)
		}
		return p
	}
	sync := func() {
		if r := e.svc.SyncProducts(ctx, toko.SyncPrepaid, "aidipay"); !r.OK {
			t.Fatalf("sync: %+v", r)
		}
	}
	sync()
	for _, sku := range []string{"AP-SHOP20H", "AP-SHOP25H"} {
		if p := get(sku); p.ProductType != toko.SyncPrepaid || p.Category != "E-Money" || p.Brand != "SHOPEEPAY" || p.IsActive != (sku == "AP-SHOP20H") {
			t.Errorf("%s: %s %s %s aktif=%v", sku, p.ProductType, p.Category, p.Brand, p.IsActive)
		}
	}
	if p := get("AP-DRV20"); p.ProductType != toko.SyncGameFeature || !p.IsActive {
		t.Errorf("saldo driver tetap game: %+v", p)
	}
	if p := get("AP-ML86"); p.ProductType != toko.SyncGameFeature || !p.IsActive {
		t.Errorf("game tetap game: %+v", p)
	}
	if p := get("SHP20"); deref(p.AltProvider) != "aidipay" || deref(p.AltSKUCode) != "AP-SHOP20H" {
		t.Errorf("pasangan: %q %q", deref(p.AltProvider), deref(p.AltSKUCode))
	}

	// Sesudah dibetulkan, pilihan admin tidak ditimpa lagi.
	if _, err := database.For[models.Product](db).Where("buyer_sku_code", "AP-SHOP20H").Update(ctx, map[string]any{"is_active": false}); err != nil {
		t.Fatal(err)
	}
	sync()
	if get("AP-SHOP20H").IsActive {
		t.Error("produk yang dinonaktifkan admin diaktifkan lagi")
	}
}
