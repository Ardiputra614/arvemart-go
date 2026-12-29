package toko

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// Pasangan otomatis: produk VIP dan AidiPay yang jelas sama (pulsa, token PLN
// atau saldo e-wallet, operator dan nominal sama) saling menjadi cadangan,
// sehingga AidiPay dipakai lebih dulu (lihat cadangan.go). Sengaja ketat:
// paket data, pulsa transfer, game dan nama yang punya kata lain tidak
// dipasangkan, karena salah pasang berarti pembeli menerima barang lain.
// Pasangan yang diisi admin tidak pernah diubah.

// merek adalah operator dan dompet digital yang barangnya boleh dipasangkan,
// dengan kata-kata yang boleh muncul di nama produknya.
var merek = map[string]string{
	"telkomsel": "telkomsel", "indosat": "indosat ooredoo im3", "xl": "xl axiata", "axis": "axis",
	"tri": "tri three", "smartfren": "smartfren", "byu": "byu by u", "pln": "pln", "dana": "dana", "ovo": "ovo",
	"gopay": "gopay go pay", "shopeepay": "shopeepay shopee pay", "linkaja": "linkaja link aja",
}

// namaLain adalah ejaan lain sebuah merek (sesudah spasi dan tanda dibuang).
var namaLain = map[string]string{
	"indosatooredoo": "indosat", "im3": "indosat", "im3ooredoo": "indosat", "ooredoo": "indosat",
	"xlaxiata": "xl", "three": "tri",
	"plnprabayar": "pln", "tokenpln": "pln", "plntoken": "pln", "tokenlistrik": "pln",
}

// KunciMerek menyamakan ejaan nama merek atau layanan antar provider:
// "Shopee Pay", "SHOPEEPAY" dan "shopee-pay" menjadi "shopeepay".
func KunciMerek(name string) string {
	k := strings.ReplaceAll(Slug(name), "-", "")
	if v, ok := namaLain[k]; ok {
		return v
	}
	return k
}

// saldoDompet mengenali isi saldo dompet digital dari namanya, misalnya
// "SALDO SHOPEE PAY 20K": AidiPay menaruh sebagiannya di kategori GAME. Harus
// memuat kata "saldo" dan selebihnya hanya nama dompet dan satu nominal, jadi
// voucher game atau saldo driver tidak ikut.
func saldoDompet(name string) (string, bool) {
	if !hasWord(name, []string{"saldo"}) {
		return "", false
	}
	for _, id := range []string{"dana", "ovo", "gopay", "shopeepay", "linkaja"} {
		if _, ok := KunciBarang(models.Product{ProductType: SyncPrepaid, Brand: id, ProductName: name}); ok {
			return strings.ToUpper(id), true
		}
	}
	return "", false
}

// kataUmum boleh ada di nama produk tanpa mengubah barangnya.
var kataUmum = []string{"pulsa", "reguler", "regular", "token", "pln", "listrik", "prabayar", "saldo", "top", "up", "topup",
	"isi", "ulang", "e", "money", "emoney", "wallet", "ewallet", "rp", "nominal", "customer", "cust", "h2h"}

// kataBeda di kategori, jenis atau nama menandakan barang lain.
var kataBeda = []string{"transfer", "data", "paket", "kuota", "internet", "voucher", "sms", "nelpon", "telepon", "masa",
	"aktif", "game", "games", "driver", "tagihan", "pascabayar"}

var potonganRe = regexp.MustCompile(`\d+(?:[.,]\d{3})*(?:\s*(?:rb|ribu|k|jt|juta)\b)?|[a-z0-9]+`)

// KunciBarang mengembalikan "operator|nominal" untuk produk yang boleh
// dipasangkan: dua produk berkunci sama adalah barang yang sama.
func KunciBarang(p models.Product) (string, bool) {
	if p.ProductType != SyncPrepaid || hasWord(p.Category+" "+p.Type+" "+p.ProductName, kataBeda) {
		return "", false
	}
	id := KunciMerek(p.Brand)
	kata, ada := merek[id]
	if !ada {
		return "", false
	}
	boleh := append(strings.Fields(kata), kataUmum...)
	var nominal int64
	for _, w := range potonganRe.FindAllString(strings.ToLower(p.ProductName), -1) {
		if slices.Contains(boleh, w) {
			continue
		}
		n, ok := angka(w)
		if !ok || nominal != 0 {
			return "", false
		}
		nominal = n
	}
	if nominal < 1000 {
		return "", false
	}
	return id + "|" + strconv.FormatInt(nominal, 10), true
}

// angka membaca "10.000", "10000", "10rb", "10 K" atau "1jt".
func angka(w string) (int64, bool) {
	kali := int64(1)
	for akhiran, k := range map[string]int64{"ribu": 1_000, "rb": 1_000, "k": 1_000, "juta": 1_000_000, "jt": 1_000_000} {
		if v, ok := strings.CutSuffix(w, akhiran); ok {
			w, kali = strings.TrimSpace(v), k
			break
		}
	}
	n, err := strconv.ParseInt(strings.NewReplacer(".", "", ",", "").Replace(w), 10, 64)
	return n * kali, err == nil && n > 0
}

// PasangkanProvider mengisi "Provider cadangan" dan "SKU cadangan" yang masih
// kosong. Tidak dilakukan bila AidiPay masih sandbox (produknya tidak
// benar-benar terkirim) atau providernya dimatikan.
func (s *Service) PasangkanProvider(ctx context.Context) (int, error) {
	client := s.AidiPayPPOB()
	if !client.Configured() || client.Sandbox() || !ProviderActive(ctx, s.DB, ProviderAidiPay) {
		return 0, nil
	}
	all, err := database.For[models.Product](s.DB).OrderBy("id").Get(ctx)
	if err != nil {
		return 0, err
	}
	// Kembaran termurah yang aktif di tiap provider.
	best := map[string]map[string]models.Product{providerVIP: {}, ProviderAidiPay: {}}
	for _, p := range all {
		k, ok := KunciBarang(p)
		if m := best[p.Provider]; ok && m != nil && Sellable(p) {
			if cur, ada := m[k]; !ada || p.Price < cur.Price {
				m[k] = p
			}
		}
	}
	n := 0
	for _, p := range all {
		lain := map[string]string{providerVIP: ProviderAidiPay, ProviderAidiPay: providerVIP}[p.Provider]
		k, ok := KunciBarang(p)
		twin, ada := best[lain][k]
		if lain == "" || !ok || !ada || deref(p.AltProvider) != "" || deref(p.AltSKUCode) != "" {
			continue
		}
		if _, err := database.For[models.Product](s.DB).Where("id", p.ID).
			Update(ctx, map[string]any{"alt_provider": lain, "alt_sku_code": twin.BuyerSKUCode}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
