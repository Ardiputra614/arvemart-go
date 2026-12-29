package controllers

import "testing"

func TestFilterPriceList(t *testing.T) {
	cards := []PriceCard{
		{Name: "Mobile Legends", Category: "Games", Rows: []PriceRow{{Name: "5 Diamonds"}, {Name: "86 Diamonds"}}},
		{Name: "Token PLN", Category: "PLN", Rows: []PriceRow{{Name: "Token 20.000"}}},
	}
	out, found := filterPriceList(cards, "legends 86")
	if !found || out[0].Hidden || !out[0].Open || len(out[0].Rows) != 1 || out[0].Rows[0].Name != "86 Diamonds" || !out[1].Hidden || out[1].Open {
		t.Fatalf("legends 86 = %+v", out)
	}
	if cards[0].Open || len(cards[0].Rows) != 2 {
		t.Fatal("daftar di cache ikut berubah")
	}
	out, _ = filterPriceList(cards, "PLN")
	if !out[0].Hidden || out[1].Hidden || len(out[1].Rows) != 1 {
		t.Fatalf("PLN = %+v", out)
	}
	if _, found = filterPriceList(cards, "zzz"); found {
		t.Fatal("zzz tidak boleh cocok")
	}
}

func TestFilterPriceListJatah(t *testing.T) {
	rows := make([]PriceRow, jatahBaris)
	for i := range rows {
		rows[i].Name = "Paket"
	}
	out, _ := filterPriceList([]PriceCard{{Name: "A", Rows: rows}, {Name: "B", Rows: rows}}, "paket")
	if !out[0].Open || out[1].Open || out[1].Hidden {
		t.Fatalf("jatah: %v %v %v", out[0].Open, out[1].Open, out[1].Hidden)
	}
}

func TestSuggestPrices(t *testing.T) {
	cards := []PriceCard{
		{Name: "Voucher Telkomsel", Slug: "voucher", Category: "Voucher", Rows: []PriceRow{{Name: "Voucher 10"}}},
		{Name: "Telkomsel", Slug: "telkomsel", Category: "Pulsa", Rows: []PriceRow{{Name: "Telkomsel 5.000"}, {Name: "Telkomsel 10.000", Price: 11000}}},
		{Name: "XL", Slug: "xl", Category: "Pulsa", Rows: []PriceRow{{Name: "XL 10.000"}}},
	}
	got := suggestPrices(cards, "telkom", 8)
	if len(got) != 2 || got[0].Slug != "telkomsel" || got[1].Slug != "voucher" || got[0].Product != "" {
		t.Fatalf("telkom = %+v", got)
	}
	got = suggestPrices(cards, "telkomsel 10.000", 8)
	if len(got) != 1 || got[0].Product != "Telkomsel 10.000" || got[0].Price != 11000 {
		t.Fatalf("produk = %+v", got)
	}
	if got = suggestPrices(cards, "10", 2); len(got) != 2 {
		t.Fatalf("batas = %+v", got)
	}
	if suggestPrices(cards, "  ", 8) != nil || len(suggestPrices(cards, "zzz", 8)) != 0 {
		t.Fatal("q kosong atau tidak cocok harus tanpa saran")
	}
}
