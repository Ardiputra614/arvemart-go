package admin

import (
	"net/http"
	"slices"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Metode pembayaran (app/api/admin/payment-method).

var (
	paymentTypes = []string{"bank_transfer", "qris", "ewallet", "cstore", "retail", "cash", "kartu_internasional"}
	feeTypes     = []string{"flat", "percentage", "mixed"}
	paymentLogo  = imgCols{field: "logo", remove: "remove_logo", folder: "payment-methods", url: "logo", pid: "logo_public_id"}
)

func (a *Admin) methods() *database.Query[models.PaymentMethod] {
	return database.For[models.PaymentMethod](a.App.DB)
}

func (a *Admin) listMethods(c *web.Context) (Out, error) {
	return list(a.methods().OrderBy("sort_order").OrderBy("id").Get(c.Context()))
}

// activeFlag: false, "0" atau "" berarti nonaktif (payment-method di Next).
func activeFlag(in *Input) bool {
	if s, ok := in.Body["is_active"].(string); ok && s == "" {
		return false
	}
	return !in.IsFalse("is_active")
}

func (a *Admin) createMethod(c *web.Context, in *Input) (Out, error) {
	name, code, typ := in.Str("name"), in.Str("code"), in.Str("type")
	feeType := in.Str("fee_type")
	if !in.Has("fee_type") {
		feeType = "flat"
	}
	errs := map[string]string{}
	if name == "" {
		errs["name"] = "Nama wajib diisi"
	}
	if code == "" {
		errs["code"] = "Kode wajib diisi"
	}
	if !slices.Contains(paymentTypes, typ) {
		errs["type"] = "Type harus salah satu dari: bank_transfer, qris, ewallet, cstore, retail, cash, kartu_internasional"
	}
	if !slices.Contains(feeTypes, feeType) {
		errs["fee_type"] = "Fee type harus salah satu dari: flat, percentage, mixed"
	}
	if len(errs) > 0 {
		return Out{}, invalid(errs)
	}
	vals := map[string]any{}
	fresh, _, err := a.changeImage(c, in, paymentLogo, "", "", vals)
	if err != nil {
		return Out{}, err
	}
	m := models.PaymentMethod{Name: name, Code: code, Type: typ, FeeType: feeType,
		NominalFee: in.Num("nominal_fee"), PercentageFee: in.Num("percentage_fee"),
		SortOrder: int(in.Int("sort_order")), IsActive: activeFlag(in)}
	if fresh.URL != "" {
		m.Logo = &fresh.URL
		if fresh.PublicID != "" {
			m.LogoPublicID = &fresh.PublicID
		}
	}
	if err := a.methods().Create(c.Context(), &m); err != nil {
		a.drop(c, fresh)
		return Out{}, err
	}
	return Out{Status: http.StatusCreated, Message: "Payment method berhasil ditambahkan", Data: m}, nil
}

func (a *Admin) updateMethod(c *web.Context, in *Input) (Out, error) {
	m, err := find(c.Context(), a.methods(), idParam(c, "id"), "Payment method tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	vals := map[string]any{}
	if in.Has("name") {
		if in.Str("name") == "" {
			return Out{}, failOn(http.StatusBadRequest, "name", "Nama wajib diisi")
		}
		vals["name"] = in.Str("name")
	}
	if in.Has("code") {
		if in.Str("code") == "" {
			return Out{}, failOn(http.StatusBadRequest, "code", "Kode wajib diisi")
		}
		vals["code"] = in.Str("code")
	}
	if in.Has("type") {
		if !slices.Contains(paymentTypes, in.Str("type")) {
			return Out{}, invalid1("type", "Type harus salah satu dari: bank_transfer, qris, ewallet, cstore, retail, cash, kartu_internasional")
		}
		vals["type"] = in.Str("type")
	}
	if in.Has("fee_type") {
		if !slices.Contains(feeTypes, in.Str("fee_type")) {
			return Out{}, invalid1("fee_type", "Fee type harus salah satu dari: flat, percentage, mixed")
		}
		vals["fee_type"] = in.Str("fee_type")
	}
	for _, k := range []string{"nominal_fee", "percentage_fee"} {
		if in.Has(k) {
			vals[k] = in.Num(k)
		}
	}
	if in.Has("sort_order") {
		vals["sort_order"] = in.Int("sort_order")
	}
	if in.Has("is_active") {
		vals["is_active"] = activeFlag(in)
	}
	fresh, stale, err := a.changeImage(c, in, paymentLogo, deref(m.Logo), deref(m.LogoPublicID), vals)
	if err != nil {
		return Out{}, err
	}
	if len(vals) == 0 {
		return Out{}, fail(http.StatusBadRequest, "Tidak ada data untuk diperbarui")
	}
	if _, err := a.methods().Where("id", m.ID).Update(c.Context(), vals); err != nil {
		a.drop(c, fresh)
		return Out{}, err
	}
	a.drop(c, stale)
	row, err := a.methods().Find(c.Context(), m.ID)
	return Out{Message: "Payment method berhasil diperbarui", Data: row}, err
}

// deleteMethod hanya menonaktifkan (tabel tanpa deleted_at) supaya transaksi
// lama tetap punya rujukan, lalu menghapus logonya, sama dengan Next.
func (a *Admin) deleteMethod(c *web.Context, _ *Input) (Out, error) {
	m, err := find(c.Context(), a.methods(), idParam(c, "id"), "Payment method tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	if _, err := a.methods().Where("id", m.ID).Update(c.Context(), map[string]any{"is_active": false}); err != nil {
		return Out{}, err
	}
	a.drop(c, image{URL: deref(m.Logo), PublicID: deref(m.LogoPublicID)})
	return Out{Message: "Payment method dinonaktifkan", NoData: true}, nil
}

func feeText(m models.PaymentMethod) string {
	switch m.FeeType {
	case "percentage":
		return ftoa(m.PercentageFee) + "%"
	case "mixed":
		return "Rp " + rupiah(m.NominalFee) + " + " + ftoa(m.PercentageFee) + "%"
	}
	return "Rp " + rupiah(m.NominalFee)
}

func (a *Admin) PaymentMethodsPage(c *web.Context) error {
	rows, err := a.methods().OrderBy("sort_order").OrderBy("id").Get(c.Context())
	if err != nil {
		return err
	}
	l := List{Title: "Payment Method", Subtitle: "Metode pembayaran (iPaymu, Midtrans, Tripay atau AidiPay, lihat PAYMENT_GATEWAY) dan biaya per metode",
		Buttons: []Action{{Label: "+ Tambah Metode", URL: "/admin/payment-method/new", Tone: "dark"}},
		Heads:   []string{"Metode", "Tipe", "Biaya", "Urutan", "Status", "Aksi"}}
	if a.Svc.ActiveGateway() == toko.GatewayTripay {
		l.Buttons = append([]Action{{Label: "Samakan dengan Tripay", URL: "/admin/payment-method/sync-tripay", Post: true, Tone: "warn",
			Confirm: "Ambil channel dan biaya dari Tripay? Metode yang tidak ada di akun Tripay akan dinonaktifkan."}}, l.Buttons...)
	}
	if a.Svc.ActiveGateway() == toko.GatewayAidiPay {
		l.Buttons = append([]Action{{Label: "Samakan dengan AidiPay", URL: "/admin/payment-method/sync-aidipay", Post: true, Tone: "warn",
			Confirm: "Ambil channel dan biaya dari AidiPay? Metode yang tidak ada di project AidiPay akan dinonaktifkan."}}, l.Buttons...)
	}
	for _, m := range rows {
		st := yesNo(m.IsActive, "Aktif", "Nonaktif")
		acts := []Action{{Label: "Edit", URL: editURL("/admin/payment-method", m.ID), Tone: "warn"}}
		if m.IsActive {
			acts = append(acts, Action{Label: "Nonaktifkan", URL: "/admin/payment-method/" + i64(m.ID) + "/delete", Post: true, Tone: "danger", Confirm: "Nonaktifkan " + m.Name + "? Logonya ikut dihapus."})
		}
		l.Rows = append(l.Rows, Row{
			Cells:   []Cell{{Text: m.Name, Sub: m.Code, Img: deref(m.Logo)}, {Text: m.Type}, {Text: feeText(m), Sub: m.FeeType}, {Text: itoa(m.SortOrder)}, {Badge: st.Text, Tone: st.Tone}},
			Actions: acts,
		})
	}
	return a.render(c, "admin/list", "Payment Method", web.Map{"List": l})
}

func opts(values ...string) []Opt {
	out := make([]Opt, len(values))
	for i, v := range values {
		out[i] = Opt{v, v}
	}
	return out
}

func (a *Admin) methodForm(c *web.Context) (Form, error) {
	f := Form{Title: "Tambah Payment Method", Action: "/admin/payment-method", Back: "/admin/payment-method", Multipart: true, Fields: []Field{
		{Name: "name", Label: "Nama", Type: "text", Required: true},
		{Name: "code", Label: "Kode metode", Type: "text", Required: true, Help: "Misalnya bca, qris, dana, alfamart. Tripay: kode ini dipetakan ke channel Tripay (bca = BCAVA, qris = QRIS) atau tulis kode channel Tripay langsung. Midtrans: bca, bni, bri, cimb, permata, qris, alfamart, indomaret tampil di halaman toko; kode lain lewat halaman Snap"},
		{Name: "type", Label: "Tipe", Type: "select", Options: opts(paymentTypes...), Value: "bank_transfer"},
		{Name: "fee_type", Label: "Jenis biaya", Type: "select", Options: opts(feeTypes...), Value: "flat"},
		{Name: "nominal_fee", Label: "Biaya nominal (Rp)", Type: "number", Step: "any", Min: "0", Value: "0"},
		{Name: "percentage_fee", Label: "Biaya persen (%)", Type: "number", Step: "any", Min: "0", Value: "0"},
		{Name: "logo", Label: "Logo (maks. 5MB)", Type: "file", Remove: "remove_logo"},
		{Name: "sort_order", Label: "Urutan", Type: "number", Value: "0"},
		{Name: "is_active", Label: "Aktif", Type: "checkbox", Checked: true},
	}}
	if id := idParam(c, "id"); id > 0 {
		m, err := find(c.Context(), a.methods(), id, "Payment method tidak ditemukan")
		if err != nil {
			return f, web.Abort(http.StatusNotFound, "Payment method tidak ditemukan")
		}
		f.Title, f.Action = "Edit Payment Method", "/admin/payment-method/"+i64(m.ID)
		vals := []string{m.Name, m.Code, m.Type, m.FeeType, ftoa(m.NominalFee), ftoa(m.PercentageFee)}
		for i, s := range vals {
			f.Fields[i].Value = s
		}
		f.Fields[6].Img, f.Fields[7].Value, f.Fields[8].Checked = deref(m.Logo), itoa(m.SortOrder), m.IsActive
	}
	return f, nil
}

func (a *Admin) MethodForm(c *web.Context) error {
	f, err := a.methodForm(c)
	if err != nil {
		return err
	}
	return a.showForm(c, f, nil, nil)
}
