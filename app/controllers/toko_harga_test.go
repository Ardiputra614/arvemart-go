package controllers

import "testing"

func TestFilterPriceList(t *testing.T) {
	cards := []PriceCard{
		{Name: "Mobile Legends", Category: "Games", Rows: []PriceRow{{Name: "5 Diamonds"}, {Name: "86 Diamonds"}}},
		{Name: "Token PLN", Category: "PLN", Rows: []PriceRow{{Name: "Token 20.000"}}},
	}
	out, found := filterPriceList(cards, "legends 86")
	if !found || out[0].Hidden || !out[0].Open || !out[0].Rows[0].Hidden || out[0].Rows[1].Hidden || !out[1].Hidden || out[1].Open {
		t.Fatalf("legends 86 = %+v", out)
	}
	if cards[0].Open || cards[0].Rows[0].Hidden {
		t.Fatal("daftar di cache ikut berubah")
	}
	out, _ = filterPriceList(cards, "PLN")
	if !out[0].Hidden || out[1].Hidden || out[1].Rows[0].Hidden {
		t.Fatalf("PLN = %+v", out)
	}
	if _, found = filterPriceList(cards, "zzz"); found {
		t.Fatal("zzz tidak boleh cocok")
	}
}
