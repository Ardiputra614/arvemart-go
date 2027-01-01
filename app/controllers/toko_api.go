package controllers

import (
	"cmp"
	"context"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/cachedata"
	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// TokoAPI melayani API publik katalog dan transaksi dengan path yang sama
// dengan app/api di arvemart-nextjs; isinya dibatasi (toko_publik.go).
type TokoAPI struct {
	App   *foundation.App
	Svc   *toko.Service
	Guard *auth.Guard
}

func atoiDefault(s string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return n
}

// activeCategories adalah kategori aktif, urut id.
func activeCategories(ctx context.Context) ([]models.Category, error) {
	return cachedata.Remember(ctx, "kategori:aktif", func() ([]models.Category, error) {
		return database.For[models.Category](database.Default()).Where("is_active", true).OrderBy("id").Get(ctx)
	})
}

// categoryMap memuat kategori dari id layanan dalam satu query.
func categoryMap(ctx context.Context, svcs []models.Service) (map[int64]models.Category, error) {
	ids := make([]any, 0, len(svcs))
	seen := map[int64]bool{}
	for _, s := range svcs {
		if !seen[s.CategoryID] {
			seen[s.CategoryID] = true
			ids = append(ids, s.CategoryID)
		}
	}
	out := map[int64]models.Category{}
	if len(ids) == 0 {
		return out, nil
	}
	cats, err := database.For[models.Category](database.Default()).WhereIn("id", ids...).Get(ctx)
	for _, c := range cats {
		out[c.ID] = c
	}
	return out, err
}

func withCategories(ctx context.Context, svcs []models.Service) ([]map[string]any, error) {
	cats, err := categoryMap(ctx, svcs)
	if err != nil {
		return nil, err
	}
	data := make([]map[string]any, 0, len(svcs))
	for _, s := range svcs {
		var cat *models.Category
		if c, ok := cats[s.CategoryID]; ok {
			cat = &c
		}
		data = append(data, serviceMap(s, cat))
	}
	return data, nil
}

// Categories: GET /api/categories.
func (h TokoAPI) Categories(c *web.Context) error {
	rows, err := activeCategories(c.Context())
	if err != nil {
		return c.JSON(500, web.Map{"message": "Gagal mengambil data"})
	}
	return c.JSON(200, web.Map{"message": "Berhasil", "data": rows})
}

// shownServices adalah layanan yang tampil di daftar toko: aktif dan punya
// sesuatu yang bisa dibeli (toko.SlugBisaDibeli).
func shownServices(ctx context.Context, svc *toko.Service) (*database.Query[models.Service], error) {
	ids, err := cachedata.Remember(ctx, "layanan:tampil", func() ([]any, error) {
		ada, err := svc.SlugBisaDibeli(ctx)
		if err != nil {
			return nil, err
		}
		rows, err := database.For[models.Service](database.Default()).Select("id", "slug").Where("is_active", true).Get(ctx)
		if err != nil {
			return nil, err
		}
		ids := []any{}
		for _, s := range rows {
			if ada[s.Slug] {
				ids = append(ids, s.ID)
			}
		}
		return ids, nil
	})
	if err != nil {
		return nil, err
	}
	return database.For[models.Service](database.Default()).Where("is_active", true).WhereIn("id", ids...), nil
}

// Services: GET /api/services?page=&limit=&category_id=.
func (h TokoAPI) Services(c *web.Context) error {
	page := max(atoiDefault(c.Query("page"), 1), 1)
	limit := min(max(atoiDefault(c.Query("limit"), 20), 1), 100)
	q, err := shownServices(c.Context(), h.Svc)
	if err != nil {
		return c.JSON(500, web.Map{"message": "Gagal mengambil data"})
	}
	if id := strings.TrimSpace(c.Query("category_id")); id != "" {
		q = q.Where("category_id", atoiDefault(id, 0))
	}
	total, err := q.Count(c.Context())
	if err != nil {
		return c.JSON(500, web.Map{"message": "Gagal mengambil data"})
	}
	rows, err := q.OrderBy("-display_priority").OrderBy("-id").Limit(limit).Offset((page - 1) * limit).Get(c.Context())
	if err != nil {
		return c.JSON(500, web.Map{"message": "Gagal mengambil data"})
	}
	data, err := withCategories(c.Context(), rows)
	if err != nil {
		return c.JSON(500, web.Map{"message": "Gagal mengambil data"})
	}
	return c.JSON(200, web.Map{"message": "Berhasil", "data": data, "meta": web.Map{
		"page": page, "limit": limit, "total": total, "total_page": int(math.Ceil(float64(total) / float64(limit))),
	}})
}

// SearchServices mencari layanan yang tampil berdasarkan nama, slug atau nama
// kategori (paling banyak 10).
func SearchServices(ctx context.Context, svc *toko.Service, text string) ([]map[string]any, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return []map[string]any{}, nil
	}
	if len(text) > 100 {
		text = text[:100]
	}
	like := "%" + database.EscapeLike(strings.ToLower(text)) + "%"
	q, err := shownServices(ctx, svc)
	if err != nil {
		return nil, err
	}
	q = q.WhereRaw("(LOWER(name) LIKE ? ESCAPE '!' OR LOWER(slug) LIKE ? ESCAPE '!' OR category_id IN "+
		"(SELECT id FROM categories WHERE LOWER(name) LIKE ? ESCAPE '!' AND deleted_at IS NULL))", like, like, like)
	rows, err := q.OrderBy("name").Limit(10).Get(ctx)
	if err != nil {
		return nil, err
	}
	all, err := categoryMap(ctx, rows)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, s := range rows {
		m := layananPublik(s)
		if c, ok := all[s.CategoryID]; ok {
			m["category_name"] = c.Name
		} else {
			m["category_name"] = nil
		}
		out = append(out, m)
	}
	return out, nil
}

// Search: GET /api/services/search?q=.
func (h TokoAPI) Search(c *web.Context) error {
	data, err := SearchServices(c.Context(), h.Svc, c.Query("q"))
	if err != nil {
		return c.JSON(500, web.Map{"message": "Gagal mencari data: " + errMessage(c, err)})
	}
	return c.JSON(200, web.Map{"message": "Berhasil", "data": data})
}

// PopularServices adalah 6 layanan populer dengan view terbanyak.
func PopularServices(ctx context.Context, svc *toko.Service) ([]models.Service, error) {
	return cachedata.Remember(ctx, "layanan:populer", func() ([]models.Service, error) {
		q, err := shownServices(ctx, svc)
		if err != nil {
			return nil, err
		}
		return q.Where("is_popular", true).OrderBy("-display_priority").OrderBy("-view_count").OrderBy("id").Limit(6).Get(ctx)
	})
}

// Popular: GET /api/services/popular.
func (h TokoAPI) Popular(c *web.Context) error {
	rows, err := PopularServices(c.Context(), h.Svc)
	if err == nil {
		var data []map[string]any
		if data, err = withCategories(c.Context(), rows); err == nil {
			return c.JSON(200, web.Map{"message": "Berhasil", "data": data})
		}
	}
	return c.JSON(500, web.Map{"message": "Gagal mengambil data"})
}

// FindService mengambil layanan (aktif atau tidak, seperti Next) beserta kategorinya.
func FindService(ctx context.Context, slug string) (models.Service, *models.Category, error) {
	type found struct {
		S   models.Service
		Cat *models.Category
	}
	f, err := cachedata.Remember(ctx, "layanan:"+slug, func() (found, error) {
		s, err := database.For[models.Service](database.Default()).Where("slug", slug).First(ctx)
		if err != nil {
			return found{S: s}, err
		}
		cat, err := database.For[models.Category](database.Default()).Find(ctx, s.CategoryID)
		if err != nil {
			return found{S: s}, nil
		}
		return found{S: s, Cat: &cat}, nil
	})
	return f.S, f.Cat, err
}

// Service: GET /api/service/{slug}.
func (h TokoAPI) Service(c *web.Context) error {
	s, cat, err := FindService(c.Context(), c.Param("slug"))
	if err != nil {
		return c.JSON(404, web.Map{"message": "Data tidak ada"})
	}
	return c.JSON(200, web.Map{"message": "Berhasil", "data": serviceMap(s, cat)})
}

// ServiceProducts adalah produk sebuah layanan (products.slug sama dengan
// slug layanan) yang aktif di provider dan di admin, termurah dulu, tanpa
// nama ganda (normalized_name atau buyer_sku_code).
func ServiceProducts(ctx context.Context, svc *toko.Service, slug string) ([]models.Product, error) {
	key := "produk:" + slug
	if toko.SedangUji(ctx) {
		key = "produk-uji:" + slug
	}
	return cachedata.Remember(ctx, key, func() ([]models.Product, error) { return serviceProducts(ctx, svc, slug) })
}

func serviceProducts(ctx context.Context, svc *toko.Service, slug string) ([]models.Product, error) {
	rows, err := database.For[models.Product](database.Default()).Where("is_active", true).
		Where("slug", slug).OrderBy("selling_price").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	return tampilan(toko.SekaliBaca(ctx), svc, rows), nil
}

// tampilan menyaring produk satu layanan (rows: yang aktif di admin, urut
// harga). Dipakai halaman pesan, API dan daftar harga, supaya yang tampil dan
// yang ditagih sama: hanya yang bisa dibeli, satu barang sekali, yang
// termurah. Kalau yang termurah habis, berikutnya yang tampil.
func tampilan(ctx context.Context, svc *toko.Service, rows []models.Product) []models.Product {
	// Provider per kategori dulu (perlu juga baris yang ditutup), lalu yang
	// tidak bisa dibeli dibuang, sebelum kembaran dibuang.
	rows = slices.DeleteFunc(svc.SesuaiKategori(ctx, rows), func(p models.Product) bool { return !toko.Sellable(p) })
	rows = svc.Dijual(ctx, satuJenis(rows))
	batas := toko.BatasHargaModal(ctx)
	out := produkUnik(rows, batas, map[string]bool{}, cadanganKembar(rows, batas))
	// Pulsa reguler, pulsa transfer, lalu paket data; di tiap kelompok tetap
	// dari yang termurah.
	slices.SortStableFunc(out, func(a, b models.Product) int { return cmp.Compare(toko.UrutanSeluler(a), toko.UrutanSeluler(b)) })
	return out
}

// ikutSosmed: produk sosmed, termasuk yang dikirim katalog sebagai isi ulang
// biasa ("Shopee Followers Indonesia").
var ikutSosmed = regexp.MustCompile(`(?i)\b(followers?|subscribers?)\b`)

// satuJenis menjaga satu layanan berisi satu jenis saja: produk sosmed
// (followers, views) tidak dijual di layanan isi ulang bermerek sama, dan
// sebaliknya. Yang dipertahankan jenis yang terbanyak; seri, yang bukan sosmed.
func satuJenis(rows []models.Product) []models.Product {
	sosial := func(p models.Product) bool {
		return p.ProductType == toko.SyncSocialMedia || ikutSosmed.MatchString(p.ProductName)
	}
	n := 0
	for _, p := range rows {
		if sosial(p) {
			n++
		}
	}
	if n == 0 || n == len(rows) {
		return rows
	}
	pertahankan := n > len(rows)-n
	return slices.DeleteFunc(rows, func(p models.Product) bool { return sosial(p) != pertahankan })
}

// cadanganKembar adalah SKU AidiPay yang barangnya sudah ditampilkan lewat
// produk provider lain di rows (cadangannya, atau operator dan nominalnya
// sama), supaya barang yang sama tidak ditampilkan dua kali.
func cadanganKembar(rows []models.Product, batas int64) map[string]bool {
	kembar, barang := map[string]bool{}, map[string]bool{}
	for _, p := range rows {
		if p.Provider == toko.ProviderAidiPay || !toko.DalamBatasModal(p, batas) {
			continue
		}
		if p.AltSKUCode != nil {
			kembar[*p.AltSKUCode] = true
		}
		// Yang gangguan tidak menutupi kembarannya yang masih bisa dibeli.
		if k, ok := toko.KunciBarang(p); ok && !p.Gangguan {
			barang[k] = true
		}
	}
	for _, p := range rows {
		if k, ok := toko.KunciBarang(p); ok && p.Provider == toko.ProviderAidiPay && barang[k] {
			kembar[p.BuyerSKUCode] = true
		}
	}
	return kembar
}

// produkUnik membuang produk di atas batas harga modal, cadangan kembar dan
// barang kembar (yang pertama menang). seen mencatat yang sudah diambil.
func produkUnik(rows []models.Product, batas int64, seen, kembar map[string]bool) []models.Product {
	out := make([]models.Product, 0, len(rows))
	for _, p := range rows {
		// Disaring sebelum nama kembar dibuang, supaya kembaran yang masih
		// di bawah batas tetap dijual.
		if !toko.DalamBatasModal(p, batas) || (p.Provider == toko.ProviderAidiPay && kembar[p.BuyerSKUCode]) {
			continue
		}
		key := toko.KunciTampil(p)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, p)
	}
	return out
}

// Products: GET /api/products/{slug}.
func (h TokoAPI) Products(c *web.Context) error {
	rows, err := ServiceProducts(c.Context(), h.Svc, c.Param("slug"))
	if err != nil {
		return c.JSON(500, web.Map{"message": "Gagal mengambil data: " + errMessage(c, err)})
	}
	data := make([]map[string]any, 0, len(rows))
	for _, p := range rows {
		data = append(data, hanya(toMap(p), kolomProduk))
	}
	return c.JSON(200, web.Map{"message": "Berhasil", "data": data})
}

// Pasca: GET /api/pasca/{slug}.
func (h TokoAPI) Pasca(c *web.Context) error {
	rows, err := database.For[models.ProductPasca](database.Default()).Where("slug", c.Param("slug")).OrderBy("id").Get(c.Context())
	if err != nil {
		return c.JSON(404, web.Map{"message": "Data tidak ada"})
	}
	rows = slices.DeleteFunc(rows, func(p models.ProductPasca) bool {
		provider := "vipreseller"
		if strings.HasPrefix(p.BuyerSKUCode, "AP-") {
			provider = toko.ProviderAidiPay
		}
		return h.Svc.ProviderMati(c.Context(), provider)
	})
	data := make([]map[string]any, 0, len(rows))
	for _, p := range rows {
		data = append(data, hanya(toMap(p), kolomPasca))
	}
	return c.JSON(200, web.Map{"message": "Berhasil", "data": data})
}

// ActivePaymentMethods adalah metode bayar aktif menurut sort_order.
func ActivePaymentMethods(ctx context.Context) ([]models.PaymentMethod, error) {
	rows, err := cachedata.Remember(ctx, "metode:aktif", func() ([]models.PaymentMethod, error) {
		return database.For[models.PaymentMethod](database.Default()).Where("is_active", true).OrderBy("sort_order").OrderBy("id").Get(ctx)
	})
	return toko.VisibleMethods(rows), err
}

// PaymentMethods: GET /api/payment-method.
func (h TokoAPI) PaymentMethods(c *web.Context) error {
	rows, err := ActivePaymentMethods(c.Context())
	if err != nil {
		return c.JSON(500, web.Map{"message": "Gagal mengambil data"})
	}
	return c.JSON(200, web.Map{"message": "Berhasil", "data": rows})
}

// RecentTransactions: GET /api/transactions/recent. Transaksi pending atau
// 5 menit terakhir, disamarkan.
func (h TokoAPI) RecentTransactions(c *web.Context) error {
	rows, err := h.recent(c.Context())
	if err != nil {
		return c.JSON(500, web.Map{"code": 500, "message": "Gagal mengambil data transaksi"})
	}
	return c.JSON(200, web.Map{"code": 200, "data": rows})
}

func (h TokoAPI) recent(ctx context.Context) ([]toko.PublicRow, error) {
	since := h.Svc.Now().UTC().Add(-5 * 60 * 1e9)
	rows, err := h.Svc.Transactions().WhereRaw("payment_status = ? OR created_at > ?", "pending", since).
		OrderBy("-created_at").OrderBy("-id").Limit(20).Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]toko.PublicRow, 0, len(rows))
	for _, t := range rows {
		out = append(out, h.Svc.Mask(t))
	}
	return out, nil
}
