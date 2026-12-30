package toko

import (
	"strings"

	"arvemart-go/app/models"
)

// isianKhusus adalah layanan yang nomor tujuannya bukan nomor HP atau ID
// game, dikenali dari namanya. Diperiksa sebelum jenis produk, kecuali untuk
// sosmed dan PLN.
type isianKhusus struct {
	words         []string
	item          string
	field1, hint1 string
}

var khusus = []isianKhusus{
	{words: []string{"tv", "k-vision", "nex-parabola", "transvision", "mnc-vision", "parabola"},
		item: "paket", field1: "ID Pelanggan", hint1: "Masukkan ID pelanggan atau nomor kartu"},
	{words: []string{"netflix", "iqiyi", "bstation", "capcut", "canva", "amazon-prime", "prime-video", "alight-motion", "meitu",
		"vidio", "spotify", "disney", "viu", "wetv", "youtube-premium", "chatgpt", "zoom"},
		item: "akses", field1: "Email atau Nomor WhatsApp", hint1: "Untuk menerima akses akun"},
	{words: []string{"voucher", "gift-card", "google-play", "razer-gold", "steam-wallet", "itunes", "unipin", "psn", "playstation"},
		item: "voucher", field1: "Nomor HP Penerima", hint1: "08xxxxxxxxxx"},
	{words: []string{"brizzi", "flazz", "tapcash", "e-toll", "etoll"},
		item: "saldo", field1: "Nomor Kartu", hint1: "Masukkan nomor kartu"},
}

func cariKhusus(name, kind string) (isianKhusus, bool) {
	// Paket atau voucher data operator tetap memakai nomor HP.
	if kind == "sosmed" || kind == "pln" || hasWord(name, operators) {
		return isianKhusus{}, false
	}
	for _, k := range khusus {
		if hasWord(name, k.words) {
			return k, true
		}
	}
	return isianKhusus{}, false
}

// teksOtomatis: teks masih buatan "Buat otomatis" atau "Rapikan", jadi aman
// ditulis ulang saat label isiannya diganti.
func teksOtomatis(col, cur string) bool {
	if col == "notes" {
		return strings.HasPrefix(cur, "Pastikan ")
	}
	return strings.Contains(cur, "diproses otomatis setelah pembayaran berhasil")
}

// NomorHP menyamakan "+628..." dan "628..." menjadi "08..." untuk pulsa, paket
// data dan e-money. Nomor lain dikembalikan apa adanya.
func NomorHP(p models.Product, no string) string {
	switch kindOf(p) {
	case "pulsa", "data", "emoney":
	default:
		return no
	}
	d := strings.NewReplacer("-", "", ".", "", " ", "").Replace(strings.TrimPrefix(strings.TrimSpace(no), "+"))
	if !strings.HasPrefix(d, "628") || len(d) < 11 || len(d) > 15 || strings.Trim(d, "0123456789") != "" {
		return no
	}
	return "0" + d[2:]
}
