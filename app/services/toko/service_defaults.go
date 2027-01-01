package toko

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// gameSpec adalah isian nomor tujuan sebuah game. field2 kosong berarti
// satu input. name dipakai sebagai nama layanan (varian katalog seperti
// "Mobile Legends A" disatukan).
type gameSpec struct {
	slug, name    string
	field1, hint1 string
	field2, hint2 string
	notes         string
}

// games adalah game yang dikenal. Yang lebih panjang ditulis lebih dulu
// supaya "mobile-legends-adventure" tidak terbaca "mobile-legends".
// Zone Mobile Legends ada di contoh order Game Feature VIP (data_zone);
// game server lain mengikuti isian umum toko top up dan belum dicoba ke VIP.
var games = []gameSpec{
	{slug: "mobile-legends-adventure", name: "Mobile Legends Adventure", field1: "User ID", hint1: "Masukkan User ID", field2: "Server ID", hint2: "Masukkan Server ID"},
	{slug: "mobile-legends", name: "Mobile Legends", field1: "User ID", hint1: "Masukkan User ID", field2: "Zone ID", hint2: "Masukkan Zone ID",
		notes: "User ID dan Zone ID ada di profil game. Contoh 12345678 (1234): User ID 12345678, Zone ID 1234."},
	{slug: "magic-chess", field1: "User ID", hint1: "Masukkan User ID", field2: "Zone ID", hint2: "Masukkan Zone ID"},
	{slug: "genshin-impact", name: "Genshin Impact", field1: "UID", hint1: "Masukkan UID", field2: "Server", hint2: "Contoh: Asia"},
	{slug: "honkai-star-rail", name: "Honkai Star Rail", field1: "UID", hint1: "Masukkan UID", field2: "Server", hint2: "Contoh: Asia"},
	{slug: "zenless-zone-zero", name: "Zenless Zone Zero", field1: "UID", hint1: "Masukkan UID", field2: "Server", hint2: "Contoh: Asia"},
	{slug: "ragnarok", field1: "User ID", hint1: "Masukkan User ID", field2: "Server", hint2: "Masukkan nama server"},
	{slug: "lifeafter", name: "LifeAfter", field1: "User ID", hint1: "Masukkan User ID", field2: "Server", hint2: "Masukkan nama server"},
	{slug: "life-after", name: "LifeAfter", field1: "User ID", hint1: "Masukkan User ID", field2: "Server", hint2: "Masukkan nama server"},
	{slug: "tower-of-fantasy", name: "Tower of Fantasy", field1: "User ID", hint1: "Masukkan User ID", field2: "Server", hint2: "Masukkan nama server"},
	{slug: "free-fire", field1: "Player ID", hint1: "Masukkan Player ID"},
	{slug: "pubg-mobile", field1: "Player ID", hint1: "Masukkan Player ID"},
	{slug: "pubg", field1: "Player ID", hint1: "Masukkan Player ID"},
	{slug: "valorant", field1: "Riot ID", hint1: "Contoh: nama#1234"},
	{slug: "call-of-duty", field1: "Player ID", hint1: "Masukkan Player ID"},
	{slug: "honor-of-kings", field1: "Player ID", hint1: "Masukkan Player ID"},
	{slug: "arena-of-valor", field1: "Player ID", hint1: "Masukkan Player ID"},
	{slug: "higgs-domino", field1: "User ID", hint1: "Masukkan User ID"},
	{slug: "point-blank", field1: "Zepetto ID", hint1: "Masukkan Zepetto ID"},
	{slug: "fc-mobile", field1: "User ID", hint1: "Masukkan User ID"},
	{slug: "ea-sports-fc-mobile", field1: "User ID", hint1: "Masukkan User ID"},
	{slug: "stumble-guys", field1: "User ID", hint1: "Masukkan User ID"},
	{slug: "sausage-man", field1: "User ID", hint1: "Masukkan User ID"},
	{slug: "super-sus", field1: "User ID", hint1: "Masukkan User ID"},
	{slug: "eggy-party", field1: "User ID", hint1: "Masukkan User ID"},
	{slug: "blood-strike", field1: "User ID", hint1: "Masukkan User ID"},
	{slug: "delta-force", field1: "User ID", hint1: "Masukkan User ID"},
	{slug: "roblox", field1: "Username", hint1: "Masukkan username Roblox"},
}

// findGame mencari game dari nama brand atau layanan. Varian katalog yang
// hanya beda satu huruf atau angka di belakang ("Mobile Legends A") ikut
// cocok; nama lain hanya cocok bila diawali slug game.
func findGame(name string) (gameSpec, bool) {
	slug := Slug(name)
	for _, g := range games {
		rest, ok := strings.CutPrefix(slug, g.slug)
		if !ok || rest != "" && rest[0] != '-' {
			continue
		}
		if g.name != "" && rest != "" && len(rest) > 2 {
			// "Mobile Legends Bang Bang" tetap game ini, tapi namanya
			// tidak diganti; hanya varian satu karakter yang disatukan.
			g.name = ""
		}
		return g, true
	}
	return gameSpec{}, false
}

// generic: nama kategori atau brand yang tidak berarti apa-apa.
func generic(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "-", "umum", "lainnya", "lain-lain", "lain lain", "lain", "other", "others":
		return true
	}
	return false
}

// Brand operator seluler dan dompet digital (dibandingkan per kata slug).
var (
	operators = []string{"telkomsel", "simpati", "kartu-as", "loop", "by-u", "byu", "indosat", "im3", "ooredoo", "mentari",
		"xl", "axis", "tri", "three", "smartfren"}
	wallets = []string{"dana", "ovo", "gopay", "go-pay", "shopeepay", "shopee-pay", "linkaja", "link-aja", "isaku", "i-saku",
		"sakuku", "doku", "astrapay", "astra-pay", "gojek", "grab", "maxim", "e-money", "emoney", "money", "e-wallet", "ewallet", "wallet", "saldo",
		"brizzi", "flazz", "e-toll", "tapcash"}
	gameWords = []string{"game", "games", "diamond", "diamonds", "uc", "voucher-game", "garena", "steam", "razer", "unipin"}
	dataWords = []string{"data", "internet", "kuota", "paket"}
)

// hasWord: salah satu kata (bisa berupa beberapa kata, "kartu-as") ada di
// slug teks, utuh per kata.
func hasWord(text string, words []string) bool {
	s := "-" + Slug(text) + "-"
	return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(s, "-"+w+"-") })
}

// productKind menebak jenis layanan dari produknya: sosmed, games, pln,
// pulsa, data, emoney atau lain. Brand operator seluler dikenali walau
// kategori katalognya "Umum".
func productKind(products []models.Product) string {
	count := map[string]int{}
	for _, p := range products {
		count[kindOf(p)]++
	}
	for _, k := range []string{"sosmed", "games", "pln"} {
		if count[k] > 0 {
			return k
		}
	}
	if count["pulsa"]+count["data"] > 0 {
		if count["pulsa"] == 0 {
			return "data"
		}
		return "pulsa"
	}
	if count["emoney"] > 0 {
		return "emoney"
	}
	return "lain"
}

func kindOf(p models.Product) string {
	switch p.ProductType {
	case SyncSocialMedia:
		return "sosmed"
	case SyncGameFeature:
		return "games"
	}
	label := p.Category + " " + p.Brand + " " + p.Type
	all := label + " " + p.ProductName
	switch {
	case hasWord(all, []string{"pln", "token-listrik"}):
		return "pln"
	case hasWord(p.Brand, operators) || hasWord(label, []string{"pulsa"}):
		if hasWord(label, dataWords) || hasWord(p.ProductName, dataWords) {
			return "data"
		}
		return "pulsa"
	case hasWord(label, wallets):
		return "emoney"
	case hasWord(label, gameWords):
		return "games"
	}
	if _, ok := findGame(p.Brand); ok {
		return "games"
	}
	if hasWord(label, dataWords) {
		return "data"
	}
	return "lain"
}

// categoryNames adalah nama kategori toko untuk produk, yang pertama dibuat
// bila tidak ada yang cocok. Nama lain dipakai bila admin sudah punya.
func categoryNames(products []models.Product) []string {
	switch productKind(products) {
	case "sosmed":
		return []string{"Sosial Media", "Sosmed"}
	case "pln":
		return []string{"PLN", "Token PLN", "Listrik"}
	case "games":
		return []string{"Games", "Game", "Top Up Game"}
	case "pulsa":
		return []string{"Pulsa", "Pulsa & Data", "Pulsa dan Data"}
	case "data":
		return []string{"Paket Data", "Data", "Pulsa & Data", "Pulsa dan Data", "Internet"}
	case "emoney":
		return []string{"E-Money", "E-Wallet", "Dompet Digital", "Saldo"}
	}
	count := map[string]int{}
	name := ""
	for _, p := range products {
		c := strings.TrimSpace(p.Category)
		if count[c]++; !generic(c) && count[c] > count[name] {
			name = c
		}
	}
	if name == "" {
		return []string{"Lainnya", "Lain-lain"}
	}
	return []string{tidyName(name)}
}

// serviceDefaults adalah isian dan keterangan dasar layanan baru.
type serviceDefaults struct {
	format                    string
	field1, hint1             string
	field2, hint2             *string
	description, howTo, notes string
}

func defaultsFor(name string, products []models.Product) serviceDefaults {
	d := serviceDefaults{format: "satu_input", field1: "Nomor Tujuan", hint1: "Masukkan nomor tujuan"}
	kind := productKind(products)
	item := "pesanan"
	k, isKhusus := cariKhusus(name, kind)
	if isKhusus {
		kind = "lain"
	}
	switch kind {
	case "sosmed":
		d.field1, d.hint1 = "Link atau Username", "Masukkan link atau username"
	case "pln":
		d.field1, d.hint1 = "Nomor Meter / ID Pelanggan", "Masukkan nomor meter"
		item = "token"
	case "pulsa", "data", "emoney":
		d.field1, d.hint1 = "Nomor HP", "08xxxxxxxxxx"
		item = map[string]string{"pulsa": "pulsa", "data": "paket", "emoney": "saldo"}[kind]
		if kind != "emoney" && len(products) > 0 && !slices.ContainsFunc(products, func(p models.Product) bool { return !operatorLuar(p) }) {
			d.hint1 = "Nomor HP negara tujuan"
		}
	case "games":
		d.field1, d.hint1 = "User ID", "Masukkan User ID"
		item = "item"
		g, ok := findGame(name)
		if !ok {
			for _, p := range products {
				if g, ok = findGame(p.Brand); ok {
					break
				}
			}
		}
		if ok {
			d.field1, d.hint1 = g.field1, g.hint1
			if g.field2 != "" {
				f2, h2 := g.field2, g.hint2
				d.format, d.field2, d.hint2 = "dua_input", &f2, &h2
			}
			if g.notes != "" {
				d.notes = g.notes + " "
			}
		} else if zoneHint(products) {
			f2, h2 := "Server ID", "Masukkan Server ID"
			d.format, d.field2, d.hint2 = "dua_input", &f2, &h2
		}
	}
	if isKhusus {
		d.field1, d.hint1, item = k.field1, k.hint1, k.item
	}
	account := d.field1
	if d.field2 != nil {
		account += " dan " + *d.field2
	}
	switch kind {
	case "games":
		d.description = fmt.Sprintf("Top up %s mudah dan cepat. Masukkan %s, pilih nominal, lalu bayar. Pesanan diproses otomatis setelah pembayaran berhasil.", name, account)
		d.notes += fmt.Sprintf("Pastikan %s benar. Top up yang sudah dikirim ke ID yang salah tidak bisa dibatalkan.", account)
	case "pulsa", "data":
		d.description = fmt.Sprintf("Isi %s %s mudah dan cepat. Pesanan diproses otomatis setelah pembayaran berhasil.", map[string]string{"pulsa": "pulsa", "data": "paket data"}[kind], name)
		d.notes = "Pastikan nomor HP benar dan aktif. Pengisian ke nomor yang salah tidak bisa dibatalkan."
	case "emoney":
		d.description = fmt.Sprintf("Isi saldo %s mudah dan cepat. Pesanan diproses otomatis setelah pembayaran berhasil.", name)
		d.notes = "Pastikan nomor akun benar dan sudah terdaftar. Saldo yang terkirim ke nomor yang salah tidak bisa dibatalkan."
	case "pln":
		d.description = fmt.Sprintf("Beli %s mudah dan cepat. Nama pelanggan dicek dulu sebelum bayar, token muncul di riwayat pesanan setelah pembayaran berhasil.", name)
		d.notes = "Pastikan nomor meter sesuai dengan nama pelanggan yang tampil sebelum membayar."
	case "sosmed":
		d.description = fmt.Sprintf("Tambah %s untuk akunmu. Pesanan diproses otomatis setelah pembayaran berhasil.", name)
		d.notes = "Pastikan akun tidak dikunci (private) dan link atau username benar selama pesanan diproses."
	default:
		d.description = fmt.Sprintf("Beli %s mudah dan cepat. Pesanan diproses otomatis setelah pembayaran berhasil.", name)
		d.notes = fmt.Sprintf("Pastikan %s benar sebelum membayar.", strings.ToLower(d.field1))
	}
	d.howTo = fmt.Sprintf("1. Masukkan %s.\n2. Pilih produk yang diinginkan.\n3. Isi nama dan nomor WhatsApp.\n4. Pilih metode pembayaran, lalu bayar.\n5. %s diproses otomatis setelah pembayaran berhasil.",
		account, upperFirst(item))
	return d
}

// zoneHint: keterangan produk dari katalog meminta zone atau server.
func zoneHint(products []models.Product) bool {
	return slices.ContainsFunc(products, func(p models.Product) bool {
		return p.Description != nil && hasWord(*p.Description, []string{"zone-id", "zone", "server-id", "id-server"})
	})
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Isian bawaan layanan otomatis versi sebelumnya. Layanan yang isiannya
// masih persis salah satu ini dianggap belum diatur admin.
var oldDefaultInputs = [][2]string{
	{"Nomor Tujuan", "Masukkan nomor tujuan"}, {"User ID", "Masukkan User ID"}, {"Nomor HP", "08xxxxxxxxxx"},
	{"Link atau Username", "Masukkan link atau username"}, {"Nomor Meter / ID Pelanggan", "Masukkan nomor meter"},
}

// TidyResult adalah ringkasan "Rapikan layanan otomatis".
type TidyResult struct {
	Inputs, Texts, Moved int
	Names                []string
}

// TidyServices menerapkan isian dan keterangan dasar ke layanan yang sudah
// ada, hanya pada bagian yang belum diatur admin:
//   - format nomor tujuan, bila masih satu input dengan label dan placeholder
//     bawaan dan tanpa field 2;
//   - deskripsi, cara top up dan catatan, hanya yang masih kosong;
//   - kategori, hanya bila sekarang di kategori umum ("Umum", "Lainnya")
//     atau kategorinya sudah dihapus.
//
// Layanan tanpa produk dilewati. Dipicu tombol admin, tidak otomatis.
func (s *Service) TidyServices(ctx context.Context) (TidyResult, error) {
	var res TidyResult
	live, err := database.For[models.Service](s.DB).OrderBy("id").Get(ctx)
	if err != nil {
		return res, err
	}
	cats, err := database.For[models.Category](s.DB).Get(ctx)
	if err != nil {
		return res, err
	}
	catName := map[int64]string{}
	for _, c := range cats {
		catName[c.ID] = c.Name
	}
	products, err := database.For[models.Product](s.DB).OrderBy("id").Get(ctx)
	if err != nil {
		return res, err
	}
	bySlug := map[string][]models.Product{}
	for _, p := range products {
		bySlug[p.Slug] = append(bySlug[p.Slug], p)
	}
	for _, svc := range live {
		ps := bySlug[svc.Slug]
		if len(ps) == 0 {
			continue
		}
		d := defaultsFor(svc.Name, ps)
		vals := map[string]any{}
		defaultInput := svc.CustomerNoFormat != "dua_input" && deref(svc.Field2Label) == "" &&
			slices.Contains(oldDefaultInputs, [2]string{svc.Field1Label, svc.Field1Placeholder})
		if defaultInput && (d.format != svc.CustomerNoFormat || d.field1 != svc.Field1Label || d.hint1 != svc.Field1Placeholder) {
			vals["customer_no_format"], vals["field1_label"], vals["field1_placeholder"] = d.format, d.field1, d.hint1
			vals["field2_label"], vals["field2_placeholder"] = d.field2, d.hint2
			res.Inputs++
		}
		texts := false
		for col, cur := range map[string]*string{"description": svc.Description, "how_to_topup": svc.HowToTopup, "notes": svc.Notes} {
			// Layanan khusus yang labelnya baru diganti: teks otomatis lama
			// (misalnya "Masukkan User ID") ikut ditulis ulang.
			_, ganti := cariKhusus(svc.Name, productKind(ps))
			_, berubah := vals["field1_label"]
			if t := strings.TrimSpace(deref(cur)); t == "" || ganti && berubah && teksOtomatis(col, t) {
				vals[col] = map[string]string{"description": d.description, "how_to_topup": d.howTo, "notes": d.notes}[col]
				texts = true
			}
		}
		if texts {
			res.Texts++
		}
		if name, ok := catName[svc.CategoryID]; !ok || generic(name) {
			names := categoryNames(ps)
			if !generic(names[0]) {
				id, err := s.categoryFor(ctx, &cats, ps)
				if err != nil {
					return res, err
				}
				if id != svc.CategoryID {
					vals["category_id"] = id
					res.Moved++
				}
			}
		}
		if len(vals) == 0 {
			continue
		}
		if _, err := database.For[models.Service](s.DB).Where("id", svc.ID).Update(ctx, vals); err != nil {
			return res, err
		}
		res.Names = append(res.Names, svc.Name)
	}
	return res, nil
}

// SamakanKategori menyamakan kategori produk VIP dan AidiPay untuk barang
// sejenis (pulsa, data, PLN, e-wallet, game), karena keduanya menamainya beda
// ("Umum" dan "E-Money"): tab di halaman layanan menunjukkan jenis barang,
// bukan providernya. ps tidak diubah; yang dikembalikan salinannya.
func SamakanKategori(ps []models.Product) []models.Product {
	umum := func(c string) bool { c = strings.TrimSpace(c); return c == "" || strings.EqualFold(c, "Umum") }
	type isi struct {
		khusus              []string // kategori VIP selain "Umum"
		umum, aidipay, nama string
	}
	jenis := map[string]*isi{}
	for _, p := range ps {
		k := kindOf(p)
		if k == "lain" || k == "sosmed" {
			continue
		}
		g := jenis[k]
		if g == nil {
			g = &isi{}
			jenis[k] = g
		}
		switch {
		case p.Provider == ProviderAidiPay:
			g.aidipay = p.Category
		case umum(p.Category):
			g.umum = "Umum"
		case !slices.ContainsFunc(g.khusus, func(c string) bool { return strings.EqualFold(c, p.Category) }):
			g.khusus = append(g.khusus, p.Category)
		}
	}
	for _, g := range jenis {
		switch {
		case g.aidipay == "" || g.umum == "" && len(g.khusus) == 0: // satu provider saja
		case len(g.khusus) == 1:
			g.nama = g.khusus[0]
		case len(g.khusus) > 1: // tidak jelas cocoknya yang mana
		case len(jenis) == 1:
			g.nama = g.umum // satu jenis saja: tanpa tab, seperti biasa
		default:
			g.nama = g.aidipay
		}
	}
	out := slices.Clone(ps)
	for i, p := range out {
		if g := jenis[kindOf(p)]; g != nil && g.nama != "" && (p.Provider == ProviderAidiPay || umum(p.Category)) {
			out[i].Category = g.nama
		}
	}
	return out
}
