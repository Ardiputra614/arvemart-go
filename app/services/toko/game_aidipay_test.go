package toko

import "testing"

func TestGameDariNama(t *testing.T) {
	for name, want := range map[string]string{
		"MLBB 5 DIAMONDS":                 "Mobile Legends",
		"MLBB 257 (234 + 23) DIAMONDS":    "Mobile Legends",
		"MOBILE LEGEND 85 DIAMOND":        "Mobile Legends",
		"Mobile Legends Adventure 60":     "Mobile Legends Adventure",
		"FF 100 Diamond":                  "Free Fire",
		"FREE FIRE 5":                     "Free Fire",
		"PUBG MOBILE 60 UC":               "PUBG Mobile",
		"PUBG NEW STATE 100 NC":           "",
		"Valorant 125 Points":             "Valorant",
		"MLBB MALAYSIA 14 DIAMONDS":       "",
		"ROBLOX GIFT CARD 100":            "",
		"Voucher Google Play 50.000":      "",
		"Telkomsel GamesMax MobileLegend": "",
		"Mlbbx 5":                         "",
		"Steam Wallet IDR 45000":          "",
	} {
		got, ok := gameDariNama(name)
		if got != want || ok != (want != "") {
			t.Errorf("%q: %q, mau %q", name, got, want)
		}
		if ok {
			if _, known := findGame(got); !known {
				t.Errorf("%q: brand %q tidak ada di daftar game", name, got)
			}
		}
	}
}
