package toko

import "strings"

// kodeRancu adalah kode negara yang nomor lokalnya bisa berawalan sama, jadi
// hanya dibuang bila nomornya terlalu panjang untuk nomor lokal.
var kodeRancu = map[string]bool{"7": true, "39": true, "55": true, "91": true}

// NormalisasiWA menyusun nomor WhatsApp dari kode negara dan isian pembeli.
// Angka 0 di depan dan kode negara yang diketik ulang dibuang. Nomor Indonesia
// ditulis 62812..., nomor negara lain +60...; ok false bila tidak masuk akal.
func NormalisasiWA(kode, nomor string) (string, bool) {
	nomor = strings.TrimSpace(nomor)
	plus := strings.HasPrefix(nomor, "+")
	var b strings.Builder
	for _, r := range nomor {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case !strings.ContainsRune("+ -.()", r):
			return "", false
		}
	}
	d := b.String()
	if !plus && strings.HasPrefix(d, "00") {
		plus, d = true, d[2:]
	}
	kode = strings.TrimPrefix(strings.TrimSpace(kode), "+")
	if kode == "" {
		kode = "62"
	}
	if len(kode) > 4 || strings.Trim(kode, "0123456789") != "" || kode[0] == '0' {
		return "", false
	}
	if plus && !strings.HasPrefix(d, kode) {
		// Diketik lengkap dengan kode negara lain dari yang dipilih.
		if len(d) < 8 || len(d) > 15 || d[0] == '0' {
			return "", false
		}
		if strings.HasPrefix(d, "62") {
			return d, true
		}
		return "+" + d, true
	}
	lokal := strings.TrimLeft(d, "0")
	if rest, ada := strings.CutPrefix(lokal, kode); ada && len(rest) >= 7 && (plus || !kodeRancu[kode] || len(lokal) > 10) {
		lokal = strings.TrimLeft(rest, "0")
	}
	n := len(kode) + len(lokal)
	if len(lokal) < 6 || n < 8 || n > 15 {
		return "", false
	}
	if kode == "62" {
		return kode + lokal, true
	}
	return "+" + kode + lokal, true
}
