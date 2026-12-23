package main

import (
	"context"
	"fmt"
	"testing"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// Layanan dulu, lalu produk dimasukkan ke dalamnya: halaman toko yang tadinya
// kosong terisi, dan bisa dikeluarkan lagi.
func TestAdminPutsProductsIntoService(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	c, _ := adminClient(t, e)
	ctx := context.Background()

	lone := models.Product{ProductName: "Free Fire 70 Diamonds", Slug: "free-fire-70-diamonds", Category: "Free Fire", Brand: "FREE FIRE", Type: "Umum",
		ProductType: "prepaid", SellerName: "VIPayment", BuyerSKUCode: "FF70", Price: 9000, SellingPrice: 10000,
		BuyerProductStatus: true, SellerProductStatus: true, IsActive: true, Stock: "0", MinQuantity: 1, MaxQuantity: 1,
		StartCutOff: "00:00", EndCutOff: "00:00", Provider: "vipreseller", UnlimitedStock: true}
	if err := database.For[models.Product](e.app.DB).Create(ctx, &lone); err != nil {
		t.Fatal(err)
	}

	r := c.Post("/admin/services", arvestest.Form{"name": "Free Fire", "category_id": fmt.Sprint(s.cat.ID), "field1_label": "ID", "field1_placeholder": "ID"})
	svc, err := database.For[models.Service](e.app.DB).Where("slug", "free-fire").First(ctx)
	if err != nil {
		t.Fatalf("layanan tidak dibuat: %v (%d %s)", err, r.Code, r.Body)
	}
	page := fmt.Sprintf("/admin/services/%d/products", svc.ID)
	r.AssertRedirect(page)
	// Tanpa filter, pencarian memakai nama layanan sehingga produk cocok langsung muncul.
	c.Get(page).AssertOK().AssertSee("Free Fire 70 Diamonds", "Belum ada produk").AssertDontSee("86 Diamonds")
	c.Get("/admin/services").AssertSee("Produk (0)")

	slug := func() string {
		p, err := database.For[models.Product](e.app.DB).Find(ctx, lone.ID)
		if err != nil {
			t.Fatal(err)
		}
		return p.Slug
	}
	c.Post(page, arvestest.Form{}).AssertRedirect(page)
	if slug() != "free-fire-70-diamonds" {
		t.Fatal("tanpa pilihan tidak boleh mengubah apa pun")
	}
	c.Post(page, arvestest.Form{"product_id": fmt.Sprint(lone.ID)}).AssertRedirect(page)
	if slug() != "free-fire" {
		t.Fatalf("slug = %q, mau free-fire", slug())
	}
	c.Get("/free-fire").AssertOK().AssertSee("Free Fire 70 Diamonds")

	// Mengeluarkan produk yang bukan anggota tidak mengubah apa pun.
	c.Post(page+"/remove", arvestest.Form{"product_id": fmt.Sprint(s.diamond.ID)}).AssertRedirect(page)
	if p, _ := database.For[models.Product](e.app.DB).Find(ctx, s.diamond.ID); p.Slug != "mobile-legends" {
		t.Fatalf("produk layanan lain berubah: %q", p.Slug)
	}
	c.Post(page+"/remove", arvestest.Form{"product_id": fmt.Sprint(lone.ID)}).AssertRedirect(page)
	if slug() != "free-fire-70-diamonds" {
		t.Fatalf("slug sesudah dikeluarkan = %q", slug())
	}
}

// Nominal baru dari provider ikut layanan yang sudah dipakai produk sejenis,
// kecuali kelompoknya tersebar di lebih dari satu layanan.
func TestSyncNewProductsFollowService(t *testing.T) {
	e := setupToko(t)
	e.seed(t)
	ctx := context.Background()
	e.vip.catalog["/prepaid"] = `{"result":true,"data":[
	 {"code":"ML999","name":"MOBILE LEGENDS 999 Diamonds","brand":"MOBILE LEGENDS","category":"Diamond","type":"Umum","price":{"basic":200000},"status":"available","prepost":"prepaid"},
	 {"code":"AX5","name":"Axis 5.000","brand":"AXIS","category":"Pulsa","price":{"basic":5100},"status":"available","prepost":"prepaid"}]}`
	if r := e.svc.SyncProducts(ctx, "prepaid", ""); !r.OK || r.Data.Inserted != 2 {
		t.Fatalf("sync = %+v", r)
	}
	slugOf := func(sku string) string {
		p, err := database.For[models.Product](e.app.DB).Where("buyer_sku_code", sku).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return p.Slug
	}
	if got := slugOf("ML999"); got != "mobile-legends" {
		t.Fatalf("nominal baru = %q, mau ikut mobile-legends", got)
	}
	if got := slugOf("AX5"); got != "axis-5-000" {
		t.Fatalf("produk tanpa layanan = %q", got)
	}

	// Satu produk sejenis dipindah ke layanan lain: tidak ditebak lagi.
	if _, err := database.For[models.Product](e.app.DB).Where("buyer_sku_code", "ML5").Update(ctx, map[string]any{"slug": "instagram-followers"}); err != nil {
		t.Fatal(err)
	}
	e.vip.catalog["/prepaid"] = `{"result":true,"data":[{"code":"ML1000","name":"ML 1000","brand":"MOBILE LEGENDS","category":"Diamond","type":"Umum","price":{"basic":1},"status":"available","prepost":"prepaid"}]}`
	if r := e.svc.SyncProducts(ctx, "prepaid", ""); !r.OK {
		t.Fatalf("sync = %+v", r)
	}
	if got := slugOf("ML1000"); got != "ml-1000" {
		t.Fatalf("kelompok campuran = %q", got)
	}
}
