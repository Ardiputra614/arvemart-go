package toko

import (
	"context"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// Jenis margin dan kategori cadangan, sama dengan lib/margin.ts.
const (
	MarginFlat       = "flat"
	MarginPercentage = "percentage"
	MarginMixed      = "mixed"
	DefaultCategory  = "*"
)

// StorePrefix menandai aturan margin kategori toko di kolom
// product_margins.category: "toko:<id categories>". Memakai id supaya aturan
// tetap berlaku saat kategori diganti nama.
const StorePrefix = "toko:"

// StoreKey adalah isi kolom category untuk aturan kategori toko.
func StoreKey(categoryID int64) string { return StorePrefix + strconv.FormatInt(categoryID, 10) }

// StoreCategoryID membaca id kategori toko dari kolom category.
func StoreCategoryID(category string) (int64, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(category), StorePrefix)
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseInt(rest, 10, 64)
	return id, err == nil && id > 0
}

// EmptyRule: aturan yang nilainya nol, misalnya baris buatan "Buat Baris
// Margin" yang belum diisi. Aturan seperti ini tidak menambah apa pun.
func EmptyRule(m models.ProductMargin) bool {
	switch m.MarginType {
	case MarginPercentage:
		return m.PercentageMargin == 0
	case MarginMixed:
		return m.PercentageMargin == 0 && m.NominalMargin == 0
	}
	return m.NominalMargin == 0
}

// MarginRules adalah aturan margin aktif satu provider. Urutan yang dipakai:
// kategori toko, lalu kategori provider (huruf kecil), lalu "*".
type MarginRules struct {
	ByCategory map[string]models.ProductMargin
	Fallback   *models.ProductMargin
	// ByStore: aturan per kategori toko (id categories).
	ByStore map[int64]models.ProductMargin
	// storeOf: slug layanan ke id kategori tokonya.
	storeOf map[string]int64
	rows    int
}

// Empty berarti provider belum punya satu pun aturan aktif.
func (r MarginRules) Empty() bool { return r.rows == 0 }

// SellingPrice menghitung harga jual dari harga beli dan aturan margin.
// Tanpa aturan, harga jual sama dengan harga beli. Hasil dibulatkan.
func SellingPrice(price float64, rule *models.ProductMargin) int64 {
	if price <= 0 || math.IsNaN(price) || math.IsInf(price, 0) {
		return 0
	}
	if rule == nil {
		return int64(math.Round(price))
	}
	nominal := float64(rule.NominalMargin)
	pct := rule.PercentageMargin
	total := price + nominal
	switch rule.MarginType {
	case MarginPercentage:
		total = price * (1 + pct/100)
	case MarginMixed:
		total = price*(1+pct/100) + nominal
	}
	return max(0, int64(math.Round(total)))
}

func normalizeCategory(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return DefaultCategory
	}
	return s
}

// NormalizeProvider membuat nama provider huruf kecil; kosong = vipreseller.
func NormalizeProvider(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "vipreseller"
	}
	return s
}

// StoreSlugs memetakan slug layanan ke id kategori tokonya. Produk masuk
// kategori toko lewat slug-nya (products.slug = services.slug).
func StoreSlugs(ctx context.Context, db *database.DB) (map[string]int64, error) {
	services, err := database.For[models.Service](db).Select("id", "slug", "category_id").Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(services))
	for _, v := range services {
		out[v.Slug] = v.CategoryID
	}
	return out, nil
}

// LoadMarginRules membaca aturan margin aktif provider. Kategori
// dibandingkan tanpa peduli huruf besar/kecil. Aturan kategori yang nilainya
// nol dilewati supaya tidak menutupi aturan di bawahnya.
func LoadMarginRules(ctx context.Context, db *database.DB, provider string) (MarginRules, error) {
	rows, err := database.For[models.ProductMargin](db).
		Where("provider", NormalizeProvider(provider)).Where("is_active", true).
		OrderBy("sort_order").OrderBy("id").Get(ctx)
	if err != nil {
		return MarginRules{}, err
	}
	r := MarginRules{ByCategory: map[string]models.ProductMargin{}, ByStore: map[int64]models.ProductMargin{}, rows: len(rows)}
	for i := range rows {
		if id, ok := StoreCategoryID(rows[i].Category); ok {
			if !EmptyRule(rows[i]) {
				r.ByStore[id] = rows[i]
			}
			continue
		}
		key := strings.ToLower(normalizeCategory(rows[i].Category))
		if key == DefaultCategory {
			if r.Fallback == nil {
				r.Fallback = &rows[i]
			}
			continue
		}
		if _, ok := r.ByCategory[key]; !ok && !EmptyRule(rows[i]) {
			r.ByCategory[key] = rows[i]
		}
	}
	if len(r.ByStore) > 0 {
		if r.storeOf, err = StoreSlugs(ctx, db); err != nil {
			return MarginRules{}, err
		}
	}
	return r, nil
}

// storeRule adalah aturan kategori toko tempat produk ber-slug ini berada.
func (r MarginRules) storeRule(slug string) *models.ProductMargin {
	if m, ok := r.ByStore[r.storeOf[slug]]; ok {
		return &m
	}
	return nil
}

// Rule memilih aturan produk: kategori toko (dari slug), lalu kategori
// provider, lalu aturan cadangan "*".
func (r MarginRules) Rule(category, slug string) *models.ProductMargin {
	if m := r.storeRule(slug); m != nil {
		return m
	}
	if m, ok := r.ByCategory[strings.ToLower(normalizeCategory(category))]; ok {
		return &m
	}
	return r.Fallback
}

// HasCategory memberi tahu apakah kategori provider punya aturan sendiri.
func (r MarginRules) HasCategory(category string) bool {
	_, ok := r.ByCategory[strings.ToLower(normalizeCategory(category))]
	return ok
}

// Price menghitung harga jual produk dari harga beli, kategori provider dan
// slug produk.
func (r MarginRules) Price(price float64, category, slug string) int64 {
	return SellingPrice(price, r.Rule(category, slug))
}

// RecalcResult adalah hasil hitung ulang harga jual (dipakai admin di
// /api/admin/margins/recalc).
type RecalcResult struct {
	Provider                string   `json:"provider"`
	Total                   int      `json:"total"`
	Updated                 int      `json:"updated"`
	CategoriesWithoutMargin []string `json:"categories_without_margin"`
	UsesDefaultMargin       bool     `json:"uses_default_margin"`
	// AtCost: produk yang harga jualnya sama dengan (atau di bawah) modal.
	AtCost int `json:"at_cost"`
}

// ErrNoMarginRules berarti provider belum punya aturan margin sama sekali.
var ErrNoMarginRules = errorString("belum ada aturan margin untuk provider ini, buat dulu di halaman Margin")

type errorString string

func (e errorString) Error() string { return string(e) }

// RecalcPrices menghitung ulang selling_price produk dari aturan margin
// saat ini tanpa sync ke provider. category kosong berarti semua kategori.
func RecalcPrices(ctx context.Context, db *database.DB, provider, category string) (RecalcResult, error) {
	provider = NormalizeProvider(provider)
	out := RecalcResult{Provider: provider, CategoriesWithoutMargin: []string{}}
	rules, err := LoadMarginRules(ctx, db, provider)
	if err != nil {
		return out, err
	}
	if rules.Empty() {
		return out, ErrNoMarginRules
	}
	q := database.For[models.Product](db).Where("provider", provider)
	if category = strings.TrimSpace(category); category != "" {
		q = q.Where("category", category)
	}
	products, err := q.Select("id", "category", "slug", "price", "selling_price", "provider", "product_type").Get(ctx)
	if err != nil {
		return out, err
	}
	out.Total = len(products)
	seen := map[string]bool{}
	changes := map[int64]map[string]any{}
	for _, p := range products {
		if IsBill(p) {
			continue // harganya dari cek tagihan
		}
		if rules.storeRule(p.Slug) == nil {
			seen[p.Category] = true
		}
		next := rules.Price(float64(p.Price), p.Category, p.Slug)
		if p.Price > 0 && next <= p.Price {
			out.AtCost++
		}
		if next != p.SellingPrice {
			changes[p.ID] = map[string]any{"selling_price": next}
		}
	}
	// Sekali kirim per 500 produk: satu UPDATE per produk memakan beberapa
	// menit bila database jauh dari server.
	if _, err := database.For[models.Product](db).UpdateMany(ctx, changes); err != nil {
		return out, err
	}
	out.Updated = len(changes)
	if category == "" {
		for c := range seen {
			if !rules.HasCategory(c) {
				out.CategoriesWithoutMargin = append(out.CategoriesWithoutMargin, c)
			}
		}
		sort.Strings(out.CategoriesWithoutMargin)
	}
	out.UsesDefaultMargin = rules.Fallback != nil && rules.Fallback.Category == DefaultCategory
	return out, nil
}

// RepriceStore menghitung ulang harga jual produk yang baru pindah layanan
// atau kategori toko, dipilih dengan filter. Tanpa aturan kategori toko harga
// tidak bergantung pada layanan, jadi tidak ada yang diubah.
func RepriceStore(ctx context.Context, db *database.DB, filter func(*database.Query[models.Product]) *database.Query[models.Product]) error {
	rules, err := LoadMarginRules(ctx, db, "vipreseller")
	if err != nil || len(rules.ByStore) == 0 {
		return err
	}
	q := database.For[models.Product](db).Where("provider", "vipreseller")
	products, err := filter(q).Select("id", "category", "slug", "price", "selling_price", "provider", "product_type").Get(ctx)
	if err != nil {
		return err
	}
	changes := map[int64]map[string]any{}
	for _, p := range products {
		if next := rules.Price(float64(p.Price), p.Category, p.Slug); next != p.SellingPrice {
			changes[p.ID] = map[string]any{"selling_price": next}
		}
	}
	_, err = database.For[models.Product](db).UpdateMany(ctx, changes)
	return err
}
