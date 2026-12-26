package controllers

import (
	"testing"

	"arvemart-go/app/models"
)

func TestGroupProducts(t *testing.T) {
	p := func(cat string, price int) models.Product {
		return models.Product{Category: cat, SellingPrice: int64(price)}
	}
	// Nama yang hanya beda huruf besar atau spasi menjadi satu tab.
	g := groupProducts([]models.Product{p("Call of Duty Mobile (Indonesia)", 1), p("CALL OF DUTY MOBILE  (Indonesia) ", 2)})
	if len(g) != 1 || len(g[0].Products) != 2 {
		t.Fatalf("kelompok = %+v", g)
	}
	if regionGroups(g) != nil {
		t.Fatal("satu wilayah tidak diberi judul wilayah")
	}
	r := regionGroups(groupProducts([]models.Product{p("PUBG Mobile (Indonesia)", 3), p("PUBG Mobile (Global)", 5), p("PUBG Lite (Indonesia)", 1)}))
	if len(r) != 2 || r[0].Name != "Region Global" || r[1].Name != "Region Indonesia" || r[1].Products[0].Price != 1 || len(r[1].Products) != 2 {
		t.Fatalf("wilayah = %+v", r)
	}
	// Pass dan keanggotaan dipisah dari top up, hanya bila keduanya ada.
	pass := ProductView{Name: "Weekly Diamond Pass"}
	sec := ProductGroup{Products: []ProductView{{Name: "5 Diamonds"}, pass}}.Sections()
	if len(sec) != 2 || sec[0].Title != "Item Spesial" || sec[0].Products[0].Name != pass.Name || sec[1].Title != "Top Up" {
		t.Fatalf("bagian = %+v", sec)
	}
	if sec = (ProductGroup{Products: []ProductView{{Name: "5 Diamonds"}}}).Sections(); len(sec) != 1 || sec[0].Title != "" {
		t.Fatalf("satu jenis = %+v", sec)
	}
	// Kelompok tanpa wilayah memakai namanya sendiri dan tampil dulu.
	r = regionGroups(groupProducts([]models.Product{p("PUBG Mobile (Global)", 1), p("Mobile Legends A", 2), p("Mobile Legends B", 3)}))
	if len(r) != 3 || r[0].Name != "MOBILE LEGENDS A" || r[1].Name != "MOBILE LEGENDS B" || r[2].Name != "Region Global" {
		t.Fatalf("campuran = %+v", r)
	}
	// Tanpa satu pun wilayah tetap tab biasa.
	if regionGroups(groupProducts([]models.Product{p("Mobile Legends A", 1), p("Mobile Legends B", 2)})) != nil {
		t.Fatal("tanpa wilayah dianggap punya wilayah")
	}
}
