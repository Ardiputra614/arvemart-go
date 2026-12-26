package toko

import "testing"

func TestProductNote(t *testing.T) {
	for in, want := range map[string]string{
		"Masa aktif 30 hari":            "Masa aktif 30 hari",
		"<p>Kuota 1GB<br/>24 jam</p>":   "Kuota 1GB\n24 jam",
		"Baris satu\r\n\r\nBaris  dua":  "Baris satu\nBaris dua",
		"Data &amp; Telepon":            "Data & Telepon",
		"-":                             "",
		"  ":                            "",
		"Telkomsel 10.000":              "",
		"Stok dari VIP Reseller, cepat": "",
	} {
		if got := ProductNote(&in, "Telkomsel 10.000"); got != want {
			t.Errorf("ProductNote(%q) = %q, mau %q", in, got, want)
		}
	}
	if got := ProductNote(nil, "x"); got != "" {
		t.Errorf("nil = %q", got)
	}
}

func TestNormalisasiWA(t *testing.T) {
	for _, c := range []struct{ kode, in, want string }{
		{"62", "081234567890", "6281234567890"},
		{"62", "81234567890", "6281234567890"},
		{"62", "+62 812-3456-7890", "6281234567890"},
		{"62", "6281234567890", "6281234567890"},
		{"62", "+62 0812 3456 7890", "6281234567890"},
		{"", "0062 81234567890", "6281234567890"},
		{"", "081234567890", "6281234567890"},
		{"60", "012-345 6789", "+60123456789"},
		{"60", "60123456789", "+60123456789"},
		{"", "+60123456789", "+60123456789"},
		{"62", "+6591234567", "+6591234567"},
		{"60", "+6281234567890", "6281234567890"},
		{"91", "9123456789", "+919123456789"},
		{"91", "919123456789", "+919123456789"},
		{"62", "12345", ""},
		{"62", "08abc", ""},
		{"abc", "081234567890", ""},
		{"62", "08123456789012345", ""},
	} {
		got, ok := NormalisasiWA(c.kode, c.in)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("NormalisasiWA(%q, %q) = %q %v, mau %q", c.kode, c.in, got, ok, c.want)
		}
	}
}
