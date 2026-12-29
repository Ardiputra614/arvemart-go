package admin

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Produk (app/api/admin/products, lib/admin-products.ts).

var (
	productText = []string{"product_name", "category", "brand", "type", "product_type", "seller_name", "provider",
		"start_cut_off", "end_cut_off", "description", "gangguan_reason", "priority_provider", "alt_provider", "alt_sku_code"}
	// kolom teks NOT NULL: nilai kosong disimpan "" (Next menyimpan null
	// sehingga INSERT gagal).
	productNotNull = map[string]string{"product_name": "", "category": "", "brand": "", "type": "", "product_type": "prepaid",
		"seller_name": "", "provider": "vipreseller", "start_cut_off": "00:00", "end_cut_off": "00:00", "priority_provider": ""}
	productNums  = []string{"price", "selling_price", "admin", "commission", "stock", "retry_count", "max_retry", "retry_interval", "alt_price", "alt_selling_price"}
	productBools = []string{"buyer_product_status", "seller_product_status", "unlimited_stock", "multi", "is_active", "gangguan", "cut_off_manual"}
	hhmm         = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
	syncAliases  = map[string]string{"prepaid": toko.SyncPrepaid, "pulsa": toko.SyncPrepaid, "postpaid": toko.SyncPostpaid, "pasca": toko.SyncPostpaid,
		"pascabayar": toko.SyncPostpaid, "socialmedia": toko.SyncSocialMedia, "social-media": toko.SyncSocialMedia, "sosmed": toko.SyncSocialMedia,
		"gamefeature": toko.SyncGameFeature, "game-feature": toko.SyncGameFeature, "game": toko.SyncGameFeature, "streaming": toko.SyncGameFeature}
)

func (a *Admin) products() *database.Query[models.Product] {
	return database.For[models.Product](a.App.DB)
}

// productValues sama dengan buildProductPayload (field form "desc" = kolom description).
func productValues(in *Input) (map[string]any, *Err) {
	v := map[string]any{}
	for _, k := range productText {
		src := k
		if k == "description" && in.Has("desc") {
			src = "desc"
		}
		if !in.Has(src) {
			continue
		}
		s := in.Str(src)
		if def, notNull := productNotNull[k]; notNull {
			if s == "" {
				s = def
			}
			v[k] = s
		} else {
			v[k] = nilIfEmpty(s)
		}
	}
	if in.Has("buyer_sku_code") {
		v["buyer_sku_code"] = in.Str("buyer_sku_code")
	}
	if in.Has("slug") {
		v["slug"] = in.Str("slug")
	}
	for _, k := range productNums {
		if in.Has(k) {
			n := int64(in.Num(k))
			if k == "stock" {
				v[k] = strconv.FormatInt(n, 10)
			} else {
				v[k] = n
			}
		}
	}
	for _, k := range productBools {
		if in.Has(k) {
			v[k] = in.Truthy(k, false)
		}
	}
	for _, k := range []string{"start_cut_off", "end_cut_off"} {
		if s, ok := v[k].(string); ok && !hhmm.MatchString(s) {
			return nil, invalid1(k, "Format jam HH:MM, misalnya 23:00")
		}
	}
	for k, x := range v {
		if s, ok := x.(string); ok && len(s) > 255 && k != "description" && k != "gangguan_reason" {
			return nil, invalid1(k, "Maksimal 255 karakter")
		}
	}
	return v, nil
}

func (a *Admin) productQuery(c *web.Context) *database.Query[models.Product] {
	q := a.products()
	if s := strings.TrimSpace(c.Query("search")); s != "" {
		q = q.WhereContains(s, "product_name", "buyer_sku_code", "slug")
	}
	for _, k := range []string{"category", "product_type", "provider"} {
		if v := strings.TrimSpace(c.Query(k)); v != "" {
			q = q.Where(k, v)
		}
	}
	for _, k := range []string{"buyer_product_status", "seller_product_status", "gangguan"} {
		if v := strings.TrimSpace(c.Query(k)); v != "" {
			q = q.Where(k, v == "1" || v == "true")
		}
	}
	return q
}

func (a *Admin) listProducts(c *web.Context) (Out, error) {
	page := max(1, atoi(c.Query("page"), 1))
	limit := clamp(atoi(c.Query("limit"), 20), 1, 100)
	if atoi(c.Query("limit"), 20) < 1 {
		limit = 20
	}
	q := a.productQuery(c)
	total, err := q.Count(c.Context())
	if err != nil {
		return Out{}, err
	}
	rows, err := q.OrderBy("id").Limit(limit).Offset((page - 1) * limit).Get(c.Context())
	if err != nil {
		return Out{}, err
	}
	if rows == nil {
		rows = []models.Product{}
	}
	last := max(1, int((total+int64(limit)-1)/int64(limit)))
	return Out{Message: "Berhasil", Data: rows, Extra: web.Map{"meta": web.Map{"page": page, "limit": limit, "total": total, "total_page": last}}}, nil
}

func (a *Admin) createProduct(c *web.Context, in *Input) (Out, error) {
	name := in.Str("product_name")
	if name == "" {
		return Out{}, failOn(http.StatusBadRequest, "product_name", "product_name wajib diisi")
	}
	vals, e := productValues(in)
	if e != nil {
		return Out{}, e
	}
	sku, _ := vals["buyer_sku_code"].(string)
	if sku == "" {
		return Out{}, invalid1("buyer_sku_code", "Buyer SKU Code wajib diisi")
	}
	if n, err := a.products().Where("buyer_sku_code", sku).Count(c.Context()); err != nil || n > 0 {
		if err != nil {
			return Out{}, err
		}
		return Out{}, invalid1("buyer_sku_code", "Buyer SKU Code sudah dipakai produk lain")
	}
	p := models.Product{ProductName: name, ProductType: "prepaid", Provider: "vipreseller", BuyerProductStatus: true, SellerProductStatus: true,
		IsActive: true, Stock: "0", MinQuantity: 1, MaxQuantity: 1, StartCutOff: "00:00", EndCutOff: "00:00", MaxRetry: 3, RetryInterval: 5}
	setProduct(&p, vals)
	if p.Slug == "" {
		p.Slug = toko.Slug(name)
	}
	if err := a.products().Create(c.Context(), &p); err != nil {
		return Out{}, err
	}
	return Out{Status: http.StatusCreated, Message: "Produk berhasil ditambahkan", Data: p}, nil
}

// setProduct menyalin nilai form ke model (untuk INSERT).
func setProduct(p *models.Product, v map[string]any) {
	s := func(k string) string { x, _ := v[k].(string); return x }
	sp := func(k string) *string {
		if x, ok := v[k].(string); ok {
			return &x
		}
		return nil
	}
	n := func(k string) int64 { x, _ := v[k].(int64); return x }
	b := func(k string, def bool) bool {
		if x, ok := v[k].(bool); ok {
			return x
		}
		return def
	}
	for _, k := range []string{"product_name", "category", "brand", "type", "product_type", "seller_name", "provider", "start_cut_off", "end_cut_off", "priority_provider", "buyer_sku_code", "slug"} {
		if _, ok := v[k]; !ok {
			continue
		}
		val := s(k)
		switch k {
		case "product_name":
			p.ProductName = val
		case "category":
			p.Category = val
		case "brand":
			p.Brand = val
		case "type":
			p.Type = val
		case "product_type":
			p.ProductType = val
		case "seller_name":
			p.SellerName = val
		case "provider":
			p.Provider = val
		case "start_cut_off":
			p.StartCutOff = val
		case "end_cut_off":
			p.EndCutOff = val
		case "priority_provider":
			p.PriorityProvider = val
		case "buyer_sku_code":
			p.BuyerSKUCode = val
		case "slug":
			p.Slug = val
		}
	}
	p.Description, p.GangguanReason, p.AltProvider, p.AltSKUCode = sp("description"), sp("gangguan_reason"), sp("alt_provider"), sp("alt_sku_code")
	p.Price, p.SellingPrice, p.Admin, p.Commission = n("price"), n("selling_price"), n("admin"), n("commission")
	if st, ok := v["stock"].(string); ok {
		p.Stock = st
	}
	if _, ok := v["retry_count"]; ok {
		p.RetryCount = int(n("retry_count"))
	}
	if _, ok := v["max_retry"]; ok {
		p.MaxRetry = int(n("max_retry"))
	}
	if _, ok := v["retry_interval"]; ok {
		p.RetryInterval = int(n("retry_interval"))
	}
	if _, ok := v["alt_price"]; ok {
		x := n("alt_price")
		p.AltPrice = &x
	}
	if _, ok := v["alt_selling_price"]; ok {
		x := n("alt_selling_price")
		p.AltSellingPrice = &x
	}
	p.BuyerProductStatus, p.SellerProductStatus = b("buyer_product_status", p.BuyerProductStatus), b("seller_product_status", p.SellerProductStatus)
	p.UnlimitedStock, p.Multi = b("unlimited_stock", p.UnlimitedStock), b("multi", p.Multi)
	p.IsActive, p.Gangguan = b("is_active", p.IsActive), b("gangguan", p.Gangguan)
	p.CutOffManual = b("cut_off_manual", p.CutOffManual) || p.StartCutOff != p.EndCutOff
}

func (a *Admin) updateProduct(c *web.Context, in *Input) (Out, error) {
	p, err := find(c.Context(), a.products(), idParam(c, "id"), "Produk tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	vals, e := productValues(in)
	if e != nil {
		return Out{}, e
	}
	if len(vals) == 0 {
		return Out{}, fail(http.StatusBadRequest, "Tidak ada data untuk diperbarui")
	}
	if sku, ok := vals["buyer_sku_code"].(string); ok {
		if sku == "" {
			return Out{}, invalid1("buyer_sku_code", "Buyer SKU Code wajib diisi")
		}
		if n, _ := a.products().Where("buyer_sku_code", sku).Where("id", "!=", p.ID).Count(c.Context()); n > 0 {
			return Out{}, invalid1("buyer_sku_code", "Buyer SKU Code sudah dipakai produk lain")
		}
	}
	// Jam yang diganti admin otomatis menjadi manual, supaya tidak tertimpa
	// sinkron walau kotaknya lupa dicentang.
	for k, lama := range map[string]string{"start_cut_off": p.StartCutOff, "end_cut_off": p.EndCutOff} {
		if s, ok := vals[k].(string); ok && s != lama {
			vals["cut_off_manual"] = true
		}
	}
	if slug, ok := vals["slug"].(string); ok && slug == "" {
		vals["slug"] = p.Slug
	}
	if _, err := a.products().Where("id", p.ID).Update(c.Context(), vals); err != nil {
		return Out{}, err
	}
	fresh, err := a.products().Find(c.Context(), p.ID)
	return Out{Message: "Produk berhasil diperbarui", Data: fresh}, err
}

// deleteProduct menghapus permanen (tabel products tanpa deleted_at;
// transaksi menyimpan salinan nama dan SKU, jadi riwayat tetap utuh).
func (a *Admin) deleteProduct(c *web.Context, _ *Input) (Out, error) {
	p, err := find(c.Context(), a.products(), idParam(c, "id"), "Produk tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	if _, err := a.products().Where("id", p.ID).Delete(c.Context()); err != nil {
		return Out{}, err
	}
	return Out{Message: "Produk berhasil dihapus", NoData: true}, nil
}

func (a *Admin) productPriority(c *web.Context, in *Input) (Out, error) {
	prov := in.Str("priority_provider")
	if prov == "" {
		return Out{}, fail(http.StatusBadRequest, "priority_provider wajib diisi")
	}
	if !slices.Contains(providerNames, prov) {
		return Out{}, fail(http.StatusBadRequest, "priority_provider harus salah satu dari: vipreseller, digiflazz")
	}
	p, err := find(c.Context(), a.products(), idParam(c, "id"), "Produk tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	if _, err := a.products().Where("id", p.ID).Update(c.Context(), map[string]any{"priority_provider": prov}); err != nil {
		return Out{}, err
	}
	fresh, err := a.products().Find(c.Context(), p.ID)
	return Out{Message: "Priority provider diperbarui", Data: fresh}, err
}

// syncProducts memanggil toko.SyncProducts (logika yang sama dengan jadwal
// 10 menit). type dan provider dari query string seperti Next; form
// halaman mengirimnya lewat body.
func (a *Admin) syncProducts(c *web.Context, in *Input) (Out, error) {
	raw := c.Query("type")
	if raw == "" {
		raw = in.Str("type")
	}
	if raw == "" {
		raw = "prepaid"
	}
	t, ok := syncAliases[strings.ToLower(strings.TrimSpace(raw))]
	if !ok {
		return Out{}, fail(http.StatusBadRequest, "type harus salah satu dari: "+strings.Join(toko.SyncTypes, ", "))
	}
	if !toko.SyncTypeEnabled(t) {
		msg := "Sinkronisasi " + t + " sedang dinonaktifkan"
		if t == toko.SyncPostpaid {
			msg = "Fitur pascabayar belum diaktifkan di akun VIP-Reseller. Set VIP_RESELLER_POSTPAID_ENABLED=1 setelah fitur diaktifkan."
		}
		return Out{}, fail(http.StatusConflict, msg)
	}
	prov := c.Query("provider")
	if prov == "" {
		prov = in.Str("provider")
	}
	prov = toko.NormalizeProvider(prov)
	if !toko.ProviderActive(c.Context(), a.App.DB, prov) {
		return Out{}, fail(http.StatusConflict, fmt.Sprintf("Provider %q tidak aktif atau belum terdaftar, sync dilewati", prov))
	}
	r := a.Svc.SyncProducts(context.WithoutCancel(c.Context()), t, prov)
	a.audit(c, AuditProductSync, "product", t, nil, nil, web.Map{"ok": r.OK, "message": r.Message, "provider": prov})
	if !r.OK {
		status := http.StatusBadGateway
		if strings.Contains(r.Message, "belum dikonfigurasi") {
			status = http.StatusServiceUnavailable
		}
		return Out{}, fail(status, r.Message)
	}
	return Out{Message: r.Message, Data: r.Data}, nil
}

// productCategories adalah daftar kategori produk untuk filter.
func (a *Admin) productCategories(c *web.Context) []string {
	rows, err := a.App.DB.Query(c.Context(), "SELECT DISTINCT category FROM products WHERE category <> '' ORDER BY category")
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if rows.Scan(&s) == nil {
			out = append(out, s)
		}
	}
	return out
}

func provLabel(p string) (string, string) {
	switch p {
	case "vipreseller":
		return "VIP", "amber"
	case toko.ProviderAidiPay:
		return "AidiPay", "green"
	}
	return "Digiflazz", "blue"
}

func (a *Admin) ProductsPage(c *web.Context) error {
	page := max(1, atoi(c.Query("page"), 1))
	const per = 20
	q := a.productQuery(c)
	total, err := q.Count(c.Context())
	if err != nil {
		return err
	}
	rows, err := q.OrderBy("id").Limit(per).Offset((page - 1) * per).Get(c.Context())
	if err != nil {
		return err
	}
	cats := opts(a.productCategories(c)...)
	status := []Opt{{"true", "Active"}, {"false", "Inactive"}}
	l := List{Title: "Product Management", Subtitle: "PPOB Product Dashboard",
		Note: "Sync otomatis berjalan tiap 10 menit selama provider vipreseller aktif. Harga jual mengikuti aturan margin per kategori. Joki tidak di-import karena belum mendukung additional_data.",
		Buttons: []Action{
			{Label: "Sync Prepaid VIP", URL: "/admin/products/sync", Post: true, Tone: "warn", Fields: map[string]string{"type": "prepaid", "provider": "vipreseller"}},
		},
		Filters: []Filter{
			{Name: "search", Label: "Search...", Value: c.Query("search")},
			{Name: "product_type", Label: "Product Type", Type: "select", Value: c.Query("product_type"), Options: []Opt{{"prepaid", "Prepaid"}, {"postpaid", "Postpaid"}, {"socialmedia", "Sosmed"}, {"gamefeature", "Game & Streaming"}}},
			{Name: "category", Label: "Semua Kategori", Type: "select", Value: c.Query("category"), Options: cats},
			{Name: "provider", Label: "Semua Provider", Type: "select", Value: c.Query("provider"), Options: []Opt{{"digiflazz", "Digiflazz"}, {"vipreseller", "VIP-Reseller"}, {"aidipay", "AidiPay"}}},
			{Name: "buyer_product_status", Label: "Buyer Status", Type: "select", Value: c.Query("buyer_product_status"), Options: status},
			{Name: "seller_product_status", Label: "Seller Status", Type: "select", Value: c.Query("seller_product_status"), Options: status},
			{Name: "gangguan", Label: "Status Gangguan", Type: "select", Value: c.Query("gangguan"), Options: []Opt{{"true", "Gangguan"}, {"false", "Normal"}}},
		},
		FilterAction: "/admin/products",
		Heads:        []string{"Product", "Category", "Brand", "Type", "Price", "Status", "Action"},
		Pager:        pager(c, "/admin/products", page, per, total)}
	if toko.SyncTypeEnabled(toko.SyncPostpaid) {
		l.Buttons = append(l.Buttons, Action{Label: "Sync Pasca VIP", URL: "/admin/products/sync", Post: true, Tone: "warn", Fields: map[string]string{"type": "postpaid", "provider": "vipreseller"}})
	} else {
		l.Note += " Pasca disembunyikan sampai fitur diaktifkan di akun VIP."
	}
	l.Buttons = append(l.Buttons,
		Action{Label: "Sync Sosmed VIP", URL: "/admin/products/sync", Post: true, Tone: "warn", Fields: map[string]string{"type": "socialmedia", "provider": "vipreseller"}},
		Action{Label: "Sync Game & Streaming VIP", URL: "/admin/products/sync", Post: true, Tone: "warn", Fields: map[string]string{"type": "gamefeature", "provider": "vipreseller"}},
		Action{Label: "+ Add Product", URL: "/admin/products/new", Tone: "dark"})
	if a.Svc.AidiPay().Configured() {
		l.Buttons = append([]Action{{Label: "Sync PPOB AidiPay", URL: "/admin/products/sync", Post: true, Tone: "warn", Fields: map[string]string{"type": "prepaid", "provider": toko.ProviderAidiPay}}}, l.Buttons...)
	}
	back := url.QueryEscape(c.Request.URL.RequestURI())
	for _, p := range rows {
		prov, tone := provLabel(p.Provider)
		cell := Cell{Text: p.ProductName, Sub: p.BuyerSKUCode, Extra: []Badge{{prov, tone}}}
		if alt := deref(p.AltProvider); alt != "" {
			l2, t2 := provLabel(alt)
			cell.Extra = append(cell.Extra, Badge{"Alt: " + l2, t2})
		}
		gang := Badge{"Normal", "green"}
		if p.Gangguan {
			gang = Badge{"Gangguan", "orange"}
		}
		buyer, seller := Badge{"Buyer", "green"}, Badge{"Seller", "blue"}
		if !p.BuyerProductStatus {
			buyer.Tone = "red"
		}
		if !p.SellerProductStatus {
			seller.Tone = "gray"
		}
		statusCell := Cell{Extra: []Badge{buyer, seller, gang}}
		if !p.IsActive {
			statusCell.Extra = append(statusCell.Extra, Badge{"Nonaktif", "red"})
		}
		if p.Gangguan {
			statusCell.Sub = deref(p.GangguanReason)
		}
		acts := []Action{}
		if alt := deref(p.AltProvider); alt != "" {
			next := alt
			if cur := p.PriorityProvider; cur == alt {
				next = p.Provider
			}
			nl, _ := provLabel(next)
			acts = append(acts, Action{Label: "Prioritas: " + nl, URL: "/admin/products/" + i64(p.ID) + "/priority", Post: true, Fields: map[string]string{"priority_provider": next, "back": c.Request.URL.RequestURI()}})
		}
		acts = append(acts,
			Action{Label: "Edit", URL: editURL("/admin/products", p.ID) + "?back=" + back, Tone: "warn"},
			Action{Label: "Delete", URL: "/admin/products/" + i64(p.ID) + "/delete", Post: true, Tone: "danger", Confirm: "Hapus produk " + p.ProductName + "?", Fields: map[string]string{"back": c.Request.URL.RequestURI()}})
		l.Rows = append(l.Rows, Row{
			Cells:   []Cell{cell, {Text: p.Category}, {Text: p.Brand}, {Text: p.ProductType}, {Text: "Rp " + rupiah(float64(p.SellingPrice)), Sub: "Modal Rp " + rupiah(float64(p.Price))}, statusCell},
			Actions: acts,
		})
	}
	return a.render(c, "admin/list", "Products", web.Map{"List": l})
}

func (a *Admin) productForm(c *web.Context) (Form, error) {
	types := []Opt{{"prepaid", "Prepaid"}, {"postpaid", "Postpaid"}, {"socialmedia", "Sosmed"}, {"gamefeature", "Game & Streaming"}}
	provs := []Opt{{"vipreseller", "VIP-Reseller"}, {"digiflazz", "Digiflazz"}, {"aidipay", "AidiPay"}}
	altProvs := append([]Opt{{"", "Tidak ada"}}, provs...)
	f := Form{Title: "Create Product", Action: "/admin/products", Back: backParam(c, "/admin/products"), Fields: []Field{
		{Name: "product_name", Label: "Product Name", Type: "text", Required: true},
		{Name: "slug", Label: "Slug", Type: "text", Value: c.Query("slug"), Help: "Sama dengan slug layanan supaya produk tampil di halaman /{slug}. Lebih mudah lewat Service > Produk."},
		{Name: "category", Label: "Category", Type: "text"},
		{Name: "brand", Label: "Brand", Type: "text"},
		{Name: "type", Label: "Type", Type: "text"},
		{Name: "seller_name", Label: "Seller Name", Type: "text"},
		{Name: "buyer_sku_code", Label: "Buyer SKU Code", Type: "text", Required: true},
		{Name: "product_type", Label: "Product Type", Type: "select", Options: types, Value: "prepaid"},
		{Name: "provider", Label: "Provider", Type: "select", Options: provs, Value: "vipreseller"},
		{Name: "price", Label: "Price (harga beli)", Type: "number", Min: "0", Value: "0"},
		{Name: "selling_price", Label: "Selling Price", Type: "number", Min: "0", Value: "0", Help: "Sync dan hitung ulang margin menimpa harga ini"},
		{Name: "stock", Label: "Stock", Type: "number", Value: "0"},
		{Name: "start_cut_off", Label: "Start Cut Off", Type: "time", Value: "00:00"},
		{Name: "end_cut_off", Label: "End Cut Off", Type: "time", Value: "00:00", Help: "00:00 - 00:00 berarti tanpa cut off. Jam yang kamu ganti tidak ditimpa sinkron VIP."},
		{Name: "retry_count", Label: "Retry Count", Type: "number", Value: "0"},
		{Name: "max_retry", Label: "Max Retry", Type: "number", Value: "3"},
		{Name: "retry_interval", Label: "Retry Interval", Type: "number", Value: "5"},
		{Name: "alt_provider", Label: "Provider cadangan", Type: "select", Options: altProvs},
		{Name: "alt_sku_code", Label: "SKU cadangan", Type: "text", Help: "Kode produk yang sama di provider cadangan, persis seperti di daftar produk (AidiPay diawali AP-)"},
		{Name: "priority_provider", Label: "Prioritas provider", Type: "select", Options: append([]Opt{{"", "Ikuti menu Provider"}}, provs...), Help: "Dipakai bila Provider cadangan diisi"},
		{Name: "desc", Label: "Description", Type: "textarea", Rows: 3},
		{Name: "gangguan_reason", Label: "Alasan gangguan", Type: "textarea", Rows: 2, Placeholder: "Isi alasan gangguan (contoh: Seller product tidak tersedia)"},
		{Name: "buyer_product_status", Label: "Buyer Active", Type: "checkbox", Checked: true},
		{Name: "seller_product_status", Label: "Seller Active", Type: "checkbox", Checked: true},
		{Name: "unlimited_stock", Label: "Unlimited Stock", Type: "checkbox"},
		{Name: "multi", Label: "Multi", Type: "checkbox"},
		{Name: "is_active", Label: "Is Active", Type: "checkbox", Checked: true},
		{Name: "gangguan", Label: "Gangguan", Type: "checkbox"},
		{Name: "cut_off_manual", Label: "Jam cut off manual (hapus centang untuk ikut VIP lagi)", Type: "checkbox"},
		{Name: "back", Type: "hidden", Value: backParam(c, "/admin/products")},
	}}
	if id := idParam(c, "id"); id > 0 {
		p, err := find(c.Context(), a.products(), id, "Produk tidak ditemukan")
		if err != nil {
			return f, web.Abort(http.StatusNotFound, "Produk tidak ditemukan")
		}
		f.Title, f.Action = "Edit Product", "/admin/products/"+i64(p.ID)
		vals := []string{p.ProductName, p.Slug, p.Category, p.Brand, p.Type, p.SellerName, p.BuyerSKUCode, p.ProductType, p.Provider,
			i64(p.Price), i64(p.SellingPrice), p.Stock, p.StartCutOff, p.EndCutOff, itoa(p.RetryCount), itoa(p.MaxRetry), itoa(p.RetryInterval),
			deref(p.AltProvider), deref(p.AltSKUCode), p.PriorityProvider, deref(p.Description), deref(p.GangguanReason)}
		for i, v := range vals {
			f.Fields[i].Value = v
		}
		checks := []bool{p.BuyerProductStatus, p.SellerProductStatus, p.UnlimitedStock, p.Multi, p.IsActive, p.Gangguan, p.CutOffManual}
		for i, b := range checks {
			f.Fields[22+i].Checked = b
		}
		f.Subtitle = "Terakhir sync: " + tanggal(p.LastSyncAt)
	}
	return f, nil
}

// backParam adalah halaman kembali (hanya path lokal /admin/...).
func backParam(c *web.Context, def string) string {
	b := c.Query("back")
	if b == "" {
		b = c.Request.PostFormValue("back")
	}
	if strings.HasPrefix(b, "/admin/") && !strings.HasPrefix(b, "//") && web.IsLocalPath(b) {
		return b
	}
	return def
}

func (a *Admin) ProductForm(c *web.Context) error {
	f, err := a.productForm(c)
	if err != nil {
		return err
	}
	return a.showForm(c, f, nil, nil)
}
