package toko

import (
	"testing"

	"arvemart-go/app/models"
)

func TestJoinAndSplitCustomerNo(t *testing.T) {
	for _, c := range []struct{ typ, f1, f2, want string }{
		{SyncGameFeature, "1234 5678", "2685", "12345678 (2685)"},
		{SyncGameFeature, "12345678", "(2685)", "12345678 (2685)"},
		{SyncGameFeature, "12345678", "", "12345678"},
		{SyncPrepaid, "12345678", "2685", "123456782685"},
		{SyncPrepaid, "0812 345", "", "0812345"},
	} {
		if got := JoinCustomerNo(c.typ, c.f1, c.f2); got != c.want {
			t.Errorf("Join(%s, %q, %q) = %q, mau %q", c.typ, c.f1, c.f2, got, c.want)
		}
	}
	for _, c := range []struct{ typ, in, no, zone string }{
		{SyncGameFeature, "12345678 (2685)", "12345678", "2685"},
		{SyncGameFeature, "12345678(2685)", "12345678", "2685"},
		{SyncGameFeature, "123|456", "123", "456"},
		{SyncGameFeature, "800012345", "800012345", ""},
		{SyncPrepaid, "12345678 (2685)", "12345678 (2685)", ""},
	} {
		no, zone := SplitZone(c.typ, c.in)
		if no != c.no || zone != c.zone {
			t.Errorf("Split(%s, %q) = %q %q, mau %q %q", c.typ, c.in, no, zone, c.no, c.zone)
		}
	}
}

func TestFindGameAndServiceName(t *testing.T) {
	for name, want := range map[string]string{"Mobile Legends A": "Mobile Legends", "MOBILE LEGENDS": "Mobile Legends",
		"Mobile Legends B": "Mobile Legends", "GENSHIN IMPACT": "Genshin Impact", "Free Fire": "Free Fire", "TELKOMSEL": "Telkomsel"} {
		if got := serviceName(models.Product{Brand: name}); got != want {
			t.Errorf("serviceName(%q) = %q, mau %q", name, got, want)
		}
	}
	if g, ok := findGame("Mobile Legends Adventure"); !ok || g.field2 != "Server ID" {
		t.Errorf("ML Adventure = %+v %v", g, ok)
	}
	if _, ok := findGame("Mobile Legendsx"); ok {
		t.Error("nama yang hanya mirip tidak boleh cocok")
	}
}

func TestKindAndCategoryForOperators(t *testing.T) {
	p := func(cat, brand, name, typ string) models.Product {
		return models.Product{Category: cat, Brand: brand, ProductName: name, ProductType: typ, Type: "Umum"}
	}
	for _, c := range []struct {
		products []models.Product
		kind     string
		category string
	}{
		{[]models.Product{p("Umum", "TELKOMSEL", "Telkomsel 5.000", SyncPrepaid)}, "pulsa", "Pulsa"},
		{[]models.Product{p("Umum", "BY.U", "by.U 10.000", SyncPrepaid)}, "pulsa", "Pulsa"},
		{[]models.Product{p("Umum", "TRI", "Tri Data 2GB", SyncPrepaid)}, "data", "Paket Data"},
		{[]models.Product{p("Umum", "AXIS", "Axis 5.000", SyncPrepaid), p("Umum", "AXIS", "Axis Data 1GB", SyncPrepaid)}, "pulsa", "Pulsa"},
		{[]models.Product{p("Umum", "DANA", "DANA 10.000", SyncPrepaid)}, "emoney", "E-Money"},
		{[]models.Product{p("Umum", "MOBILE LEGENDS", "86 Diamonds", SyncPrepaid)}, "games", "Games"},
		{[]models.Product{p("Genshin Impact", "Genshin Impact", "60 Genesis", SyncGameFeature)}, "games", "Games"},
		{[]models.Product{p("Umum", "PLN", "Token 20.000", SyncPrepaid)}, "pln", "PLN"},
		{[]models.Product{p("Voucher", "NETFLIX", "Netflix 1 Bulan", SyncPrepaid)}, "lain", "Voucher"},
		{[]models.Product{p("Umum", "ACME", "Barang", SyncPrepaid)}, "lain", "Lainnya"},
	} {
		if got := productKind(c.products); got != c.kind {
			t.Errorf("%s: kind %q, mau %q", c.products[0].ProductName, got, c.kind)
		}
		if got := categoryNames(c.products)[0]; got != c.category {
			t.Errorf("%s: kategori %q, mau %q", c.products[0].ProductName, got, c.category)
		}
	}
}

func TestDefaultsForGames(t *testing.T) {
	ml := defaultsFor("Mobile Legends", []models.Product{{Brand: "Mobile Legends A", ProductType: SyncGameFeature}})
	if ml.format != "dua_input" || ml.field1 != "User ID" || ml.field2 == nil || *ml.field2 != "Zone ID" || ml.description == "" || ml.howTo == "" || ml.notes == "" {
		t.Fatalf("ML = %+v", ml)
	}
	ff := defaultsFor("Free Fire", []models.Product{{Brand: "Free Fire", ProductType: SyncGameFeature}})
	if ff.format != "satu_input" || ff.field2 != nil || ff.field1 != "Player ID" {
		t.Fatalf("FF = %+v", ff)
	}
	// Game yang tidak dikenal tapi keterangan katalognya meminta server.
	desc := "Masukkan ID dan Server ID"
	x := defaultsFor("Game Baru", []models.Product{{Brand: "Game Baru", ProductType: SyncGameFeature, Description: &desc}})
	if x.format != "dua_input" || *x.field2 != "Server ID" {
		t.Fatalf("game baru = %+v", x)
	}
}
