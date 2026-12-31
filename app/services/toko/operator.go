package toko

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// AidiPay menggabungkan beberapa operator dalam satu "operator" (produk Axis
// datang sebagai XL), jadi untuk pulsa dan data operatornya dibaca dari awal
// nama produk. Nama yang tidak menyebut operator tidak ditebak.

// awalanOperator: yang lebih panjang lebih dulu.
var awalanOperator = []struct{ awalan, brand string }{
	{"telkomsel by u", "BY.U"}, {"by u", "BY.U"}, {"byu", "BY.U"},
	{"axis", "AXIS"}, {"aigo", "AXIS"},
	{"xl axiata", "XL"}, {"xlcom", "XL"}, {"xl", "XL"},
	{"telkomsel", "TELKOMSEL"}, {"tsel", "TELKOMSEL"}, {"simpati", "TELKOMSEL"}, {"kartu as", "TELKOMSEL"},
	{"indosat ooredoo", "INDOSAT"}, {"indosat", "INDOSAT"}, {"isat", "INDOSAT"}, {"im3 ooredoo", "INDOSAT"},
	{"im3", "INDOSAT"}, {"ooredoo", "INDOSAT"}, {"mentari", "INDOSAT"},
	{"tri", "TRI"}, {"three", "TRI"},
	{"smartfren", "SMARTFREN"},
}

// kataAwal boleh mendahului nama operator: "Paket Data Axis", "Pulsa XL".
var kataAwal = []string{"pulsa", "paket", "data", "voucher", "kuota", "internet", "isi", "ulang", "reguler", "regular", "transfer"}

func kataNama(name string) []string {
	return strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// operatorDariNama membaca operator seluler dari awal nama. false bila tidak
// disebut, atau dua operator disebut berurutan ("XL Axis").
func operatorDariNama(name string) (string, bool) {
	words := kataNama(name)
	for len(words) > 0 && slices.Contains(kataAwal, words[0]) {
		words = words[1:]
	}
	text := strings.Join(words, " ") + " "
	for _, o := range awalanOperator {
		rest, ok := strings.CutPrefix(text, o.awalan+" ")
		if !ok {
			continue
		}
		for _, lain := range awalanOperator {
			if lain.brand != o.brand && strings.HasPrefix(rest, lain.awalan+" ") {
				return "", false
			}
		}
		return o.brand, true
	}
	return "", false
}

// operatorProduk: operator sebuah pulsa atau paket data, dari nama lalu brand.
func operatorProduk(p models.Product) (string, bool) {
	if p.ProductType != SyncPrepaid {
		return "", false
	}
	if o, ok := operatorDariNama(p.ProductName); ok {
		return o, true
	}
	return operatorDariNama(p.Brand)
}

// bedaOperator: keduanya jelas milik operator, dan operatornya berbeda.
func bedaOperator(a, b models.Product) bool {
	x, ok := operatorProduk(a)
	y, ok2 := operatorProduk(b)
	return ok && ok2 && x != y
}

var ukuranData = regexp.MustCompile(`(?i)\d\s*(gb|mb)\b`)

// UrutanSeluler mengurutkan nominal layanan operator: pulsa reguler (0), pulsa
// transfer (1), lalu paket data (2). Produk lain 0, jadi urutannya tetap.
func UrutanSeluler(p models.Product) int {
	switch kindOf(p) {
	case "data":
		return 2
	case "pulsa":
		switch {
		case hasWord(p.Category+" "+p.Type+" "+p.ProductName, []string{"transfer"}):
			return 1
		case ukuranData.MatchString(p.ProductName):
			return 2
		}
	}
	return 0
}

// disambungAdmin: produk yang dimasukkan admin sendiri ke sebuah layanan lewat
// tombol Produk (id -> slug), dari audit log.
func (s *Service) disambungAdmin(ctx context.Context) (map[int64]string, error) {
	logs, err := database.For[models.AuditLog](s.DB).Where("action", "product.service").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	out := map[int64]string{}
	for _, l := range logs {
		var v struct {
			Slug string  `json:"slug"`
			IDs  []int64 `json:"product_id"`
		}
		if l.NewData == nil || json.Unmarshal([]byte(*l.NewData), &v) != nil {
			continue
		}
		for _, id := range v.IDs {
			out[id] = v.Slug
		}
	}
	return out, nil
}

// pindahOperator mengeluarkan pulsa dan data AidiPay dari layanan operator lain
// (produk Axis di layanan XL): ke layanan operatornya bila ada, kalau belum
// ada menjadi belum berlayanan. Yang dimasukkan admin sendiri tidak dipindah,
// begitu juga bila layanan operatornya dihapus atau digabung admin. belum
// adalah jumlah yang menunggu layanan, per operator.
func (s *Service) pindahOperator(ctx context.Context, rules MarginRules) (moved int, belum map[string]int, err error) {
	belum = map[string]int{}
	services, err := database.For[models.Service](s.DB).OrderBy("-is_active").OrderBy("id").Get(ctx)
	if err != nil {
		return 0, belum, err
	}
	trashed, err := database.For[models.Service](s.DB).OnlyTrashed().Get(ctx)
	if err != nil {
		return 0, belum, err
	}
	milik, tujuan, dihapus := map[string]string{}, map[string]string{}, map[string]bool{}
	for _, v := range services {
		o, ok := operatorDariNama(v.Name)
		if !ok {
			continue
		}
		milik[v.Slug] = o
		// "Axis" diutamakan di atas "Axis Data".
		if tujuan[o] == "" || KunciMerek(v.Name) == KunciMerek(o) {
			tujuan[o] = v.Slug
		}
	}
	for _, v := range trashed {
		if o, ok := operatorDariNama(v.Name); ok {
			dihapus[o] = true
		}
	}
	products, err := database.For[models.Product](s.DB).Where("provider", ProviderAidiPay).Where("product_type", SyncPrepaid).
		WhereIn("category", "Pulsa", "Data").OrderBy("id").Get(ctx)
	if err != nil {
		return 0, belum, err
	}
	admin, err := s.disambungAdmin(ctx)
	if err != nil {
		return 0, belum, err
	}
	changes := map[int64]map[string]any{}
	for _, p := range products {
		o, ok := operatorDariNama(p.ProductName)
		lama := milik[p.Slug]
		if !ok || lama == "" || lama == o || admin[p.ID] == p.Slug || tujuan[o] == "" && dihapus[o] {
			continue
		}
		slug := tujuan[o]
		if slug == "" {
			slug = clip255(Slug(p.ProductName))
			if _, dipakai := milik[slug]; slug == "" || dipakai {
				slug = clip255(Slug(p.BuyerSKUCode))
			}
			belum[o]++
		}
		changes[p.ID] = map[string]any{"slug": slug, "selling_price": rules.Price(float64(p.Price), p.Category, slug)}
	}
	if _, err := database.For[models.Product](s.DB).UpdateMany(ctx, changes); err != nil {
		return 0, map[string]int{}, err
	}
	return len(changes), belum, nil
}
