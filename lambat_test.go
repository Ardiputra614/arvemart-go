package main

import (
	"context"
	"fmt"
	"testing"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Simpan massal tidak boleh satu perintah per baris: database yang jauh dari
// server membuat ribuan UPDATE memakan beberapa menit.
func TestBulkSavesUseFewQueries(t *testing.T) {
	e := setupToko(t)
	ctx := context.Background()
	db := e.app.DB
	products := make([]models.Product, 1200)
	for i := range products {
		products[i] = models.Product{Provider: "vipreseller", ProductName: "Produk", BuyerSKUCode: fmt.Sprintf("M%d", i),
			Slug: "massal", Category: fmt.Sprintf("Kategori %d", i%120), Price: int64(1000 + i), SellingPrice: int64(1000 + i)}
	}
	if _, err := database.For[models.Product](db).CreateMany(ctx, products); err != nil {
		t.Fatal(err)
	}
	if err := database.For[models.ProductMargin](db).Create(ctx, &models.ProductMargin{Provider: "vipreseller", Category: "*", MarginType: "flat", NominalMargin: 250, IsActive: true}); err != nil {
		t.Fatal(err)
	}
	hitung := func(name string, max int, fn func(context.Context) error) {
		t.Helper()
		track := database.TrackQueries(ctx)
		if err := fn(track); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		n := 0
		for _, k := range database.QueryCounts(track) {
			n += k
		}
		if n > max {
			t.Errorf("%s: %d perintah database, maksimal %d", name, n, max)
		}
	}
	hitung("hitung ulang harga", 15, func(c context.Context) error {
		res, err := toko.RecalcPrices(c, db, "vipreseller", "")
		if err == nil && res.Updated < 1200 {
			t.Errorf("hanya %d harga berubah", res.Updated)
		}
		return err
	})
	p, err := database.For[models.Product](db).Where("buyer_sku_code", "M7").First(ctx)
	if err != nil || p.SellingPrice != 1257 {
		t.Fatalf("harga M7 = %d (%v), mau 1257", p.SellingPrice, err)
	}
	s := toko.Of(e.app)
	hitung("lengkapi kategori", 10, func(c context.Context) error {
		_, err := s.BackfillProviderCategories(c, "vipreseller")
		return err
	})
	n, err := database.For[models.ProviderCategory](db).Where("category", "Kategori 7").Count(ctx)
	if err != nil || n != 1 {
		t.Fatalf("kategori terdaftar = %d (%v)", n, err)
	}
}
