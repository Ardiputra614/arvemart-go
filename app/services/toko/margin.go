package toko

import (
	"context"
	"math"
	"sort"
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

// MarginRules adalah aturan margin aktif per kategori (huruf kecil) dan
// aturan cadangan kategori "*".
type MarginRules struct {
	ByCategory map[string]models.ProductMargin
	Fallback   *models.ProductMargin
}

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

// LoadMarginRules membaca aturan margin aktif provider. Kategori
// dibandingkan tanpa peduli huruf besar/kecil.
func LoadMarginRules(ctx context.Context, db *database.DB, provider string) (MarginRules, error) {
	rows, err := database.For[models.ProductMargin](db).
		Where("provider", NormalizeProvider(provider)).Where("is_active", true).
		OrderBy("sort_order").OrderBy("id").Get(ctx)
	if err != nil {
		return MarginRules{}, err
	}
	r := MarginRules{ByCategory: map[string]models.ProductMargin{}}
	for i := range rows {
		key := strings.ToLower(normalizeCategory(rows[i].Category))
		if key == DefaultCategory {
			if r.Fallback == nil {
				r.Fallback = &rows[i]
			}
			continue
		}
		if _, ok := r.ByCategory[key]; !ok {
			r.ByCategory[key] = rows[i]
		}
	}
	return r, nil
}

// Rule memilih aturan untuk kategori, atau aturan cadangan.
func (r MarginRules) Rule(category string) *models.ProductMargin {
	if m, ok := r.ByCategory[strings.ToLower(normalizeCategory(category))]; ok {
		return &m
	}
	return r.Fallback
}

// HasCategory memberi tahu apakah kategori punya aturan sendiri.
func (r MarginRules) HasCategory(category string) bool {
	_, ok := r.ByCategory[strings.ToLower(normalizeCategory(category))]
	return ok
}

// Price menghitung harga jual produk dari kategori dan harga beli.
func (r MarginRules) Price(price float64, category string) int64 {
	return SellingPrice(price, r.Rule(category))
}

// RecalcResult adalah hasil hitung ulang harga jual (dipakai admin di
// /api/admin/margins/recalc).
type RecalcResult struct {
	Provider                string   `json:"provider"`
	Total                   int      `json:"total"`
	Updated                 int      `json:"updated"`
	CategoriesWithoutMargin []string `json:"categories_without_margin"`
	UsesDefaultMargin       bool     `json:"uses_default_margin"`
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
	if len(rules.ByCategory) == 0 && rules.Fallback == nil {
		return out, ErrNoMarginRules
	}
	q := database.For[models.Product](db).Where("provider", provider)
	if category = strings.TrimSpace(category); category != "" {
		q = q.Where("category", category)
	}
	products, err := q.Select("id", "category", "price", "selling_price").Get(ctx)
	if err != nil {
		return out, err
	}
	out.Total = len(products)
	seen := map[string]bool{}
	err = db.Transaction(ctx, func(tx *database.DB) error {
		for _, p := range products {
			seen[p.Category] = true
			next := rules.Price(float64(p.Price), p.Category)
			if next == p.SellingPrice {
				continue
			}
			if _, err := database.For[models.Product](tx).Where("id", p.ID).Update(ctx, map[string]any{"selling_price": next}); err != nil {
				return err
			}
			out.Updated++
		}
		return nil
	})
	if err != nil {
		return out, err
	}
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
