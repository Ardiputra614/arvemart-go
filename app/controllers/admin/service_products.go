package admin

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Produk per layanan. Halaman toko /{slug} menampilkan produk yang slug-nya
// sama dengan slug layanan, sedangkan hasil sync memakai slug nama produk.
// Di sini admin membuat layanan dulu, lalu memasukkan produk ke dalamnya.

// batasCalon membatasi daftar pilihan supaya halaman tetap ringan di HP.
const batasCalon = 300

// postedIDs membaca semua nilai product_id dari form (atau array JSON).
func postedIDs(c *web.Context, in *Input) []any {
	var raw []string
	if vs := c.Request.PostForm["product_id"]; len(vs) > 0 {
		raw = vs
	} else if arr, ok := in.Body["product_id"].([]any); ok {
		for _, v := range arr {
			raw = append(raw, fmt.Sprint(v))
		}
	}
	var ids []any
	for _, s := range raw {
		if n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil && n > 0 && !slices.Contains(ids, any(n)) {
			ids = append(ids, n)
		}
	}
	return ids
}

func (a *Admin) linkTarget(c *web.Context, in *Input) (models.Service, []models.Product, error) {
	s, err := find(c.Context(), a.services(), idParam(c, "id"), "Service tidak ditemukan")
	if err != nil {
		return s, nil, err
	}
	ids := postedIDs(c, in)
	if len(ids) == 0 {
		return s, nil, invalid1("product_id", "Pilih minimal satu produk")
	}
	if len(ids) > batasCalon {
		return s, nil, invalid1("product_id", "Terlalu banyak produk sekaligus")
	}
	rows, err := a.products().WhereIn("id", ids...).Get(c.Context())
	return s, rows, err
}

// linkProducts memasukkan produk terpilih ke layanan (slug = slug layanan).
func (a *Admin) linkProducts(c *web.Context, in *Input) (Out, error) {
	s, rows, err := a.linkTarget(c, in)
	if err != nil {
		return Out{}, err
	}
	var ids []any
	for _, p := range rows {
		ids = append(ids, p.ID)
	}
	if len(ids) == 0 {
		return Out{}, notFound("Produk tidak ditemukan")
	}
	if _, err := a.products().WhereIn("id", ids...).Update(c.Context(), map[string]any{"slug": s.Slug}); err != nil {
		return Out{}, err
	}
	a.audit(c, AuditProductService, "service", s.ID, nil, web.Map{"slug": s.Slug, "product_id": ids}, nil)
	if err := a.reprice(c, "id", ids...); err != nil {
		return Out{}, err
	}
	return Out{Message: fmt.Sprintf("%d produk dimasukkan ke %s", len(ids), s.Name), NoData: true}, nil
}

// unlinkProducts mengeluarkan produk dari layanan: slug kembali dari nama produk.
func (a *Admin) unlinkProducts(c *web.Context, in *Input) (Out, error) {
	s, rows, err := a.linkTarget(c, in)
	if err != nil {
		return Out{}, err
	}
	var done []any
	slugs := map[int64]map[string]any{}
	for _, p := range rows {
		if p.Slug != s.Slug {
			continue
		}
		slug := toko.Slug(p.ProductName)
		if slug == "" || slug == s.Slug {
			slug = strings.Trim(slug+"-"+toko.Slug(p.BuyerSKUCode), "-")
		}
		slugs[p.ID] = map[string]any{"slug": slug}
		done = append(done, p.ID)
	}
	if _, err := a.products().UpdateMany(c.Context(), slugs); err != nil {
		return Out{}, err
	}
	a.audit(c, AuditProductService, "service", s.ID, web.Map{"slug": s.Slug, "product_id": done}, nil, nil)
	if len(done) > 0 {
		if err := a.reprice(c, "id", done...); err != nil {
			return Out{}, err
		}
	}
	return Out{Message: fmt.Sprintf("%d produk dikeluarkan dari %s", len(done), s.Name), NoData: true}, nil
}

// serviceProduct adalah satu baris di halaman produk layanan.
type serviceProduct struct {
	ID                         int64
	Name, SKU, Brand, Category string
	Price, Elsewhere           string
	Hidden                     bool
}

// ServiceProductsPage: GET /admin/services/{id}/products.
func (a *Admin) ServiceProductsPage(c *web.Context) error {
	ctx := c.Context()
	s, err := find(ctx, a.services(), idParam(c, "id"), "Service tidak ditemukan")
	if err != nil {
		return web.Abort(404, "Service tidak ditemukan")
	}
	services, err := a.services().Get(ctx)
	if err != nil {
		return err
	}
	names := map[string]string{}
	for _, x := range services {
		names[x.Slug] = x.Name
	}
	row := func(p models.Product) serviceProduct {
		v := serviceProduct{ID: p.ID, Name: p.ProductName, SKU: p.BuyerSKUCode, Brand: p.Brand, Category: p.Category,
			Price:  "Rp " + rupiah(float64(p.SellingPrice)),
			Hidden: !p.IsActive || !p.BuyerProductStatus || !p.SellerProductStatus}
		if p.Slug != s.Slug {
			v.Elsewhere = names[p.Slug]
		}
		return v
	}

	members, err := a.products().Where("slug", s.Slug).OrderBy("selling_price").OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}
	slices.SortStableFunc(members, func(a, b models.Product) int { return cmp.Compare(toko.UrutanSeluler(a), toko.UrutanSeluler(b)) })

	// Tanpa filter apa pun, cari dengan nama layanan supaya yang cocok langsung muncul.
	query := c.Request.URL.Query()
	search, brand := strings.TrimSpace(query.Get("q")), query.Get("brand")
	if !query.Has("q") && !query.Has("brand") {
		search = s.Name
	}
	q := a.products().Where("slug", "!=", s.Slug)
	if search != "" {
		q = q.WhereContains(search, "product_name", "brand", "category", "buyer_sku_code")
	}
	if brand != "" {
		q = q.Where("brand", brand)
	}
	total, err := q.Count(ctx)
	if err != nil {
		return err
	}
	found, err := q.OrderBy("brand").OrderBy("selling_price").OrderBy("id").Limit(batasCalon).Get(ctx)
	if err != nil {
		return err
	}

	all, err := a.products().Select("id", "brand").Get(ctx)
	if err != nil {
		return err
	}
	var brands []string
	for _, p := range all {
		if p.Brand != "" && p.Brand != "-" && !slices.Contains(brands, p.Brand) {
			brands = append(brands, p.Brand)
		}
	}
	slices.Sort(brands)

	data := web.Map{"Service": s, "Base": "/admin/services/" + i64(s.ID) + "/products",
		"Search": search, "Brand": brand, "Brands": brands, "Total": total, "Limit": batasCalon}
	var in, out []serviceProduct
	for _, p := range members {
		in = append(in, row(p))
	}
	for _, p := range found {
		out = append(out, row(p))
	}
	data["Members"], data["Found"] = in, out
	return a.render(c, "admin/service-products", "Produk "+s.Name, data)
}

// reprice menghitung ulang harga produk yang baru pindah layanan atau
// kategori toko (hanya berpengaruh bila ada margin per kategori toko).
func (a *Admin) reprice(c *web.Context, column string, values ...any) error {
	return toko.RepriceStore(c.Context(), a.App.DB, func(q *database.Query[models.Product]) *database.Query[models.Product] {
		return q.WhereIn(column, values...)
	})
}

// repriceStore: seperti reprice, untuk perubahan banyak layanan sekaligus.
func (a *Admin) repriceStore(c *web.Context) error {
	return toko.RepriceStore(c.Context(), a.App.DB, func(q *database.Query[models.Product]) *database.Query[models.Product] {
		return q
	})
}

// slugCounts menghitung produk per slug untuk daftar layanan.
func (a *Admin) slugCounts(c *web.Context) (map[string]int, error) {
	rows, err := a.products().Select("id", "slug").Get(c.Context())
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for _, p := range rows {
		out[p.Slug]++
	}
	return out, nil
}
