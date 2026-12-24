package main

import (
	"context"
	"fmt"
	"testing"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Margin per kategori toko: urutan kategori toko > kategori VIP > "*", aturan
// Rp 0 tidak dipakai, dan sync / pindah layanan memakai aturan yang benar.
func TestStoreCategoryMargin(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	c, _ := adminClient(t, e)
	ctx := context.Background()
	db := e.app.DB

	harga := func(sku string) int64 {
		t.Helper()
		p, err := database.For[models.Product](db).Where("buyer_sku_code", sku).First(ctx)
		if err != nil {
			t.Fatalf("produk %s: %v", sku, err)
		}
		return p.SellingPrice
	}
	cek := func(tahap string, want map[string]int64) {
		t.Helper()
		for sku, w := range want {
			if got := harga(sku); got != w {
				t.Fatalf("%s: harga %s = %d, mau %d", tahap, sku, got, w)
			}
		}
	}
	rule := func(category string) models.ProductMargin {
		t.Helper()
		m, err := database.For[models.ProductMargin](db).Where("category", category).First(ctx)
		if err != nil {
			t.Fatalf("aturan %s: %v", category, err)
		}
		return m
	}
	simpan := func(kategori, jenis, nilai string) {
		t.Helper()
		c.Post("/admin/margin/store", arvestest.Form{"provider": "vipreseller", "store_category": kategori, "margin_type": jenis, "value": nilai}).
			AssertRedirect("/admin/margin")
	}
	games, pln := fmt.Sprint(s.cat.ID), fmt.Sprint(s.pln.ID)

	// Keadaan yang merugikan: "*" 6% tetapi kategori VIP berisi Rp 0.
	for _, m := range []models.ProductMargin{
		{Provider: "vipreseller", Category: "*", MarginType: "percentage", PercentageMargin: 6, IsActive: true},
		{Provider: "vipreseller", Category: "Diamond", MarginType: "flat", IsActive: true},
		{Provider: "vipreseller", Category: "PLN", MarginType: "flat", NominalMargin: 300, IsActive: true},
	} {
		if err := database.For[models.ProductMargin](db).Create(ctx, &m); err != nil {
			t.Fatal(err)
		}
	}
	c.Post("/admin/margin/recalc", arvestest.Form{"provider": "vipreseller"}).AssertRedirect("/admin/margin")
	cek("aturan Rp 0 dilewati", map[string]int64{"ML86": 20140, "PLN20": 20400, "IGF1": 11})
	c.Get("/admin/margin").AssertSee("Margin per Kategori", "1 aturan kosong", "belum diisi", "Games (")

	// Kategori toko menang atas kategori VIP dan "*", harga langsung berubah.
	simpan(games, "flat", "500")
	cek("Games +500", map[string]int64{"ML86": 19500, "ML5": 1800, "IGF1": 510, "PLN20": 20400})
	simpan(pln, "percentage", "2")
	cek("PLN 2%", map[string]int64{"PLN20": 20502, "ML86": 19500})
	simpan(pln, "percentage", "3") // menimpa, bukan menambah
	cek("PLN 3%", map[string]int64{"PLN20": 20703})
	// Nilai 0 ditolak.
	simpan(games, "flat", "0")
	cek("nilai 0", map[string]int64{"ML86": 19500})

	// Sync: produk lama, produk baru yang ikut layanan, dan produk tanpa layanan.
	e.vip.catalog["/prepaid"] = `{"result":true,"data":[
	 {"code":"ML86","name":"MOBILE LEGENDS 86 Diamonds","brand":"MOBILE LEGENDS","category":"Diamond","price":{"basic":19500},"status":"available","prepost":"prepaid","type":"Umum"},
	 {"code":"ML172","name":"MOBILE LEGENDS 172 Diamonds","brand":"MOBILE LEGENDS","category":"Diamond","price":{"basic":39000},"status":"available","prepost":"prepaid","type":"Umum"},
	 {"code":"TSEL5","name":"Telkomsel 5.000","brand":"TELKOMSEL","category":"Pulsa","price":{"basic":5000},"status":"available","prepost":"prepaid"}]}`
	for range 2 { // sync kedua tidak boleh mengubah apa pun
		if r := e.svc.SyncProducts(ctx, "prepaid", "vipreseller"); !r.OK {
			t.Fatal(r.Message)
		}
		cek("setelah sync", map[string]int64{"ML86": 20000, "ML172": 39500, "TSEL5": 5300})
	}

	// Keluar dan masuk layanan, serta layanan pindah kategori.
	sosmed := fmt.Sprintf("/api/admin/services/%d", s.sosmed.ID)
	c.Post(fmt.Sprintf("/admin/services/%d/products/remove", s.sosmed.ID), arvestest.Form{"product_id": fmt.Sprint(s.follower.ID)})
	cek("keluar layanan", map[string]int64{"IGF1": 11})
	c.Post(fmt.Sprintf("/admin/services/%d/products", s.sosmed.ID), arvestest.Form{"product_id": fmt.Sprint(s.follower.ID)})
	cek("masuk layanan", map[string]int64{"IGF1": 510})
	c.JSON("PUT", sosmed, map[string]any{"category_id": s.pln.ID}).AssertOK()
	cek("pindah ke PLN", map[string]int64{"IGF1": 10}) // 10 + 3% dibulatkan

	// API: nama terbaca, dan mengubahnya tidak merusak kunci aturan.
	key := toko.StoreKey(s.cat.ID)
	m := rule(key)
	c.Get("/api/admin/margins").AssertOK().AssertSee(`"Toko: Games"`, `"Toko: PLN"`)
	c.JSON("PUT", fmt.Sprintf("/api/admin/margins/%d", m.ID), map[string]any{"category": "Toko: Games", "margin_type": "flat", "nominal_margin": 700}).AssertOK()
	if got := rule(key); got.NominalMargin != 700 {
		t.Fatalf("aturan toko = %+v", got)
	}
	cek("ubah lewat API", map[string]int64{"ML86": 20200})
	c.Get(fmt.Sprintf("/admin/margin/%d/edit", m.ID)).AssertOK().AssertSee("Edit Margin kategori Games")

	// Hapus semua aturan kosong sekali tekan; "*" dan yang berisi tetap ada.
	c.Post("/admin/margin/delete-empty", arvestest.Form{"provider": "vipreseller"}).AssertRedirect("/admin/margin")
	if n, _ := database.For[models.ProductMargin](db).Where("category", "Diamond").Count(ctx); n != 0 {
		t.Fatal("aturan kosong masih ada")
	}
	if n, _ := database.For[models.ProductMargin](db).Count(ctx); n != 4 {
		t.Fatalf("sisa aturan = %d", n)
	}
	c.Get("/admin/margin").AssertDontSee("aturan kosong (Rp 0)")

	// Hapus aturan toko: kembali ke "*".
	c.Post(fmt.Sprintf("/admin/margin/%d/delete", m.ID), nil).AssertRedirect("/admin/margin")
	cek("aturan Games dihapus", map[string]int64{"ML86": 20670})
}
