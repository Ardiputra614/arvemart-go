package main

import (
	"context"
	"fmt"
	"testing"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/cachedata"
	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Menyusun daftar harga dari nol memakai jumlah kueri yang tetap, berapa pun
// banyaknya layanan dan produk bercadangan. Di database yang jauh dari server,
// satu kueri per produk membuat halaman ini lebih dari 10 detik.
func TestDaftarHargaKueriTetap(t *testing.T) {
	t.Setenv("APP_DEBUG", "false") // detektor N+1 bawaan menutupi penghitung tes
	e, _ := setupAidiPayToko(t)
	e.seed(t)
	ctx := context.Background()
	db := e.app.DB
	cat := models.Category{Name: "Game Zona", IsActive: true}
	if err := database.For[models.Category](db).Create(ctx, &cat); err != nil {
		t.Fatal(err)
	}
	var products []models.Product
	for i := range 20 {
		slug := fmt.Sprintf("zona-%02d", i)
		// Berzona: AidiPay ditahan, jadi tiap produknya memeriksa cadangan VIP.
		v := models.Service{Name: "Zona " + slug, Slug: slug, CategoryID: cat.ID, CustomerNoFormat: "dua_input",
			Field1Label: "ID", Field1Placeholder: "ID", IsActive: true}
		if err := database.For[models.Service](db).Create(ctx, &v); err != nil {
			t.Fatal(err)
		}
		for j := range 5 {
			p := models.Product{Slug: slug, Category: "Game", Brand: slug, Type: "Umum", ProductType: toko.SyncGameFeature,
				BuyerProductStatus: true, SellerProductStatus: true, IsActive: true, Stock: "0", MinQuantity: 1, MaxQuantity: 1,
				StartCutOff: "00:00", EndCutOff: "00:00", Price: int64(1000 * (j + 1)), SellingPrice: int64(1100 * (j + 1))}
			ap, vip := p, p
			kode, provider := fmt.Sprintf("AP-Z%d-%d", i, j), "vipreseller"
			ap.Provider, ap.BuyerSKUCode, ap.ProductName = "aidipay", kode, fmt.Sprintf("AP %s %d Gems", slug, j+1)
			vsku := fmt.Sprintf("VZ%d-%d", i, j)
			ap.AltProvider, ap.AltSKUCode = &provider, &vsku
			// Cadangannya: produk VIP, aktif kecuali yang terakhir.
			vip.Provider, vip.BuyerSKUCode, vip.ProductName = "vipreseller", vsku, fmt.Sprintf("VIP %s %d Gems", slug, j+1)
			vip.SellerProductStatus = j < 4
			products = append(products, ap, vip)
		}
	}
	if _, err := database.For[models.Product](db).CreateMany(ctx, products); err != nil {
		t.Fatal(err)
	}
	cachedata.Bust()
	h := routesHandler(e.app)
	_, counts := queriesFor(t, h, "/daftar-harga")
	total := 0
	for q, n := range counts {
		total += n
		if n > 2 {
			t.Errorf("kueri berulang %d kali: %s", n, q)
		}
	}
	if total > 14 {
		t.Errorf("%d kueri, batas 14: %v", total, counts)
	}
	// AidiPay yang punya cadangan VIP aktif tetap dijual; yang cadangannya
	// ditutup penyedia tidak.
	e.c.Get("/daftar-harga/layanan/zona-00").AssertOK().AssertSee("zona-00 1 Gems", "zona-00 4 Gems").AssertDontSee("zona-00 5 Gems")
}
