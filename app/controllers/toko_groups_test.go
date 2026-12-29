package controllers

import (
	"strconv"
	"strings"
	"testing"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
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

// Pulsa dan kuota yang kategorinya sama dipisah menurut jenis dari provider.
func TestSectionsByType(t *testing.T) {
	g := ProductGroup{Products: []ProductView{
		{Name: "By.U Data 3 GB", Kind: "paket-internet"}, {Name: "By.U 2.000", Kind: "pulsa-reguler"},
		{Name: "By.U SMS", Kind: "paket-sms"}, {Name: "By.U 5.000", Kind: "pulsa-reguler"},
	}}
	var got []string
	for _, s := range g.Sections() {
		got = append(got, s.Title+":"+strconv.Itoa(len(s.Products)))
	}
	if strings.Join(got, ",") != "Pulsa:2,Paket Data:1,Paket Sms:1" {
		t.Fatalf("bagian = %v", got)
	}
	// Game memakai jenis "Umum": tidak dipecah per jenis.
	if s := (ProductGroup{Products: []ProductView{{Name: "5 Diamonds", Kind: "Umum"}, {Name: "10 Diamonds", Kind: "Umum"}}}).Sections(); len(s) != 1 || s[0].Title != "" {
		t.Fatalf("game = %+v", s)
	}
}

// VIP dan AidiPay menamai kategori barang yang sama berbeda: tidak boleh jadi
// tab per provider, tetapi jenis yang memang beda tetap dipisah.
func TestGroupProductsDuaProvider(t *testing.T) {
	p := func(provider, cat, brand, name string) models.Product {
		return models.Product{Provider: provider, ProductType: toko.SyncPrepaid, Category: cat, Brand: brand, Type: "Umum", ProductName: name}
	}
	tabs := func(ps ...models.Product) string {
		var out []string
		for _, g := range groupProducts(toko.SamakanKategori(ps)) {
			out = append(out, g.Name+"="+strconv.Itoa(len(g.Products)))
		}
		return strings.Join(out, ",")
	}
	vip := p("vipreseller", "Umum", "SHOPEE PAY", "SHOPEE PAY 5.000")
	ap := p("aidipay", "E-Money", "SHOPEEPAY", "SALDO SHOPEE PAY 100K")
	input := []models.Product{vip, ap}
	if got := tabs(input...); got != "UMUM=2" {
		t.Errorf("e-wallet: %s", got)
	}
	if input[1].Category != "E-Money" {
		t.Error("daftar asal tidak boleh diubah")
	}
	if got := tabs(p("vipreseller", "E-Wallet", "DANA", "DANA 5.000"), p("aidipay", "E-Money", "DANA", "SALDO DANA 10K")); got != "E-WALLET=2" {
		t.Errorf("kategori VIP khusus: %s", got)
	}
	got := tabs(p("vipreseller", "Umum", "TELKOMSEL", "Telkomsel 5.000"), p("aidipay", "Pulsa", "TELKOMSEL", "Telkomsel Pulsa 10.000"),
		p("vipreseller", "Umum", "TELKOMSEL", "Telkomsel Data 1GB"), p("aidipay", "Data", "TELKOMSEL", "Telkomsel Data 2GB"))
	if got != "PULSA=2,DATA=2" {
		t.Errorf("pulsa dan data tetap terpisah: %s", got)
	}
	if got := tabs(p("aidipay", "E-Money", "OVO", "SALDO OVO 10K")); got != "E-MONEY=1" {
		t.Errorf("satu provider tidak diubah: %s", got)
	}
}
