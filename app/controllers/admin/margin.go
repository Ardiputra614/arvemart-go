package admin

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Margin per kategori provider (app/api/admin/margins) dan kategori
// provider (app/api/admin/provider-categories). Rumus harga jual dan hitung
// ulang memakai toko.LoadMarginRules/toko.RecalcPrices.

var marginTypes = []string{toko.MarginFlat, toko.MarginPercentage, toko.MarginMixed}

func (a *Admin) margins() *database.Query[models.ProductMargin] {
	return database.For[models.ProductMargin](a.App.DB)
}

func (a *Admin) providerCats() *database.Query[models.ProviderCategory] {
	return database.For[models.ProviderCategory](a.App.DB)
}

// productCounts menghitung produk per kategori (huruf kecil).
func (a *Admin) productCounts(c *web.Context) (map[string]int, error) {
	rows, err := a.App.DB.Query(c.Context(), "SELECT category, COUNT(*) FROM products GROUP BY category")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var cat string
		var n int
		if err := rows.Scan(&cat, &n); err != nil {
			return nil, err
		}
		out[strings.ToLower(cat)] += n
	}
	return out, rows.Err()
}

// storeCats mengembalikan nama kategori toko yang masih ada (per id), yang
// sudah diurutkan, dan jumlah produk di tiap kategori.
func (a *Admin) storeCats(c *web.Context) (map[int64]string, []models.Category, map[int64]int, error) {
	cats, err := a.categories().OrderBy("name").Get(c.Context())
	if err != nil {
		return nil, nil, nil, err
	}
	names := make(map[int64]string, len(cats))
	for _, x := range cats {
		names[x.ID] = x.Name
	}
	slugs, err := toko.StoreSlugs(c.Context(), a.App.DB)
	if err != nil {
		return nil, nil, nil, err
	}
	products, err := a.products().Select("id", "slug").Get(c.Context())
	if err != nil {
		return nil, nil, nil, err
	}
	counts := map[int64]int{}
	for _, p := range products {
		if id, ok := slugs[p.Slug]; ok {
			counts[id]++
		}
	}
	return names, cats, counts, nil
}

// storeName adalah nama kategori toko untuk ditampilkan.
func storeName(names map[int64]string, id int64) string {
	if n, ok := names[id]; ok {
		return n
	}
	return "(kategori dihapus)"
}

// storeView adalah hasil storeCats, supaya halaman Margin tidak membacanya
// dua kali.
type storeView struct {
	names  map[int64]string
	cats   []models.Category
	counts map[int64]int
}

// marginRows: untuk aturan kategori toko, kolom category di hasil diganti
// nama yang bisa dibaca ("Toko: Pulsa"); kuncinya tetap "toko:<id>" di basis
// data.
func (a *Admin) marginRows(c *web.Context, provider string) ([]models.ProductMargin, []map[string]any, storeView, error) {
	var store storeView
	rows, err := a.margins().Where("provider", toko.NormalizeProvider(provider)).OrderBy("sort_order").OrderBy("id").Get(c.Context())
	if err != nil {
		return nil, nil, store, err
	}
	counts, err := a.productCounts(c)
	if err != nil {
		return nil, nil, store, err
	}
	store.names, store.cats, store.counts, err = a.storeCats(c)
	if err != nil {
		return nil, nil, store, err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, m := range rows {
		x := toMap(m)
		if id, ok := toko.StoreCategoryID(m.Category); ok {
			x["category"], x["store_category_id"], x["product_count"] = "Toko: "+storeName(store.names, id), id, store.counts[id]
		} else {
			x["product_count"] = counts[strings.ToLower(m.Category)]
		}
		out = append(out, x)
	}
	return rows, out, store, nil
}

// repriceAll dipakai setelah aturan kategori toko berubah supaya harga
// langsung ikut, tanpa menunggu sync.
func (a *Admin) repriceAll(c *web.Context, provider string) (toko.RecalcResult, error) {
	res, err := toko.RecalcPrices(c.Context(), a.App.DB, provider, "")
	if errors.Is(err, toko.ErrNoMarginRules) {
		return res, nil
	}
	if err == nil {
		a.audit(c, "margin.recalc", "product", res.Provider, nil, nil, res)
	}
	return res, err
}

// saveStoreMargin: formulir "Margin per kategori" (kategori toko, jenis,
// nilai). Kategori "*" mengatur margin default. Aturan yang sudah ada
// ditimpa, lalu harga semua produk dihitung ulang.
func (a *Admin) saveStoreMargin(c *web.Context, in *Input) (Out, error) {
	names, _, storeCounts, err := a.storeCats(c)
	if err != nil {
		return Out{}, err
	}
	key, label, count := toko.DefaultCategory, "Default (semua yang belum diatur)", -1
	if v := in.Str("store_category"); v != toko.DefaultCategory {
		id := in.Int("store_category")
		name, ok := names[id]
		if !ok {
			return Out{}, invalid1("store_category", "Pilih kategori")
		}
		key, label, count = toko.StoreKey(id), name, storeCounts[id]
	}
	mt := in.Str("margin_type")
	if mt != toko.MarginFlat && mt != toko.MarginPercentage {
		return Out{}, invalid1("margin_type", "Pilih Rupiah atau Persen")
	}
	value := in.Num("value")
	if !numeric(in, "value") || value <= 0 || (mt == toko.MarginFlat && math.Round(value) <= 0) {
		return Out{}, invalid1("value", "Isi nilai margin lebih dari 0. Untuk mematikan aturan, tekan Hapus.")
	}
	vals := map[string]any{"margin_type": mt, "nominal_margin": int64(0), "percentage_margin": float64(0), "is_active": true}
	if mt == toko.MarginFlat {
		vals["nominal_margin"] = int64(math.Round(value))
	} else {
		vals["percentage_margin"] = value
	}
	prov := toko.NormalizeProvider(in.Str("provider"))
	old, err := a.margins().Where("provider", prov).Where("category", key).First(c.Context())
	switch {
	case database.IsNotFound(err):
		m := models.ProductMargin{Provider: prov, Category: key, MarginType: mt, NominalMargin: vals["nominal_margin"].(int64),
			PercentageMargin: vals["percentage_margin"].(float64), IsActive: true}
		if err := a.margins().Create(c.Context(), &m); err != nil {
			return Out{}, err
		}
		a.audit(c, "margin.create", "product_margin", m.ID, nil, m, nil)
	case err != nil:
		return Out{}, err
	default:
		if _, err := a.margins().Where("id", old.ID).Update(c.Context(), vals); err != nil {
			return Out{}, err
		}
		a.audit(c, AuditMarginUpdate, "product_margin", old.ID, old, vals, nil)
	}
	res, err := a.repriceAll(c, prov)
	if err != nil {
		return Out{}, err
	}
	msg := fmt.Sprintf("Margin %s disimpan, %d harga produk diperbarui", label, res.Updated)
	if count == 0 {
		msg += ". Belum ada produk di kategori ini, masukkan dulu lewat menu Service"
	}
	return Out{Message: msg + atCostNote(res), Data: res}, nil
}

func atCostNote(res toko.RecalcResult) string {
	if res.AtCost == 0 {
		return ""
	}
	return fmt.Sprintf(". %d produk masih seharga modal, isi margin Default supaya aman", res.AtCost)
}

func (a *Admin) listMargins(c *web.Context) (Out, error) {
	_, data, _, err := a.marginRows(c, c.Query("provider"))
	if err != nil {
		return Out{}, err
	}
	return Out{Message: "Berhasil", Data: data, Extra: web.Map{"default_category": toko.DefaultCategory}}, nil
}

// marginValues sama dengan validateMarginPayload + buildMarginPayload.
func marginValues(in *Input) (map[string]any, *Err) {
	errs := map[string]string{}
	cat := in.Str("category")
	if cat == "" {
		errs["category"] = "Kategori wajib diisi"
	} else if len(cat) > 255 {
		errs["category"] = "Kategori maksimal 255 karakter"
	}
	mt := in.Str("margin_type")
	if !in.Has("margin_type") || mt == "" {
		mt = toko.MarginFlat
	}
	if !slices.Contains(marginTypes, mt) {
		errs["margin_type"] = "Margin type harus salah satu dari: flat, percentage, mixed"
	}
	if in.Has("nominal_margin") && (!numeric(in, "nominal_margin") || in.Num("nominal_margin") < 0) {
		errs["nominal_margin"] = "Margin nominal harus angka >= 0"
	}
	if in.Has("percentage_margin") && (!numeric(in, "percentage_margin") || in.Num("percentage_margin") < 0) {
		errs["percentage_margin"] = "Margin persen harus angka >= 0"
	}
	if len(errs) > 0 {
		return nil, invalid(errs)
	}
	return map[string]any{
		"provider": toko.NormalizeProvider(in.Str("provider")), "category": cat, "margin_type": mt,
		"nominal_margin":    int64(math.Max(0, math.Round(in.Num("nominal_margin")))),
		"percentage_margin": math.Max(0, in.Num("percentage_margin")),
		"sort_order":        int64(math.Round(in.Num("sort_order"))),
		"is_active":         !in.IsFalse("is_active"),
	}, nil
}

// numeric: kosong dianggap 0 (Number("") = 0 di JavaScript).
func numeric(in *Input, k string) bool {
	switch v := in.Body[k].(type) {
	case float64, nil:
		return true
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return true
		}
		f, err := strconv.ParseFloat(s, 64)
		return err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	}
	return false
}

func (a *Admin) createMargin(c *web.Context, in *Input) (Out, error) {
	vals, e := marginValues(in)
	if e != nil {
		return Out{}, e
	}
	if n, err := a.margins().Where("provider", vals["provider"]).Where("category", vals["category"]).Count(c.Context()); err != nil || n > 0 {
		if err != nil {
			return Out{}, err
		}
		return Out{}, failOn(http.StatusConflict, "category", fmt.Sprintf("Margin untuk kategori %q sudah ada", vals["category"]))
	}
	m := models.ProductMargin{Provider: vals["provider"].(string), Category: vals["category"].(string), MarginType: vals["margin_type"].(string),
		NominalMargin: vals["nominal_margin"].(int64), PercentageMargin: vals["percentage_margin"].(float64),
		SortOrder: int(vals["sort_order"].(int64)), IsActive: vals["is_active"].(bool)}
	if err := a.margins().Create(c.Context(), &m); err != nil {
		return Out{}, err
	}
	a.audit(c, "margin.create", "product_margin", m.ID, nil, m, nil)
	return Out{Status: http.StatusCreated, Message: "Margin berhasil ditambahkan", Data: m}, nil
}

func (a *Admin) updateMargin(c *web.Context, in *Input) (Out, error) {
	m, err := find(c.Context(), a.margins(), idParam(c, "id"), "Margin tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	_, isStore := toko.StoreCategoryID(m.Category)
	if isStore {
		// Kuncinya tetap; aplikasi admin mengirim balik nama tampilan.
		if in.Body == nil {
			in.Body = toko.Body{}
		}
		in.Body["category"], in.Body["provider"] = m.Category, m.Provider
	}
	vals, e := marginValues(in)
	if e != nil {
		return Out{}, e
	}
	if vals["provider"] != m.Provider || vals["category"] != m.Category {
		if n, _ := a.margins().Where("provider", vals["provider"]).Where("category", vals["category"]).Where("id", "!=", m.ID).Count(c.Context()); n > 0 {
			return Out{}, failOn(http.StatusConflict, "category", fmt.Sprintf("Margin untuk kategori %q sudah ada", vals["category"]))
		}
	}
	if _, err := a.margins().Where("id", m.ID).Update(c.Context(), vals); err != nil {
		return Out{}, err
	}
	fresh, err := a.margins().Find(c.Context(), m.ID)
	a.audit(c, AuditMarginUpdate, "product_margin", m.ID, m, fresh, nil)
	if err == nil && isStore {
		_, err = a.repriceAll(c, m.Provider)
	}
	return Out{Message: "Margin berhasil diperbarui", Data: fresh}, err
}

func (a *Admin) deleteMargin(c *web.Context, _ *Input) (Out, error) {
	m, err := find(c.Context(), a.margins(), idParam(c, "id"), "Margin tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	if _, err := a.margins().Where("id", m.ID).Delete(c.Context()); err != nil {
		return Out{}, err
	}
	a.audit(c, "margin.delete", "product_margin", m.ID, m, nil, nil)
	if _, ok := toko.StoreCategoryID(m.Category); ok {
		if _, err := a.repriceAll(c, m.Provider); err != nil {
			return Out{}, err
		}
	}
	return Out{Message: "Margin berhasil dihapus", Data: m}, nil
}

// importMargins membuat aturan flat 0 untuk kategori provider yang belum
// punya aturan (PUT /api/admin/margins).
func (a *Admin) importMargins(c *web.Context, in *Input) (Out, error) {
	prov := toko.NormalizeProvider(in.Str("provider"))
	cats, err := a.providerCats().Where("provider", prov).Where("is_active", true).OrderBy("category").Get(c.Context())
	if err != nil {
		return Out{}, err
	}
	if len(cats) == 0 {
		return Out{}, fail(http.StatusConflict, "Belum ada kategori provider yang tercatat. Tarik kategori dari katalog VIP dulu.")
	}
	existing, err := a.margins().Where("provider", prov).Get(c.Context())
	if err != nil {
		return Out{}, err
	}
	known := map[string]bool{toko.DefaultCategory: true}
	for _, m := range existing {
		known[strings.ToLower(strings.TrimSpace(m.Category))] = true
	}
	created := []string{}
	var rows []models.ProductMargin
	for _, pc := range cats {
		cat := strings.TrimSpace(pc.Category)
		if known[strings.ToLower(cat)] {
			continue
		}
		rows = append(rows, models.ProductMargin{Provider: prov, Category: cat, MarginType: toko.MarginFlat, IsActive: true})
		known[strings.ToLower(cat)] = true
		created = append(created, cat)
	}
	if _, err := a.margins().CreateMany(c.Context(), rows); err != nil {
		return Out{}, err
	}
	msg := "Semua kategori provider sudah punya aturan margin"
	if len(created) > 0 {
		msg = fmt.Sprintf("%d kategori baru ditambahkan dari tabel provider_categories", len(created))
	}
	return Out{Message: msg, Data: web.Map{"created": created, "total": len(cats)}}, nil
}

func (a *Admin) recalcMargins(c *web.Context, in *Input) (Out, error) {
	prov := toko.NormalizeProvider(in.Str("provider"))
	res, err := toko.RecalcPrices(c.Context(), a.App.DB, prov, in.Str("category"))
	if errors.Is(err, toko.ErrNoMarginRules) {
		return Out{}, fail(http.StatusConflict, fmt.Sprintf("Belum ada aturan margin untuk provider %q, buat dulu di halaman Margin", prov))
	}
	if err != nil {
		return Out{}, err
	}
	msg := "Semua harga jual sudah sesuai margin"
	if res.Updated > 0 {
		msg = fmt.Sprintf("%d produk dihitung ulang dari margin", res.Updated)
	}
	if len(res.CategoriesWithoutMargin) > 0 {
		if n := len(res.CategoriesWithoutMargin); n > 5 {
			msg += fmt.Sprintf(". %d kategori memakai margin default", n)
		} else {
			msg += ". Kategori tanpa margin (pakai default): " + strings.Join(res.CategoriesWithoutMargin, ", ")
		}
	}
	msg += atCostNote(res)
	a.audit(c, "margin.recalc", "product", prov, nil, nil, res)
	return Out{Message: msg, Data: res}, nil
}

// deleteEmptyMargins: tombol "Hapus aturan kosong". Membuang semua aturan
// bernilai nol (selain "*") sekaligus, lalu menghitung ulang harga. Aturan
// seperti ini sudah tidak dipakai, jadi yang hilang hanya barisnya.
func (a *Admin) deleteEmptyMargins(c *web.Context, in *Input) (Out, error) {
	prov := toko.NormalizeProvider(in.Str("provider"))
	rows, err := a.margins().Where("provider", prov).Get(c.Context())
	if err != nil {
		return Out{}, err
	}
	var ids []any
	var removed []string
	for _, m := range rows {
		if m.Category != toko.DefaultCategory && toko.EmptyRule(m) {
			ids, removed = append(ids, m.ID), append(removed, m.Category)
		}
	}
	for part := range slices.Chunk(ids, 500) {
		if _, err := a.margins().WhereIn("id", part...).Delete(c.Context()); err != nil {
			return Out{}, err
		}
	}
	if len(ids) > 0 {
		a.audit(c, "margin.delete_empty", "product_margin", prov, web.Map{"category": removed}, nil, nil)
	}
	res, err := a.repriceAll(c, prov)
	if err != nil {
		return Out{}, err
	}
	msg := fmt.Sprintf("%d aturan kosong dihapus, %d harga produk diperbarui", len(ids), res.Updated)
	return Out{Message: msg + atCostNote(res), Data: web.Map{"deleted": len(ids), "updated": res.Updated}}, nil
}

// ---- kategori provider ----

func (a *Admin) providerCatRows(c *web.Context, prov string) ([]map[string]any, []models.ProviderCategory, error) {
	rows, err := a.providerCats().Where("provider", prov).OrderBy("category").Get(c.Context())
	if err != nil {
		return nil, nil, err
	}
	rules, err := a.margins().Where("provider", prov).Where("is_active", true).Get(c.Context())
	if err != nil {
		return nil, nil, err
	}
	has := map[string]int{}
	for _, m := range rules {
		has[strings.ToLower(m.Category)]++
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		m := toMap(r)
		m["has_margin"] = has[strings.ToLower(r.Category)]
		out = append(out, m)
	}
	return out, rows, nil
}

func (a *Admin) listProviderCats(c *web.Context) (Out, error) {
	data, _, err := a.providerCatRows(c, toko.NormalizeProvider(c.Query("provider")))
	if err != nil {
		return Out{}, err
	}
	return Out{Message: "Berhasil", Data: data}, nil
}

func (a *Admin) createProviderCat(c *web.Context, in *Input) (Out, error) {
	cat := in.Str("category")
	if cat == "" {
		return Out{}, invalid1("category", "Kategori wajib diisi")
	}
	if len(cat) > 255 {
		return Out{}, invalid1("category", "Kategori maksimal 255 karakter")
	}
	prov := toko.NormalizeProvider(in.Str("provider"))
	if n, err := a.providerCats().Where("provider", prov).Where("category", cat).Count(c.Context()); err != nil || n > 0 {
		if err != nil {
			return Out{}, err
		}
		return Out{}, failOn(http.StatusConflict, "category", fmt.Sprintf("Kategori %q sudah ada", cat))
	}
	row := models.ProviderCategory{Provider: prov, Category: cat, IsActive: true}
	if err := a.providerCats().Create(c.Context(), &row); err != nil {
		return Out{}, err
	}
	return Out{Status: http.StatusCreated, Message: "Kategori berhasil ditambahkan", Data: row}, nil
}

func (a *Admin) refreshProviderCats(c *web.Context, in *Input) (Out, error) {
	res, err := a.Svc.RefreshCategoriesFromProvider(c.Context(), in.Str("provider"))
	if err != nil {
		var pe toko.ProviderError
		if errors.As(err, &pe) {
			return Out{}, fail(http.StatusBadGateway, "Gagal mengambil kategori dari provider: "+pe.Error())
		}
		return Out{}, err
	}
	return Out{Message: fmt.Sprintf("Kategori provider diperbarui: %d dari katalog, %d dari data produk", res.Synced, res.Backfilled), Data: res}, nil
}

func (a *Admin) backfillProviderCats(c *web.Context, in *Input) (Out, error) {
	prov := toko.NormalizeProvider(in.Str("provider"))
	added, err := a.Svc.BackfillProviderCategories(c.Context(), prov)
	if err != nil {
		return Out{}, err
	}
	rows, err := a.providerCats().Where("provider", prov).OrderBy("category").Get(c.Context())
	if err != nil {
		return Out{}, err
	}
	msg := "Semua kategori produk sudah terdaftar"
	if added > 0 {
		msg = fmt.Sprintf("%d kategori ditambahkan dari data produk", added)
	}
	return Out{Message: msg, Data: rows}, nil
}

// toggleProviderCat membalik status aktif (DELETE ?id= di Next); kategori
// provider tidak pernah dihapus karena dipakai dropdown dan aturan margin.
func (a *Admin) toggleProviderCat(c *web.Context, in *Input) (Out, error) {
	id := idParam(c, "id")
	if id == 0 {
		id = int64(atoi(c.Query("id"), 0))
	}
	if id <= 0 {
		return Out{}, fail(http.StatusBadRequest, "ID kategori tidak valid")
	}
	row, err := find(c.Context(), a.providerCats(), id, "Kategori tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	next := !row.IsActive
	if _, err := a.providerCats().Where("id", row.ID).Update(c.Context(), map[string]any{"is_active": next}); err != nil {
		return Out{}, err
	}
	row.IsActive = next
	msg := "Kategori dinonaktifkan"
	if next {
		msg = "Kategori diaktifkan"
	}
	return Out{Message: msg, Data: row}, nil
}

// ---- halaman ----

func (a *Admin) MarginPage(c *web.Context) error {
	prov := toko.NormalizeProvider(c.Query("provider"))
	rules, data, store, err := a.marginRows(c, prov)
	if err != nil {
		return err
	}
	_, catRows, err := a.providerCatRows(c, prov)
	if err != nil {
		return err
	}
	names, cats, storeCounts := store.names, store.cats, store.counts
	atCost, err := a.products().WhereRaw("price > 0 AND selling_price <= price").Count(c.Context())
	if err != nil {
		return err
	}
	totalProducts, empty := 0, 0
	var fallback *models.ProductMargin
	rows := make([]marginRow, 0, len(rules))
	for i, m := range rules {
		n, _ := data[i]["product_count"].(int)
		label := m.Category
		if id, ok := toko.StoreCategoryID(m.Category); ok {
			label = "Toko: " + storeName(names, id)
		} else {
			totalProducts += n // kategori toko tumpang tindih dengan kategori VIP
			if m.Category == toko.DefaultCategory {
				mm := m
				fallback, label = &mm, "* (default)"
			}
		}
		rule := marginText(m)
		if toko.EmptyRule(m) {
			rule = "belum diisi"
			if m.Category != toko.DefaultCategory {
				empty++
			}
		}
		rows = append(rows, marginRow{ProductMargin: m, Label: label, Products: n, Rule: rule})
	}
	rank := func(category string) int {
		if _, ok := toko.StoreCategoryID(category); ok {
			return 0
		}
		if category == toko.DefaultCategory {
			return 1
		}
		return 2
	}
	sort.SliceStable(rows, func(i, j int) bool { return rank(rows[i].Category) < rank(rows[j].Category) })
	hasMargin := map[string]bool{}
	for _, m := range rules {
		if m.IsActive && !toko.EmptyRule(m) {
			hasMargin[strings.ToLower(m.Category)] = true
		}
	}
	catOpts := []string{}
	for _, pc := range catRows {
		if pc.IsActive {
			catOpts = append(catOpts, pc.Category)
		}
	}
	storeOpts := make([]storeOption, 0, len(cats))
	for _, x := range cats {
		storeOpts = append(storeOpts, storeOption{ID: x.ID, Name: x.Name, Products: storeCounts[x.ID]})
	}
	def := ""
	if fallback != nil && !toko.EmptyRule(*fallback) {
		def = marginText(*fallback)
	}
	return a.render(c, "admin/margin", "Margin", web.Map{
		"Provider": prov, "Rules": rows, "Cats": catRows, "CatOptions": catOpts, "TotalProducts": totalProducts,
		"Default": def, "Types": marginTypes, "HasMargin": hasMargin, "StoreCats": storeOpts, "AtCost": atCost, "Empty": empty,
	})
}

type storeOption struct {
	ID       int64
	Name     string
	Products int
}

type marginRow struct {
	models.ProductMargin
	Label    string
	Products int
	Rule     string
}

func marginText(m models.ProductMargin) string {
	switch m.MarginType {
	case toko.MarginPercentage:
		return "+" + ftoa(m.PercentageMargin) + "%"
	case toko.MarginMixed:
		return "+" + ftoa(m.PercentageMargin) + "% + Rp " + rupiah(float64(m.NominalMargin))
	}
	return "+Rp " + rupiah(float64(m.NominalMargin))
}

func (a *Admin) marginForm(c *web.Context) (Form, error) {
	f := Form{Title: "Edit Margin", Back: "/admin/margin", Fields: []Field{
		{Name: "provider", Type: "hidden", Value: "vipreseller"},
		{Name: "category", Label: "Kategori (* = default untuk kategori tanpa aturan)", Type: "text", Required: true},
		{Name: "margin_type", Label: "Tipe Margin", Type: "select", Options: []Opt{{"flat", "Flat (Rp)"}, {"percentage", "Persen (%)"}, {"mixed", "Campuran (% + Rp)"}}},
		{Name: "nominal_margin", Label: "Margin nominal (Rp)", Type: "number", Min: "0", Value: "0"},
		{Name: "percentage_margin", Label: "Margin persen (%)", Type: "number", Step: "any", Min: "0", Value: "0"},
		{Name: "sort_order", Label: "Urutan", Type: "number", Value: "0"},
		{Name: "is_active", Label: "Aktif", Type: "checkbox", Checked: true},
	}}
	m, err := find(c.Context(), a.margins(), idParam(c, "id"), "Margin tidak ditemukan")
	if err != nil {
		return f, web.Abort(http.StatusNotFound, "Margin tidak ditemukan")
	}
	f.Action = "/admin/margin/" + i64(m.ID)
	if id, ok := toko.StoreCategoryID(m.Category); ok {
		names, _, _, err := a.storeCats(c)
		if err != nil {
			return f, err
		}
		f.Title = "Edit Margin kategori " + storeName(names, id)
		f.Fields[1].Type, f.Fields[1].Label, f.Fields[1].Required = "hidden", "", false
	}
	vals := []string{m.Provider, m.Category, m.MarginType, i64(m.NominalMargin), ftoa(m.PercentageMargin), itoa(m.SortOrder)}
	for i, v := range vals {
		f.Fields[i].Value = v
	}
	f.Fields[6].Checked = m.IsActive
	f.Note = "Harga jual = harga beli provider + margin. Untuk kategori toko harga langsung dihitung ulang; selain itu tekan Hitung Ulang Harga di halaman Margin (atau tunggu sync 10 menit)."
	return f, nil
}

func (a *Admin) MarginForm(c *web.Context) error {
	f, err := a.marginForm(c)
	if err != nil {
		return err
	}
	return a.showForm(c, f, nil, nil)
}
