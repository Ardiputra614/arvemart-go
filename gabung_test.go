package main

import (
	"context"
	"fmt"
	"testing"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// Layanan game yang hanya beda wilayah digabung menjadi satu, lalu bisa
// dipisahkan lagi; produk, link lama dan ulasan tidak hilang.
func TestMergeRegionServices(t *testing.T) {
	e := setupToko(t)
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
	mk := func(name, slug, field1, category string) (models.Service, models.Product) {
		v := models.Service{Name: name, Slug: slug, CategoryID: s.cat.ID, CustomerNoFormat: "dua_input", Field1Label: field1,
			Field1Placeholder: "x", Field2Label: ptr("Zone ID"), IsActive: true}
		must(database.For[models.Service](db).Create(ctx, &v))
		p := s.diamond
		p.ID, p.ProductName, p.Slug, p.BuyerSKUCode, p.Category = 0, "Nominal "+slug, slug, "SKU-"+slug, category
		must(database.For[models.Product](db).Create(ctx, &p))
		return v, p
	}
	global, gp := mk("Mobile Legends (GLOBAL)", "mobile-legends-global", "User ID", "Mobile Legends (GLOBAL)")
	// Dilewati: isian akun beda, dan kategori produk tidak menyebut wilayah.
	mk("Genshin Impact (Global)", "genshin-global", "UID", "Genshin Impact (Global)")
	mk("Genshin Impact (Indonesia)", "genshin-indonesia", "User ID", "Genshin Impact (Indonesia)")
	mk("Free Fire", "free-fire", "Player ID", "Free Fire")
	mk("Free Fire (Europe)", "free-fire-europe", "Player ID", "Games")

	must(database.For[models.ServiceReview](db).Create(ctx, &models.ServiceReview{ServiceID: global.ID, TransactionID: 1, Name: "Budi", Rating: 5, Comment: "mantap global"}))

	find := func(sku string) models.Product {
		p, err := database.For[models.Product](db).Where("buyer_sku_code", sku).First(ctx)
		must(err)
		return p
	}
	svc := func(slug string) (models.Service, error) {
		return database.For[models.Service](db).Where("slug", slug).First(ctx)
	}
	c.Get("/admin/services").AssertSee("Gabungkan layanan sejenis (1)", "Mobile Legends (GLOBAL) menjadi Mobile Legends")
	c.Post("/admin/services/merge", nil).AssertRedirect("/admin/services")
	c.Get("/admin/services").AssertSee("1 layanan digabung", "/unmerge", "isian akunnya berbeda", "tidak menyebut wilayah").
		AssertDontSee("Gabungkan layanan sejenis")

	if _, err := svc("mobile-legends-global"); !database.IsNotFound(err) {
		t.Fatalf("layanan asal masih ada: %v", err)
	}
	if p := find(gp.BuyerSKUCode); p.Slug != "mobile-legends" || p.SellingPrice != gp.SellingPrice || p.Category != gp.Category {
		t.Fatalf("produk = %+v", p)
	}
	for _, slug := range []string{"genshin-global", "genshin-indonesia", "free-fire", "free-fire-europe"} {
		_, err := svc(slug)
		must(err)
	}
	// Produk baru hasil sinkron di layanan tujuan.
	fresh := s.diamond
	fresh.ID, fresh.ProductName, fresh.BuyerSKUCode, fresh.Category = 0, "Nominal baru", "BARU", gp.Category
	must(database.For[models.Product](db).Create(ctx, &fresh))

	e.c.Get("/mobile-legends").AssertSee("Region Global", "Nominal mobile-legends-global", "86 Diamonds", "mantap global")
	res := e.c.Get("/mobile-legends-global").AssertStatus(302)
	if loc := res.Header.Get("Location"); loc != "/mobile-legends" {
		t.Fatalf("link lama ke %q", loc)
	}

	target, err := svc("mobile-legends")
	must(err)
	c.Post(fmt.Sprintf("/admin/services/%d/unmerge", target.ID), nil).AssertRedirect("/admin/services")
	back, err := svc("mobile-legends-global")
	must(err)
	if back.ID != global.ID || back.Name != global.Name {
		t.Fatalf("asal = %+v", back)
	}
	for _, sku := range []string{gp.BuyerSKUCode, "BARU"} {
		if p := find(sku); p.Slug != "mobile-legends-global" {
			t.Fatalf("%s slug = %q", sku, p.Slug)
		}
	}
	if p := find("ML86"); p.Slug != "mobile-legends" {
		t.Fatalf("produk tujuan ikut pindah: %q", p.Slug)
	}
	arvestest.New(t, routesHandler(e.app)).Get("/mobile-legends-global").AssertOK().AssertSee("mantap global")
	c.Get("/admin/services").AssertSee("Gabungkan layanan sejenis (1)").AssertDontSee("/unmerge")
}
