package main

import (
	"context"
	"strings"
	"testing"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/cachedata"
	"arvemart-go/app/models"
)

// Layanan tanpa satu pun produk yang bisa dibeli tidak tampil di daftar toko,
// tanpa mengubah services.is_active, dan muncul lagi sendiri.
func TestLayananTanpaProdukAktifTidakTampil(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	db := e.app.DB
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// Seperti sync: status dari penyedia berubah, lalu cache dibuang.
	produk := func(vals map[string]any) {
		t.Helper()
		_, err := database.For[models.Product](db).Where("slug", "mobile-legends").Update(ctx, vals)
		must(err)
		cachedata.Bust()
	}
	c := arvestest.New(t, routesHandler(e.app))
	daftar := []string{"/?kategori=" + itoa(s.cat.ID), "/?q=mobile", "/daftar-harga", "/sitemap.xml",
		"/api/services", "/api/services/search?q=mobile"}
	cek := func(tampil bool) {
		t.Helper()
		for _, path := range daftar {
			body := c.Get(path).AssertOK().Body
			// Sitemap dan daftar memakai slug; nama kategori tidak memuatnya.
			if ada := strings.Contains(body, "mobile-legends"); ada != tampil {
				t.Errorf("%s: mobile-legends tampil = %v, want %v", path, ada, tampil)
			}
		}
	}
	cek(true)

	for _, mati := range []map[string]any{{"is_active": false}, {"buyer_product_status": false},
		{"seller_product_status": false}, {"gangguan": true}} {
		produk(mati)
		cek(false)
		for k, v := range mati {
			produk(map[string]any{k: !v.(bool)})
		}
		cek(true)
	}

	produk(map[string]any{"is_active": false})
	c.Get("/mobile-legends").AssertOK().AssertSee("Layanan ini sedang tidak tersedia")
	svc, err := database.For[models.Service](db).Find(ctx, s.svc.ID)
	must(err)
	if !svc.IsActive {
		t.Fatal("services.is_active tidak boleh diubah")
	}
	admin, _ := adminClient(t, e)
	admin.Get("/admin/services").AssertOK().AssertSee("Tidak tampil: belum ada produk aktif")

	// Tagihan pascabayar lama (product_pascas) tidak ikut hilang.
	must(database.For[models.ProductPasca](db).Create(ctx, &models.ProductPasca{ProductName: "Tagihan", Slug: "mobile-legends",
		BuyerSKUCode: "PASCA1", BuyerProductStatus: true, SellerProductStatus: true}))
	cachedata.Bust()
	// Daftar harga hanya berisi produk, jadi tidak ikut diperiksa di sini.
	daftar = []string{"/?kategori=" + itoa(s.cat.ID), "/sitemap.xml", "/api/services"}
	cek(true)
}
