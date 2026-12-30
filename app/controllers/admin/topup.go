package admin

import (
	"context"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/controllers"
	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Top up oleh admin (app/admin/topup dan topup/[slug]): transaksi cash yang
// langsung lunas lalu diproses ke provider lewat toko.CheckoutCash.

func (a *Admin) TopupPage(c *web.Context) error {
	q := a.services().Where("is_active", true).OrderBy("name")
	if s := strings.TrimSpace(c.Query("search")); s != "" {
		q = q.WhereContains(s, "name", "slug", "description")
	}
	if cat, _ := strconv.ParseInt(c.Query("category_id"), 10, 64); cat > 0 {
		q = q.Where("category_id", cat)
	}
	rows, err := q.Get(c.Context())
	if err != nil {
		return err
	}
	cats, err := a.categories().Where("is_active", true).OrderBy("name").Get(c.Context())
	if err != nil {
		return err
	}
	return a.render(c, "admin/topup", "Top up", web.Map{"Services": rows, "Cats": cats, "Search": c.Query("search"), "Cat": c.Query("category_id")})
}

type topupView struct {
	Service  models.Service
	Category models.Category
	Products []models.Product
	Fee      float64
}

func (a *Admin) topupData(ctx context.Context, slug string) (topupView, error) {
	var v topupView
	s, err := a.services().Where("slug", slug).Where("is_active", true).First(ctx)
	if err != nil {
		return v, err
	}
	v.Service = s
	v.Category, _ = a.categories().WithTrashed().Find(ctx, s.CategoryID)
	if v.Products, err = controllers.ServiceProducts(toko.UjiAdmin(ctx), a.Svc, slug); err != nil {
		return v, err
	}
	v.Fee = toko.ApplicationFee(models.Profil(ctx))
	return v, nil
}

func (a *Admin) TopupForm(c *web.Context) error { return a.showTopup(c, nil, nil) }

func (a *Admin) showTopup(c *web.Context, in *Input, err error) error {
	v, derr := a.topupData(c.Context(), c.Param("slug"))
	if database.IsNotFound(derr) {
		return web.Abort(http.StatusNotFound, "Service tidak ditemukan")
	}
	if derr != nil {
		return derr
	}
	val := func(k string) string {
		if in != nil {
			return in.Str(k)
		}
		return ""
	}
	data := web.Map{"V": v, "Error": "", "Old": map[string]string{
		"product_id": val("product_id"), "field1": val("field1"), "field2": val("field2"), "customer_name": val("customer_name"),
		"wa_pembeli": val("wa_pembeli"), "customer_note": val("customer_note"), "voucher_code": val("voucher_code"),
		"custom_price": val("custom_price"),
	}}
	if err != nil {
		msg := "Gagal melakukan topup"
		status := http.StatusBadRequest
		if e, ok := asErr(err); ok {
			msg, status = e.Msg, e.Status
		} else if ce, ok := toko.IsCheckoutError(err); ok {
			msg, status = ce.Message, ce.Status
		} else {
			a.log().Error("[ADMIN] topup: "+err.Error(), "slug", v.Service.Slug)
			msg, status = "Terjadi kesalahan server", http.StatusInternalServerError
		}
		data["Error"] = msg
		c.Status(status)
	}
	return a.render(c, "admin/topup-form", "Top up "+v.Service.Name, data)
}

// Topup membuat transaksi cash admin.
func (a *Admin) Topup(c *web.Context) error {
	in := read(c)
	v, err := a.topupData(c.Context(), c.Param("slug"))
	if database.IsNotFound(err) {
		return web.Abort(http.StatusNotFound, "Service tidak ditemukan")
	}
	if err != nil {
		return err
	}
	t, err := a.createTopup(c, v, in)
	if err != nil {
		return a.showTopup(c, in, err)
	}
	c.Session().Flash("status", "Topup berhasil! Order "+t.OrderID+" sedang diproses.")
	return c.Redirect("/admin/transaction/" + t.OrderID)
}

// createTopup memeriksa isian lalu membuat transaksi cash (form halaman dan
// aplikasi Android).
func (a *Admin) createTopup(c *web.Context, v topupView, in *Input) (models.Transaction, error) {
	var t models.Transaction
	f1, f2 := in.Str("field1"), in.Str("field2")
	dual := v.Service.CustomerNoFormat == "dua_input"
	switch {
	case dual && (f1 == "" || f2 == ""):
		return t, fail(http.StatusBadRequest, "Lengkapi "+v.Service.Field1Label+" dan "+deref(v.Service.Field2Label))
	case f1 == "":
		return t, fail(http.StatusBadRequest, "Lengkapi "+v.Service.Field1Label)
	}
	if !dual {
		f2 = ""
	}
	if in.Str("customer_name") == "" || !in.Truthy("agree", false) {
		return t, fail(http.StatusBadRequest, "Lengkapi semua data terlebih dahulu")
	}
	pid := in.Int("product_id")
	var product *models.Product
	for i, p := range v.Products {
		if p.ID == pid {
			product = &v.Products[i]
		}
	}
	if product == nil {
		return t, fail(http.StatusBadRequest, "Pilih produk terlebih dahulu")
	}
	// Sama dengan form toko: Game Feature "ID (Zone)", lainnya digabung.
	no := toko.JoinCustomerNo(product.ProductType, f1, f2)
	if len(no) > 100 {
		return t, fail(http.StatusBadRequest, "Nomor tujuan terlalu panjang")
	}
	custom, ok := hargaCustom(in.Body["custom_price"])
	if !ok {
		return t, fail(http.StatusBadRequest, "Harga custom harus angka bulat lebih dari 0, atau dikosongkan")
	}
	admin := me(c)
	body := toko.Body{
		"product_id": float64(pid), "product_name": "-", "customer_no": no, "customer_name": in.Str("customer_name"),
		"wa_pembeli": in.Str("wa_pembeli"), "admin_note": in.Str("customer_note"), "application_fee": v.Fee,
		"user_id": float64(admin.ID), "category_id": float64(v.Category.ID), "category_name": v.Category.Name,
		"quantity": in.Num("quantity"),
	}
	if code := strings.ToUpper(in.Str("voucher_code")); code != "" {
		// CheckoutCash memakai voucher bila voucher_discount > 0; nilai
		// diskonnya dihitung ulang di server.
		body["voucher_code"], body["voucher_discount"] = code, float64(1)
	}
	t, err := a.Svc.CheckoutCash(context.WithoutCancel(c.Context()), body, admin.ID, custom)
	if err != nil {
		return t, err
	}
	a.audit(c, "transaction.create_cash", "transaction", t.OrderID, nil, web.Map{"product_id": pid, "customer_no": no,
		"selling_price": t.SellingPrice, "custom_price": custom > 0, "gross_amount": t.GrossAmount}, nil)
	return t, nil
}

// Angka polos, atau dengan titik ribuan ("15.000") seperti biasa ditulis.
var polaRupiah = regexp.MustCompile(`^(\d{1,10}|\d{1,3}(\.\d{3}){1,3})$`)

// hargaCustom membaca isian harga custom dari form atau JSON aplikasi. Kosong
// menjadi 0 (harga normal). ok false bila isinya bukan rupiah bulat di atas 0,
// supaya salah ketik tidak diam-diam menjadi harga lain.
func hargaCustom(v any) (price float64, ok bool) {
	switch x := v.(type) {
	case nil:
		return 0, true
	case float64:
		return x, x >= 1 && x < 1e10 && x == math.Trunc(x)
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0, true
		}
		if !polaRupiah.MatchString(s) {
			return 0, false
		}
		n, err := strconv.ParseFloat(strings.ReplaceAll(s, ".", ""), 64)
		return n, err == nil && n >= 1
	}
	return 0, false
}
