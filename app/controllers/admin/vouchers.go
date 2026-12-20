package admin

import (
	"net/http"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Voucher (app/api/admin/vouchers, lib/admin-vouchers.ts).

func (a *Admin) vouchers() *database.Query[models.Voucher] {
	return database.For[models.Voucher](a.App.DB)
}

func (a *Admin) listVouchers(c *web.Context) (Out, error) {
	return list(a.vouchers().OrderBy("-id").Get(c.Context()))
}

// parseDate membaca tanggal dari <input type="date"> sebagai tengah malam
// WIB, atau waktu lengkap (RFC 3339 / datetime-local).
func parseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02", "2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
		if t, err := time.ParseInLocation(layout, s, toko.Jakarta); err == nil {
			return t.UTC(), true
		}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC(), true
	}
	return time.Time{}, false
}

// voucherValues membaca field voucher yang dikirim (buildVoucherPayload).
func voucherValues(in *Input) map[string]any {
	v := map[string]any{}
	if in.Has("code") {
		v["code"] = strings.ToUpper(in.Str("code"))
	}
	if in.Has("discount_type") {
		v["discount_type"] = in.Str("discount_type")
	}
	if in.Has("discount_value") {
		v["discount_value"] = in.Num("discount_value")
	}
	if in.Has("min_purchase") {
		v["min_purchase"] = in.Num("min_purchase")
	}
	if in.Has("max_uses") {
		v["max_uses"] = in.Int("max_uses")
	}
	if in.Has("is_active") {
		v["is_active"] = in.Truthy("is_active", false)
	}
	if in.Has("valid_from") {
		t, ok := parseDate(in.Str("valid_from"))
		if !ok {
			t = time.Now().UTC()
		}
		v["valid_from"] = t
	}
	if in.Has("valid_until") {
		if t, ok := parseDate(in.Str("valid_until")); ok {
			v["valid_until"] = t
		} else {
			v["valid_until"] = nil
		}
	}
	return v
}

// validateVoucher sama dengan validateVoucher di Next.
func validateVoucher(v models.Voucher, untilSet bool) map[string]string {
	e := map[string]string{}
	if v.Code == "" {
		e["code"] = "Kode voucher wajib diisi"
	} else if len(v.Code) > 50 {
		e["code"] = "Kode voucher maksimal 50 karakter"
	}
	if v.DiscountType != "percentage" && v.DiscountType != "fixed" {
		e["discount_type"] = "discount_type harus salah satu dari: percentage, fixed"
	}
	if !(v.DiscountValue > 0) {
		e["discount_value"] = "Nilai diskon harus lebih dari 0"
	}
	if v.DiscountType == "percentage" && v.DiscountValue > 100 {
		e["discount_value"] = "Diskon persen maksimal 100"
	}
	if v.MaxUses < 1 {
		e["max_uses"] = "Max pakai minimal 1"
	}
	if v.ValidFrom.IsZero() {
		e["valid_from"] = "Tanggal mulai wajib diisi"
	}
	if !untilSet || v.ValidUntil.IsZero() {
		e["valid_until"] = "Tanggal berakhir wajib diisi"
	} else if !v.ValidFrom.IsZero() && v.ValidUntil.Before(v.ValidFrom) {
		e["valid_until"] = "Tanggal berakhir harus setelah tanggal mulai"
	}
	return e
}

func applyVoucher(v *models.Voucher, vals map[string]any) (untilSet bool) {
	untilSet = !v.ValidUntil.IsZero()
	for k, x := range vals {
		switch k {
		case "code":
			v.Code = x.(string)
		case "discount_type":
			v.DiscountType = x.(string)
		case "discount_value":
			v.DiscountValue = x.(float64)
		case "min_purchase":
			v.MinPurchase = x.(float64)
		case "max_uses":
			v.MaxUses = int(x.(int64))
		case "is_active":
			v.IsActive = x.(bool)
		case "valid_from":
			v.ValidFrom = x.(time.Time)
		case "valid_until":
			if t, ok := x.(time.Time); ok {
				v.ValidUntil, untilSet = t, true
			} else {
				v.ValidUntil, untilSet = time.Time{}, false
			}
		}
	}
	return untilSet
}

func (a *Admin) createVoucher(c *web.Context, in *Input) (Out, error) {
	vals := voucherValues(in)
	var v models.Voucher
	untilSet := applyVoucher(&v, vals)
	if errs := validateVoucher(v, untilSet); len(errs) > 0 {
		return Out{}, invalid(errs)
	}
	if n, err := a.vouchers().Where("code", v.Code).Count(c.Context()); err != nil || n > 0 {
		if err != nil {
			return Out{}, err
		}
		return Out{}, invalid1("code", "Kode voucher sudah dipakai")
	}
	if err := a.vouchers().Create(c.Context(), &v); err != nil {
		return Out{}, err
	}
	return Out{Status: http.StatusCreated, Message: "Voucher berhasil ditambahkan", Data: v}, nil
}

func (a *Admin) updateVoucher(c *web.Context, in *Input) (Out, error) {
	v, err := find(c.Context(), a.vouchers(), idParam(c, "id"), "Voucher tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	vals := voucherValues(in)
	if len(vals) == 0 {
		return Out{}, fail(http.StatusBadRequest, "Tidak ada data untuk diperbarui")
	}
	old := v.Code
	untilSet := applyVoucher(&v, vals)
	if errs := validateVoucher(v, untilSet); len(errs) > 0 {
		return Out{}, invalid(errs)
	}
	if v.Code != old {
		if n, _ := a.vouchers().Where("code", v.Code).Where("id", "!=", v.ID).Count(c.Context()); n > 0 {
			return Out{}, invalid1("code", "Kode voucher sudah dipakai")
		}
	}
	if _, err := a.vouchers().Where("id", v.ID).Update(c.Context(), vals); err != nil {
		return Out{}, err
	}
	fresh, err := a.vouchers().Find(c.Context(), v.ID)
	return Out{Message: "Voucher berhasil diperbarui", Data: fresh}, err
}

func (a *Admin) deleteVoucher(c *web.Context, _ *Input) (Out, error) {
	v, err := find(c.Context(), a.vouchers(), idParam(c, "id"), "Voucher tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	if _, err := a.vouchers().Where("id", v.ID).Update(c.Context(), map[string]any{"is_active": false}); err != nil {
		return Out{}, err
	}
	if _, err := a.vouchers().Where("id", v.ID).Delete(c.Context()); err != nil {
		return Out{}, err
	}
	return Out{Message: "Voucher berhasil dihapus", NoData: true}, nil
}

func dateValue(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(toko.Jakarta).Format("2006-01-02")
}

func (a *Admin) VouchersPage(c *web.Context) error {
	rows, err := a.vouchers().OrderBy("-id").Get(c.Context())
	if err != nil {
		return err
	}
	l := List{Title: "Voucher", Subtitle: "Kode diskon untuk pembeli",
		Buttons: []Action{{Label: "+ Tambah Voucher", URL: "/admin/vouchers/new", Tone: "dark"}},
		Heads:   []string{"Kode", "Diskon", "Min. Belanja", "Pemakaian", "Berlaku", "Status", "Aksi"}}
	now := time.Now()
	for _, v := range rows {
		disc := "Rp " + rupiah(v.DiscountValue)
		if v.DiscountType == "percentage" {
			disc = ftoa(v.DiscountValue) + "%"
		}
		st := yesNo(v.IsActive, "Aktif", "Nonaktif")
		if v.IsActive && !v.ValidUntil.IsZero() && now.After(v.ValidUntil) {
			st = Badge{"Kedaluwarsa", "gray"}
		}
		l.Rows = append(l.Rows, Row{
			Cells: []Cell{{Text: v.Code, Mono: true}, {Text: disc, Sub: v.DiscountType}, {Text: "Rp " + rupiah(v.MinPurchase)},
				{Text: itoa(v.UsedCount) + " / " + itoa(v.MaxUses)}, {Sub: dateValue(v.ValidFrom) + " s/d " + dateValue(v.ValidUntil)},
				{Badge: st.Text, Tone: st.Tone}},
			Actions: []Action{
				{Label: "Edit", URL: editURL("/admin/vouchers", v.ID), Tone: "warn"},
				{Label: "Delete", URL: "/admin/vouchers/" + i64(v.ID) + "/delete", Post: true, Tone: "danger", Confirm: "Hapus voucher " + v.Code + "?"},
			},
		})
	}
	return a.render(c, "admin/list", "Voucher", web.Map{"List": l})
}

func (a *Admin) voucherForm(c *web.Context) (Form, error) {
	types := []Opt{{"percentage", "Persen (%)"}, {"fixed", "Nominal (Rp)"}}
	f := Form{Title: "Tambah Voucher", Action: "/admin/vouchers", Back: "/admin/vouchers", Fields: []Field{
		{Name: "code", Label: "Kode", Type: "text", Required: true, Help: "Otomatis huruf besar"},
		{Name: "discount_type", Label: "Tipe diskon", Type: "select", Options: types, Value: "percentage"},
		{Name: "discount_value", Label: "Nilai diskon", Type: "number", Step: "any", Min: "0", Required: true},
		{Name: "min_purchase", Label: "Minimal belanja (Rp)", Type: "number", Step: "any", Min: "0", Value: "0"},
		{Name: "max_uses", Label: "Maksimal pemakaian", Type: "number", Min: "1", Value: "1", Required: true},
		{Name: "valid_from", Label: "Berlaku mulai", Type: "date", Required: true, Value: dateValue(time.Now())},
		{Name: "valid_until", Label: "Berlaku sampai", Type: "date", Required: true},
		{Name: "is_active", Label: "Aktif", Type: "checkbox", Checked: true},
	}}
	if id := idParam(c, "id"); id > 0 {
		v, err := find(c.Context(), a.vouchers(), id, "Voucher tidak ditemukan")
		if err != nil {
			return f, web.Abort(http.StatusNotFound, "Voucher tidak ditemukan")
		}
		f.Title, f.Action = "Edit Voucher", "/admin/vouchers/"+i64(v.ID)
		vals := []string{v.Code, v.DiscountType, ftoa(v.DiscountValue), ftoa(v.MinPurchase), itoa(v.MaxUses), dateValue(v.ValidFrom), dateValue(v.ValidUntil)}
		for i, s := range vals {
			f.Fields[i].Value = s
		}
		f.Fields[7].Checked = v.IsActive
		f.Note = "Sudah dipakai " + itoa(v.UsedCount) + " kali."
	}
	return f, nil
}

func (a *Admin) VoucherForm(c *web.Context) error {
	f, err := a.voucherForm(c)
	if err != nil {
		return err
	}
	return a.showForm(c, f, nil, nil)
}
