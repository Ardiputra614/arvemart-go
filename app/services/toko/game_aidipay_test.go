package toko

import "testing"

// Contoh nama dan jumlahnya dari database produksi (brand "GAME" dan
// "GAME ONLINE"). Brand kosong berarti ditahan.
var namaAsli = []struct {
	nama   string
	jumlah int
	brand  string
}{
	{"100000 Diamonds", 93, ""}, {"12000 PB Cash", 7, ""},
	{"Ampao Berkah", 1, ""}, {"Ampao Kejutan", 1, ""},
	{"arena of valor 1430 vouchers", 7, "Arena of Valor"},
	{"Battle Pass", 1, ""}, {"Battle Pass (Plus)", 1, ""}, {"Beli hadiah pemula", 1, ""}, {"Dana Pertumbuhan", 1, ""},
	{"FREE FIRE MEMBERSHIP MINGGUAN (60Diamond x 7Hari)", 1, "Free Fire"},
	{"game free fire 150 diamonds", 12, "Free Fire"}, {"GAME FREE FIRE 1000 DIAMONDS", 54, "Free Fire"},
	{"Garena Undawn 1850 RC", 10, "Undawn"}, {"gold100", 6, ""}, {"Growth Fund", 1, ""},
	{"Investment Fund", 1, ""}, {"Investment Fund II", 1, ""},
	{"Kado Diskon Terbatas1", 3, ""}, {"Kado Istimewa 1", 2, ""}, {"Kado Nilai Spesial VIP1", 17, ""},
	{"Kado Perkembangan Dancer1", 9, ""}, {"Karnaval Novice1", 7, ""}, {"Kartu Bulanan Crystal", 1, ""},
	{"Kartu bulanan permanen", 1, ""}, {"Kartu Ganti Nama", 1, ""},
	{"Life After 1650 + 218 Credits", 8, "LifeAfter"}, {"Mango 10000 Diamonds", 4, ""}, {"Member Premium", 1, ""},
	{"Metal Slug 1300 Ruby", 6, "Metal Slug"}, {"MLBB 12 DIAMONDS", 7, "Mobile Legends"},
	{"MOBILE LEGEND 36 DIAMOND", 3, "Mobile Legends"}, {"Monthly Card", 1, ""}, {"Monthly Card (7 days)", 1, ""},
	{"Monthly Card (Premium)", 1, ""}, {"Monthly Epic Pack", 1, ""}, {"Newbie Pack", 1, ""}, {"Pack Imut", 1, ""},
	{"PUBG 325 UC", 1, "PUBG Mobile"}, {"PUBG MOBILE 250 UC", 1, "PUBG Mobile"},
	{"Ragnarok 145 Big Cat Coins", 11, ""}, {"Ragnarok Premium", 1, ""},
	{"Red Carpet Normal", 1, ""}, {"Red Carpet Starlight", 1, ""},
	{"SALDO DRIVER GOJEK 25K", 11, "GOJEK DRIVER"}, {"SALDO GOJEK 100K", 26, "GOJEK"},
	{"SALDO GRAB DRIVER 100K", 5, "GRAB DRIVER"}, {"Saldo Maxim Customer 10.000", 17, "MAXIM"},
	{"SALDO MAXIM DRIVER 100K", 11, "MAXIM DRIVER"}, {"SALDO ETOLL BRIZZI 1000K", 5, "BRIZZI"},
	{"Starlight Member with 4 Diamonds", 2, ""}, {"Topi Pesulap", 1, ""}, {"Valorant 1000 VP", 15, "Valorant"},
	{"VOUCHER GOOGLE PLAY 100K", 5, "Voucher Google Play"}, {"Voucher Roblox 100 Robux", 2, "Voucher Roblox"},
	{"Webpay Gift- Newbie", 1, ""}, {"Webpay Gift- Promotion", 1, ""}, {"Webpay Gift- Special", 1, ""},
	{"ZEPETTO 12.000 PB CASH", 2, "Point Blank"},
}

func TestBrandDariNamaAsli(t *testing.T) {
	mapped, held := 0, 0
	for _, c := range namaAsli {
		got, ok := saldoLainnya(c.nama)
		if !ok {
			got, ok = gameDariNama(c.nama)
		}
		if got != c.brand || ok != (c.brand != "") {
			t.Errorf("%q: %q, mau %q", c.nama, got, c.brand)
		}
		if ok {
			mapped += c.jumlah
		} else {
			held += c.jumlah
		}
	}
	t.Logf("dikenali %d, ditahan %d", mapped, held)
}

func TestGameDariNama(t *testing.T) {
	// Brizzi diisi nomor kartu, voucher diisi nomor HP penerima.
	for name, want := range map[string]string{"Brizzi": "Nomor Kartu", "Voucher Google Play": "Nomor HP Penerima"} {
		if k, ok := cariKhusus(name, "emoney"); !ok || k.field1 != want {
			t.Errorf("isian %s: %q", name, k.field1)
		}
	}
	for name, want := range map[string]string{
		"MLBB 257 (234 + 23) DIAMONDS":    "Mobile Legends",
		"Mobile Legends Adventure 60":     "Mobile Legends Adventure",
		"FF 100 Diamond":                  "Free Fire",
		"PUBG NEW STATE 100 NC":           "",
		"MLBB MALAYSIA 14 DIAMONDS":       "",
		"ROBLOX GIFT CARD 100":            "",
		"Telkomsel GamesMax MobileLegend": "",
		"Mlbbx 5":                         "",
		"Steam Wallet IDR 45000":          "",
		"MLBB Voucher 50":                 "",
	} {
		got, ok := gameDariNama(name)
		if got != want || ok != (want != "") {
			t.Errorf("%q: %q, mau %q", name, got, want)
		}
	}
	for _, name := range []string{"SALDO GOJEK DRIVER 20K", "SALDO SHOPEE PAY DRIVER 20K", "SALDO GOJEK PROMO 20K"} {
		if got, ok := saldoLainnya(name); ok {
			t.Errorf("%q tidak boleh dikenali: %q", name, got)
		}
	}
}
