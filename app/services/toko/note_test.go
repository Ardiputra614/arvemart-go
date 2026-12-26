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
