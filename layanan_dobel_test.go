package main

import (
	"context"
	"strings"
	"testing"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/cachedata"
	"arvemart-go/app/controllers"
	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// VIP menulis "Shopee Pay", AidiPay "SHOPEEPAY": tetap satu layanan, satu
// baris per nominal, dan yang terlanjur dobel bisa digabung.
func TestLayananBedaEjaanSatu(t *testing.T) {
	e, _ := setupAidiPayToko(t)
	s := e.seed(t)
	ctx := context.Background()
	db := e.app.DB
	c, _ := adminClient(t, e)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	produk := func(sku, provider, brand, name, slug string, price int64) models.Product {
		p := s.diamond
		p.ID, p.BuyerSKUCode, p.Provider, p.Brand, p.ProductName, p.Slug = 0, sku, provider, brand, name, slug
		p.Category, p.Type, p.ProductType, p.Price, p.SellingPrice = "E-Money", "Umum", toko.SyncPrepaid, price, price+500
		p.NormalizedName = nil
		must(database.For[models.Product](db).Create(ctx, &p))
		return p
	}
	admin := models.Service{Name: "Shopee Pay", Slug: "shopee-pay", CategoryID: s.cat.ID, CustomerNoFormat: "satu_input", Field1Label: "Nomor Tujuan", IsActive: true}
	must(database.For[models.Service](db).Create(ctx, &admin))
	produk("SP20", "vipreseller", "Shopee Pay", "Shopee Pay Rp 20.000", toko.Slug("Shopee Pay Rp 20.000"), 20300)
	produk("AP-SP20", "aidipay", "SHOPEEPAY", "ShopeePay 20000", toko.Slug("ShopeePay 20000"), 20200)

	// "Buat otomatis" memakai layanan yang sudah ada, bukan membuat "ShopeePay".
	_, err := e.svc.AutoServices(ctx, nil)
	must(err)
	all, err := database.For[models.Service](db).Get(ctx)
	must(err)
	for _, v := range all {
		if v.ID != admin.ID && toko.KunciMerek(v.Name) == "shopeepay" {
			t.Fatalf("layanan dobel: %+v", v)
		}
	}
	tampil := func() string {
		rows, err := controllers.ServiceProducts(ctx, e.svc, "shopee-pay")
		must(err)
		var names []string
		for _, p := range rows {
			names = append(names, p.BuyerSKUCode)
		}
		return strings.Join(names, ",")
	}
	cachedata.Bust()
	// Belum dipasangkan pun nominal yang sama hanya tampil sekali.
	// E-wallet: AidiPay utama.
	if got := tampil(); got != "AP-SP20" {
		t.Fatal(got)
	}
	// AidiPay produksi: keduanya dipasangkan.
	row := models.Provider{Name: "aidipay", DisplayName: "AidiPay", ApiURL: "https://x.example", IsActive: true}
	must(database.For[models.Provider](db).Create(ctx, &row))
	if n, err := e.svc.PasangkanProvider(ctx); err != nil || n != 2 {
		t.Fatal(n, err)
	}

	// Yang terlanjur dobel: digabung ke layanan yang lebih dulu dibuat.
	dobel := models.Service{Name: "ShopeePay", Slug: "shopeepay", CategoryID: s.cat.ID + 1, CustomerNoFormat: "satu_input", Field1Label: "Nomor HP", IsActive: true}
	must(database.For[models.Service](db).Create(ctx, &dobel))
	produk("AP-SP50", "aidipay", "SHOPEEPAY", "ShopeePay 50000", "shopeepay", 50200)
	c.Get("/admin/services").AssertSee("Gabungkan layanan sejenis (1)", "menjadi Shopee Pay")
	c.Post("/admin/services/merge", nil).AssertRedirect("/admin/services")
	cachedata.Bust()
	if got := tampil(); got != "AP-SP20,AP-SP50" {
		t.Fatal(got)
	}
}
