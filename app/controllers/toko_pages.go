package controllers

import (
	"bytes"
	"cmp"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/seo"
	"github.com/Ardiputra614/arves-go/validate"
	"github.com/Ardiputra614/arves-go/web"
	qrcode "github.com/skip2/go-qrcode"

	"arvemart-go/app/konten"
	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// TokoPages merender halaman pembeli: layanan, pascabayar, cek transaksi,
// riwayat dan detail transaksi.
type TokoPages struct {
	App *foundation.App
	Svc *toko.Service
	API TokoAPI
}

// ProductGroup adalah satu tab produk (kategori produk).
type ProductGroup struct {
	Name, Key string
	Products  []ProductView
}

// ProductView adalah satu kartu produk.
type ProductView struct {
	ID        int64
	Name      string
	Price     int64
	Type      string // tipe katalog: prepaid, gamefeature, socialmedia
	Kind      string // jenis dari provider: pulsa-reguler, paket-internet, Umum
	Min, Max  int
	Available bool
	Bill      bool // tagihan: harganya dari cek tagihan
	// CutStart dan CutEnd diisi bila produk punya jam cut off (HH:MM).
	CutStart, CutEnd string
	// Note adalah keterangan produk dari katalog, kosong bila tidak ada.
	Note string
}

// ProductSection adalah bagian berjudul di dalam satu kelompok produk.
type ProductSection struct {
	Title    string
	Products []ProductView
}

// specialRe mengenali item yang bukan mata uang game (pass dan keanggotaan)
// dari nama produknya. Hanya mengatur judul, tidak mengubah pesanan.
var specialRe = regexp.MustCompile(`(?i)\b(pass|membership|member|starlight)\b`)

// typeTitles adalah judul untuk jenis produk dari provider yang namanya perlu
// diperjelas; jenis lain memakai namanya sendiri.
var typeTitles = map[string]string{"pulsa-reguler": "Pulsa", "paket-internet": "Paket Data", "token-pln": "Token PLN"}

// typeTitle adalah judul bagian dari jenis produk provider, kosong bila
// jenisnya tidak menyebut apa-apa ("Umum").
func typeTitle(t string) string {
	key := strings.ToLower(strings.TrimSpace(t))
	if key == "" || key == "-" || key == "umum" {
		return ""
	}
	if v, ok := typeTitles[key]; ok {
		return v
	}
	words := strings.Fields(strings.NewReplacer("-", " ", "_", " ").Replace(key))
	for i, w := range words {
		r, n := utf8.DecodeRuneInString(w)
		words[i] = string(unicode.ToUpper(r)) + w[n:]
	}
	return strings.Join(words, " ")
}

// byType membagi produk per jenis (pulsa, paket data, dan seterusnya), bila
// ada lebih dari satu jenis. Pulsa dulu, lalu paket data, lalu menurut abjad.
func (g ProductGroup) byType() []ProductSection {
	var out []ProductSection
	idx := map[string]int{}
	for _, p := range g.Products {
		title := typeTitle(p.Kind)
		if title == "" {
			title = "Lainnya"
		}
		i, ok := idx[title]
		if !ok {
			i = len(out)
			idx[title] = i
			out = append(out, ProductSection{Title: title})
		}
		out[i].Products = append(out[i].Products, p)
	}
	if len(out) < 2 {
		return nil
	}
	rank := func(t string) int {
		switch t {
		case "Pulsa":
			return 0
		case "Paket Data":
			return 1
		case "Lainnya":
			return 3
		}
		return 2
	}
	slices.SortStableFunc(out, func(a, b ProductSection) int {
		return cmp.Or(cmp.Compare(rank(a.Title), rank(b.Title)), cmp.Compare(a.Title, b.Title))
	})
	return out
}

// Sections membagi satu kelompok menjadi bagian berjudul: per jenis produk
// dari provider, atau item spesial dan top up biasa. Bila hanya ada satu
// jenis, hasilnya satu bagian tanpa judul.
func (g ProductGroup) Sections() []ProductSection {
	if s := g.byType(); s != nil {
		return s
	}
	var special, plain []ProductView
	for _, p := range g.Products {
		if specialRe.MatchString(p.Name) {
			special = append(special, p)
		} else {
			plain = append(plain, p)
		}
	}
	if len(special) == 0 || len(plain) == 0 {
		return []ProductSection{{Products: g.Products}}
	}
	return []ProductSection{{Title: "Item Spesial", Products: special}, {Title: "Top Up", Products: plain}}
}

// MethodGroup adalah satu jenis metode pembayaran (akordion).
type MethodGroup struct {
	Type, Label string
	Methods     []models.PaymentMethod
}

// methodLabel sama dengan formatType di halaman layanan Next.
func methodLabel(t string) string {
	switch strings.ToLower(t) {
	case "bank_transfer":
		return "Virtual Account"
	case "cc":
		return "Credit Card"
	case "ewallet":
		return "E-Wallet"
	case "cstore":
		return "Retail Outlet"
	case "qris":
		return "QRIS"
	}
	return t
}

func groupMethods(ms []models.PaymentMethod) []MethodGroup {
	var out []MethodGroup
	idx := map[string]int{}
	for _, m := range ms {
		t := m.Type
		if t == "" {
			t = "Lainnya"
		}
		i, ok := idx[t]
		if !ok {
			i = len(out)
			idx[t] = i
			out = append(out, MethodGroup{Type: t, Label: methodLabel(t)})
		}
		out[i].Methods = append(out[i].Methods, m)
	}
	// QRIS dan e-wallet dulu (paling sering dipakai); kelompok pertama terbuka.
	slices.SortStableFunc(out, func(a, b MethodGroup) int { return methodRank(a.Type) - methodRank(b.Type) })
	return out
}

func methodRank(t string) int {
	switch strings.ToLower(t) {
	case "qris":
		return 0
	case "ewallet":
		return 1
	case "bank_transfer":
		return 2
	case "cstore":
		return 3
	}
	return 4
}

// groupProducts membuat satu kelompok per kategori produk. Nama yang hanya
// beda huruf besar atau spasi dianggap sama, karena tampilnya sama.
func groupProducts(ps []models.Product) []ProductGroup {
	var out []ProductGroup
	idx := map[string]int{}
	for _, p := range ps {
		cat := strings.Join(strings.Fields(p.Category), " ")
		if cat == "" {
			cat = "lainnya"
		}
		name := strings.ToUpper(cat)
		if toko.UrutanSeluler(p) == 1 {
			name = "PULSA TRANSFER"
		}
		i, ok := idx[name]
		if !ok {
			i = len(out)
			idx[name] = i
			out = append(out, ProductGroup{Name: name, Key: "tab-" + strconv.Itoa(i)})
		}
		cs, ce := "", ""
		if p.StartCutOff != p.EndCutOff {
			cs, ce = p.StartCutOff, p.EndCutOff
		}
		label := p.ProductName
		if toko.IsBill(p) {
			label = toko.NamaTagihan(label) // produk lama yang belum disinkronkan ulang
		}
		out[i].Products = append(out[i].Products, ProductView{CutStart: cs, CutEnd: ce, Note: toko.ProductNote(p.Description, p.ProductName),
			ID: p.ID, Name: label, Price: p.SellingPrice, Type: p.ProductType, Kind: p.Type,
			Min: max(1, p.MinQuantity), Max: max(1, p.MinQuantity, p.MaxQuantity), Available: toko.Sellable(p), Bill: toko.IsBill(p),
		})
	}
	return out
}

// regionGroups menyusun ulang kelompok menjadi satu per wilayah, bila ada
// kelompok yang menyebut wilayahnya dan hasilnya lebih dari satu judul.
// Kelompok tanpa wilayah tetap memakai namanya sendiri (wilayah tidak pernah
// ditebak). Selain itu nil, supaya halaman tetap memakai tab biasa.
func regionGroups(groups []ProductGroup) []ProductGroup {
	var out []ProductGroup
	idx, region := map[string]int{}, map[string]bool{}
	for _, g := range groups {
		_, title, ok := toko.SplitRegion(g.Name)
		if !ok {
			title = g.Name
		}
		i, seen := idx[title]
		if !seen {
			i = len(out)
			idx[title], region[title] = i, ok
			out = append(out, ProductGroup{Name: title, Key: g.Key})
		}
		out[i].Products = append(out[i].Products, g.Products...)
	}
	if !slices.Contains(slices.Collect(maps.Values(region)), true) {
		return nil
	}
	if len(out) < 2 {
		return nil
	}
	for _, g := range out {
		slices.SortStableFunc(g.Products, func(a, b ProductView) int { return cmp.Compare(a.Price, b.Price) })
	}
	// Nominal utama (tanpa wilayah) dan yang berlaku di semua wilayah dulu.
	rank := func(g ProductGroup) int {
		switch {
		case !region[g.Name]:
			return 0
		case g.Name == "All Region":
			return 1
		case g.Name == "Region Global":
			return 2
		}
		return 3
	}
	slices.SortStableFunc(out, func(a, b ProductGroup) int { return cmp.Compare(rank(a), rank(b)) })
	return out
}

// isPLN sama dengan isPlnProduct di Next: kategori layanan bernama "pln".
func isPLN(cat *models.Category) bool { return cat != nil && strings.EqualFold(cat.Name, "pln") }

// hanyaTagihan: semua produk layanan ini tagihan, jadi halamannya cek tagihan
// tanpa kartu produk.
func hanyaTagihan(ps []models.Product) bool {
	return len(ps) > 0 && !slices.ContainsFunc(ps, func(p models.Product) bool { return !toko.IsBill(p) })
}

// pilihanTagihan adalah isi kolom cari di halaman tagihan, urut nama. Judulnya
// "Kabupaten/Kota" untuk PDAM dan "Layanan" untuk tagihan lain.
func pilihanTagihan(ps []models.Product, groups []ProductGroup) ([]ProductView, string) {
	var out []ProductView
	for _, g := range groups {
		out = append(out, g.Products...)
	}
	slices.SortStableFunc(out, func(a, b ProductView) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	if slices.ContainsFunc(ps, func(p models.Product) bool { return !strings.EqualFold(p.Category, "PDAM") }) {
		return out, "Layanan"
	}
	return out, "Kabupaten/Kota"
}

// servicePage merender halaman layanan (dan versi pascabayar).
func (h TokoPages) servicePage(c *web.Context, pasca bool) error {
	ctx := c.Context()
	slug := c.Param("slug")
	svc, cat, err := FindService(ctx, slug)
	if err != nil {
		if !database.IsNotFound(err) {
			return err
		}
		// Link layanan yang sudah digabung diarahkan ke layanan barunya.
		// 302, bukan 301: gabungan bisa dibatalkan.
		target, err := toko.MergedSlug(ctx, h.App.DB, slug)
		if err != nil {
			return err
		}
		if target != "" {
			http.Redirect(c.Response, c.Request, "/"+url.PathEscape(target), http.StatusFound)
			return nil
		}
		c.Status(http.StatusNotFound)
		return page(c, "toko/not-found", seo.Meta{Title: "Layanan tidak ditemukan", NoIndex: true}, web.Map{"Message": ""})
	}
	products, err := ServiceProducts(ctx, h.Svc, slug)
	if err != nil {
		return err
	}
	methods, err := ActivePaymentMethods(ctx)
	if err != nil {
		return err
	}
	profil := profilTampil(ctx)
	billOnly := hanyaTagihan(products)
	// Halaman tagihan tidak memakai cek nomor PLN: namanya dari cek tagihan.
	pln := isPLN(cat) && !billOnly
	path := "/" + svc.Slug
	if pasca {
		path += "/pascabayar"
	}
	catName := ""
	if cat != nil {
		catName = cat.Name
	}
	desc := strings.TrimSpace(deref(svc.Description))
	if desc == "" {
		if pln {
			desc = "Bayar tagihan listrik"
		} else if billOnly {
			desc = "Cek dan bayar tagihan"
		} else {
			desc = "Top up cepat & aman"
		}
	}
	meta := seo.Meta{
		Title:       svc.Name + " - Top Up Murah, Cepat & Aman",
		Description: "Top up " + svc.Name + " di " + profil.ApplicationName + ". " + desc,
		Canonical:   h.App.Config.URL + path,
		Image:       konten.URLPenuh(h.App.Config.URL, deref(svc.Logo)),
	}
	if pasca || billOnly {
		meta.Title = svc.Name + " - Bayar Tagihan"
		meta.Description = "Bayar tagihan " + svc.Name + " di " + profil.ApplicationName + ". " + desc
	}
	groups := groupProducts(toko.SamakanKategori(products))
	reviews, err := serviceReviews(ctx, svc.ID)
	if err != nil {
		return err
	}
	user := currentUser(c)
	defName, defWA, defEmail := "", "", ""
	if user != nil {
		defName, defWA, defEmail = user.Name, user.NoHp, user.Email
	}
	dual := svc.CustomerNoFormat == "dua_input" && deref(svc.Field2Label) != "" && !pln
	var bills []ProductView
	region := ""
	if billOnly {
		bills, region = pilihanTagihan(products, groups)
	}
	hasBill := slices.ContainsFunc(products, toko.IsBill)
	nickZone, nick := toko.CekNamaGame(svc.Name)
	return page(c, "toko/service", meta, web.Map{
		"SoldOut":  !slices.ContainsFunc(products, toko.Sellable),
		"BillOnly": billOnly, "Bills": bills, "OneBill": len(bills) == 1, "Region": region, "RegionSearch": "Cari " + strings.ToLower(region) + "...",
		"BillClosed": hasBill && h.Svc.TagihanDitutup(),
		"NickCheck":  nick && !pasca && !billOnly && (!nickZone || dual), "NickZone": nickZone, "TZ": h.Svc.Loc.String(),
		"Service": svc, "TileInitials": tileInitials(svc.Name), "Tone": tone(svc.Name), "CategoryName": catName, "IsPLN": pln, "IsPasca": pasca, "IsHP": toko.SemuaSeluler(products),
		"Reviews": reviews, "Groups": groups, "ShowTabs": len(groups) > 1 || len(groups) == 1 && groups[0].Name != "UMUM" && groups[0].Name != "LAINNYA", "Regions": regionGroups(groups), "ProductCount": len(products), "HasBill": hasBill, "MethodGroups": groupMethods(methods),
		"AppFee": toko.ApplicationFee(profil), "Desc": desc, "Action": path, "HowTo": deref(svc.HowToTopup),
		"Notes": deref(svc.Notes), "Logo": deref(svc.Logo), "Icon": deref(svc.Icon), "Banner": deref(svc.Banner), "Example": deref(svc.ExampleFormat),
		"Field2Label": deref(svc.Field2Label), "Field2Placeholder": deref(svc.Field2Placeholder),
		"DualInput": dual,
		"DefName":   defName, "DefWA": defWA, "DefEmail": defEmail, "JSONLD": knJSONLD(productJSONLD(h.App.Config.URL, path, svc, products)),
	})
}

// productJSONLD membuat data terstruktur Product + AggregateOffer untuk SEO.
func productJSONLD(base, path string, s models.Service, ps []models.Product) map[string]any {
	url := base + path
	ld := map[string]any{"@context": "https://schema.org", "@type": "Product", "name": s.Name, "url": url}
	if logo := konten.URLPenuh(base, deref(s.Logo)); logo != "" {
		ld["image"] = logo
	}
	if d := deref(s.Description); d != "" {
		ld["description"] = d
	}
	var low, high int64
	n := 0
	for _, p := range ps {
		if !toko.Sellable(p) || p.SellingPrice <= 0 {
			continue
		}
		if n == 0 || p.SellingPrice < low {
			low = p.SellingPrice
		}
		if p.SellingPrice > high {
			high = p.SellingPrice
		}
		n++
	}
	if n > 0 {
		ld["offers"] = map[string]any{"@type": "AggregateOffer", "priceCurrency": "IDR",
			"lowPrice": low, "highPrice": high, "offerCount": n, "availability": "https://schema.org/InStock"}
	}
	return ld
}

// Service: GET /{slug}.
func (h TokoPages) Service(c *web.Context) error { return h.servicePage(c, false) }

// Pasca: GET /{slug}/pascabayar.
func (h TokoPages) Pasca(c *web.Context) error { return h.servicePage(c, true) }

// orderForm adalah isian form pesanan di halaman layanan.
type orderForm struct {
	ProductID   int64  `form:"product_id"`
	MethodID    int64  `form:"payment_method_id"`
	Field1      string `form:"field1" validate:"max=100"`
	Field2      string `form:"field2" validate:"max=100"`
	Quantity    int64  `form:"quantity"`
	Name        string `form:"customer_name" validate:"max=255"`
	WA          string `form:"wa_pembeli" validate:"max=25"`
	WACode      string `form:"wa_code" validate:"max=5"`
	Email       string `form:"email" validate:"omitempty,email,max=255"`
	Voucher     string `form:"voucher_code" validate:"max=50"`
	Agreed      string `form:"agreed"`
	CustomerRef string `form:"pln_name" validate:"max=255"`
}

// Order: POST /{slug} dan /{slug}/pascabayar. Membuat transaksi lewat
// checkout yang sama dengan /api/create-transaction, lalu membuka detail.
func (h TokoPages) Order(c *web.Context) error {
	ctx := c.Context()
	slug := c.Param("slug")
	back := "/" + slug
	if strings.HasSuffix(c.Request.URL.Path, "/pascabayar") {
		back += "/pascabayar"
	}
	var f orderForm
	if err := c.Validate(&f); err != nil {
		if ve, ok := err.(validate.Errors); ok {
			return backWith(c, back, ve)
		}
		return err
	}
	svc, cat, err := FindService(ctx, slug)
	if err != nil {
		return err
	}
	field1 := toko.Compact(f.Field1)
	field2 := toko.Compact(f.Field2)
	e := validate.Errors{}
	products, err := ServiceProducts(ctx, h.Svc, svc.Slug)
	if err != nil {
		return err
	}
	pln := isPLN(cat) && !hanyaTagihan(products)
	dual := svc.CustomerNoFormat == "dua_input" && !pln && deref(svc.Field2Label) != ""
	if !dual {
		field2 = ""
	} else if field2 == "" {
		e.Add("field2", "Wajib diisi")
	}
	if field1 == "" {
		e.Add("field1", "Wajib diisi")
	}
	if f.ProductID <= 0 {
		e.Add("product_id", "Pilih produk terlebih dahulu")
	}
	if f.MethodID <= 0 {
		e.Add("payment_method_id", "Pilih metode pembayaran")
	}
	wa, waOK := toko.NormalisasiWA(f.WACode, f.WA)
	if strings.TrimSpace(f.WA) == "" {
		e.Add("wa_pembeli", "Nomor WhatsApp wajib diisi")
	} else if !waOK {
		e.Add("wa_pembeli", "Nomor WhatsApp tidak valid")
	}
	if f.Agreed == "" {
		e.Add("agreed", "Setujui syarat dan ketentuan")
	}
	name := strings.TrimSpace(f.Name)
	if pln && field1 != "" && len(e) == 0 {
		// Nama pelanggan PLN selalu dari cek nomor ke provider.
		r := h.API.InquiryPLN(ctx, field1, "", strings.HasSuffix(c.Request.URL.Path, "/pascabayar"))
		if !r.Success {
			e.Add("field1", r.Message)
		} else if s, ok := r.Name.(string); ok {
			name = s
		}
	} else if !pln && name == "" {
		e.Add("customer_name", "Nama pelanggan wajib diisi")
	}
	if len(e) > 0 {
		return backWith(c, back, e)
	}
	p, err := database.For[models.Product](h.Svc.DB).Find(ctx, f.ProductID)
	if err != nil || p.Slug != svc.Slug {
		return backWith(c, back, oneError("product_id", "Produk tidak ditemukan"))
	}
	// Nomor tujuan mengikuti jenis produk yang dipilih (lihat toko.JoinCustomerNo).
	customerNo := toko.JoinCustomerNo(p.ProductType, field1, field2)
	m, err := database.For[models.PaymentMethod](h.Svc.DB).Find(ctx, f.MethodID)
	if err != nil {
		return backWith(c, back, oneError("payment_method_id", "Metode pembayaran tidak tersedia"))
	}
	b := toko.Body{
		"product_id": float64(p.ID), "product_name": p.ProductName, "buyer_sku_code": p.BuyerSKUCode,
		"customer_no": customerNo, "payment_method_id": float64(m.ID), "payment_method_name": m.Name,
		"payment_type": m.Type, "payment_method_code": m.Code, "quantity": float64(f.Quantity),
		"customer_name": name, "wa_pembeli": wa, "email": strings.TrimSpace(f.Email),
	}
	if cat != nil {
		b["category_id"], b["category_name"] = float64(cat.ID), cat.Name
	}
	if v := strings.ToUpper(strings.TrimSpace(f.Voucher)); v != "" {
		b["voucher_code"], b["voucher_discount"] = v, float64(1)
	}
	var uid int64
	if u := currentUser(c); u != nil {
		uid = u.ID
	}
	o, err := h.Svc.Checkout(ctx, b, uid, h.App.Config.URL)
	if err != nil {
		ce, ok := toko.IsCheckoutError(err)
		if !ok {
			c.Logger().Error("checkout gagal", "error", err)
			return backWith(c, back, oneError("form", "Gagal membuat transaksi, coba lagi."))
		}
		field := "form"
		if strings.Contains(strings.ToLower(ce.Message), "voucher") {
			field = "voucher_code"
		}
		return backWith(c, back, oneError(field, ce.Message))
	}
	rememberOrder(c, o.Transaction.OrderID)
	c.Session().Flash("status", "Berhasil membuat transaksi")
	return c.Redirect("/history/" + o.Transaction.OrderID)
}

func oneError(field, msg string) validate.Errors {
	e := validate.Errors{}
	e.Add(field, msg)
	return e
}

// backWith mengembalikan pembeli ke form dengan pesan error dan isian
// lama, seperti validasi ARVES GO tetapi selalu ke halaman layanan.
func backWith(c *web.Context, path string, e validate.Errors) error {
	if s := web.SessionFrom(c.Context()); s != nil {
		old := map[string]any{}
		for k, v := range c.Request.PostForm {
			if len(v) > 0 && k != "_token" {
				old[k] = v[0]
			}
		}
		s.Flash("_errors", e)
		s.Flash("_old", old)
	}
	return c.Redirect(path + "#pesan")
}

// QR: GET /history/{orderid}/qr.png, gambar QRIS untuk dipindai/diunduh.
func (h TokoPages) QR(c *web.Context) error {
	t, err := h.Svc.LoadOrder(c.Context(), c.Param("orderid"))
	if err != nil || toko.QRString(t) == "" {
		return c.Text(404, "QR tidak ditemukan")
	}
	png, err := qrcode.Encode(toko.QRString(t), qrcode.High, 512)
	if err != nil {
		return err
	}
	c.SetHeader("Content-Type", "image/png")
	c.SetHeader("Cache-Control", "private, max-age=300")
	if c.Query("download") == "1" {
		c.SetHeader("Content-Disposition", `attachment; filename="QRIS-`+safeName(t.OrderID)+`.png"`)
	}
	c.Response.WriteHeader(200)
	_, err = bytes.NewReader(png).WriteTo(c.Response)
	return err
}

func safeName(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			return r
		}
		return -1
	}, s)
}
