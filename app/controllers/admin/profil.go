package admin

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/gambar"
	"arvemart-go/app/services/toko"
)

// Profil aplikasi (app/api/admin/profil-aplikasi, lib/admin-profile.ts),
// upload logo (app/api/admin/upload) dan sinkron saldo (app/api/admin/saldo).

var profilText = []string{"application_name", "terms_condition", "privacy_policy", "refund_policy", "logo", "no_wa", "instagram",
	"facebook", "twitter", "business_email", "business_phone", "business_address"}

var profilRequired = []struct{ field, msg string }{
	{"application_name", "Nama aplikasi wajib diisi"}, {"application_fee", "Biaya aplikasi wajib diisi"},
	{"terms_condition", "Syarat & Ketentuan wajib diisi"}, {"privacy_policy", "Kebijakan Privasi wajib diisi"},
	{"refund_policy", "Kebijakan Refund wajib diisi"}, {"logo", "Logo aplikasi wajib diisi"}, {"no_wa", "Nomor WhatsApp wajib diisi"},
	{"business_email", "Email bisnis wajib diisi"}, {"business_phone", "Telepon bisnis wajib diisi"}, {"business_address", "Alamat bisnis wajib diisi"},
}

var profilLogo = imgCols{field: "logo_file", remove: "", folder: "branding", url: "logo"}

func (a *Admin) profils() *database.Query[models.ProfilAplikasi] {
	return database.For[models.ProfilAplikasi](a.App.DB)
}

// profilValues sama dengan buildProfilePayload. Teks kebijakan disimpan
// apa adanya (HTML dari editor), seperti Next.
func profilValues(in *Input) (map[string]any, *Err) {
	v := map[string]any{}
	for _, k := range profilText {
		if in.Has(k) {
			s := in.Str(k)
			if k == "terms_condition" || k == "privacy_policy" || k == "refund_policy" {
				s = in.Raw(k)
			} else if len(s) > 255 {
				return nil, invalid1(k, "Maksimal 255 karakter")
			}
			v[k] = s
		}
	}
	if in.Has("application_fee") {
		v["application_fee"] = strconv.FormatInt(int64(in.Num("application_fee")), 10)
	}
	if in.Has("batas_harga_modal") {
		n := in.Num("batas_harga_modal")
		if n < 0 || n > 1e12 || math.IsNaN(n) {
			return nil, invalid1("batas_harga_modal", "Isi angka 0 atau lebih (0 = tanpa batas)")
		}
		v["batas_harga_modal"] = int64(n)
	}
	if in.Has("saldo") {
		v["saldo"] = in.Num("saldo")
	}
	if in.Has("saldo_vip") {
		v["saldo_vip"] = in.Num("saldo_vip")
	}
	if logo, ok := v["logo"].(string); ok && logo != "" && checkLink(logo) != nil {
		return nil, invalid1("logo", "Logo harus URL https:// atau path /uploads/...")
	}
	return v, nil
}

func (a *Admin) firstProfil(ctx context.Context) (models.ProfilAplikasi, bool, error) {
	p, err := a.profils().OrderBy("id").First(ctx)
	if database.IsNotFound(err) {
		return p, false, nil
	}
	return p, err == nil, err
}

func (a *Admin) showProfil(c *web.Context) (Out, error) {
	p, ok, err := a.firstProfil(c.Context())
	if err != nil {
		return Out{}, err
	}
	if !ok {
		return Out{Message: "Berhasil", Data: nil}, nil
	}
	return Out{Message: "Berhasil", Data: p}, nil
}

func (a *Admin) createProfil(c *web.Context, in *Input) (Out, error) {
	vals, e := profilValues(in)
	if e != nil {
		return Out{}, e
	}
	fresh, _, err := a.changeImage(c, in, profilLogo, "", "", vals)
	if err != nil {
		return Out{}, err
	}
	errs := map[string]string{}
	for _, r := range profilRequired {
		if s, ok := vals[r.field].(string); !ok || s == "" {
			errs[r.field] = r.msg
		}
	}
	if len(errs) > 0 {
		a.drop(c, fresh)
		return Out{}, invalid(errs)
	}
	if _, ok, err := a.firstProfil(c.Context()); err != nil || ok {
		a.drop(c, fresh)
		if err != nil {
			return Out{}, err
		}
		return Out{}, fail(http.StatusBadRequest, "Profil aplikasi sudah ada. Gunakan PUT untuk memperbarui.")
	}
	p := models.ProfilAplikasi{}
	applyProfil(&p, vals)
	if err := a.profils().Create(c.Context(), &p); err != nil {
		a.drop(c, fresh)
		return Out{}, err
	}
	a.audit(c, AuditProfilUpdate, "profil_aplikasi", p.ID, nil, p, nil)
	return Out{Status: http.StatusCreated, Message: "Profil aplikasi berhasil dibuat", Data: p}, nil
}

func applyProfil(p *models.ProfilAplikasi, v map[string]any) {
	s := func(k string, dst *string) {
		if x, ok := v[k].(string); ok {
			*dst = x
		}
	}
	s("application_name", &p.ApplicationName)
	s("application_fee", &p.ApplicationFee)
	s("terms_condition", &p.TermsCondition)
	s("privacy_policy", &p.PrivacyPolicy)
	s("refund_policy", &p.RefundPolicy)
	s("logo", &p.Logo)
	s("no_wa", &p.NoWa)
	s("instagram", &p.Instagram)
	s("facebook", &p.Facebook)
	s("twitter", &p.Twitter)
	s("business_email", &p.BusinessEmail)
	s("business_phone", &p.BusinessPhone)
	s("business_address", &p.BusinessAddress)
	if x, ok := v["batas_harga_modal"].(int64); ok {
		p.BatasHargaModal = x
	}
	if x, ok := v["saldo"].(float64); ok {
		p.Saldo = x
	}
	if x, ok := v["saldo_vip"].(float64); ok {
		p.SaldoVip = x
	}
}

func (a *Admin) updateProfil(c *web.Context, in *Input) (Out, error) {
	id := idParam(c, "id")
	if id == 0 { // form halaman: profil pertama
		p, ok, err := a.firstProfil(c.Context())
		if err != nil {
			return Out{}, err
		}
		if !ok {
			return a.createProfil(c, in)
		}
		id = p.ID
	}
	p, err := find(c.Context(), a.profils(), id, "Profil aplikasi tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	vals, e := profilValues(in)
	if e != nil {
		return Out{}, e
	}
	fresh, stale, err := a.changeImage(c, in, profilLogo, p.Logo, "", vals)
	if err != nil {
		return Out{}, err
	}
	if len(vals) == 0 {
		return Out{}, fail(http.StatusBadRequest, "Tidak ada data untuk diperbarui")
	}
	if _, err := a.profils().Where("id", p.ID).Update(c.Context(), vals); err != nil {
		a.drop(c, fresh)
		return Out{}, err
	}
	// Logo lama dihapus bila diganti (dari file baru atau URL lain).
	if logo, ok := vals["logo"].(string); ok && p.Logo != "" && logo != p.Logo {
		stale = image{URL: p.Logo}
	}
	a.drop(c, stale)
	row, err := a.profils().Find(c.Context(), p.ID)
	a.audit(c, AuditProfilUpdate, "profil_aplikasi", p.ID, profilAudit(p), profilAudit(row), nil)
	return Out{Message: "Profil aplikasi berhasil diperbarui", Data: row}, err
}

// profilAudit tanpa teks kebijakan yang panjang.
func profilAudit(p models.ProfilAplikasi) map[string]any {
	m := toMap(p)
	for _, k := range []string{"terms_condition", "privacy_policy", "refund_policy"} {
		delete(m, k)
	}
	return m
}

// uploadFile: POST /api/admin/upload (field logo, file atau image), folder
// "branding". Jawaban {message, url} dengan status 201 seperti Next.
func (a *Admin) uploadAPI(folder string, fields ...string) web.Handler {
	return func(c *web.Context) error {
		in := read(c)
		field := ""
		for _, f := range fields {
			if _, ok := in.Files[f]; ok {
				field = f
				break
			}
		}
		if field == "" {
			msg := "File wajib diupload"
			if folder == "branding" {
				msg = "File wajib diupload (field: logo)"
			}
			return a.jsonErr(c, fail(http.StatusBadRequest, msg))
		}
		img, err := a.upload(c, field, folder)
		if err != nil {
			if e, ok := asErr(err); ok && e.Status < 500 && e.Status != http.StatusBadGateway {
				return a.jsonErr(c, fail(http.StatusBadRequest, "Upload gagal: "+e.Msg))
			}
			return a.jsonErr(c, err)
		}
		body := web.Map{"message": "Upload berhasil", "url": img.URL}
		if folder == "blog" {
			body["data"] = web.Map{"url": img.URL}
		}
		return c.JSON(http.StatusCreated, body)
	}
}

// syncSaldo: POST /api/admin/saldo/sync dan /sync-vip (toko.SyncSaldo).
func (a *Admin) syncSaldo(vipOnly bool) Op {
	return func(c *web.Context, _ *Input) (Out, error) {
		s, err := a.Svc.SyncSaldo(c.Context(), vipOnly)
		if errors.Is(err, toko.ErrNoProfil) {
			return Out{}, fail(http.StatusNotFound, err.Error())
		}
		if err != nil {
			msg := "Gagal sinkronisasi saldo: "
			if vipOnly {
				msg = "Gagal sinkronisasi saldo VIP-Reseller: "
			}
			return Out{}, fail(http.StatusBadGateway, msg+err.Error())
		}
		now := time.Now().UTC()
		a.audit(c, AuditSettingsUpdated, "profil_aplikasi", "saldo", nil, s, web.Map{"vip": vipOnly})
		if vipOnly {
			return Out{Message: "Saldo VIP-Reseller berhasil disinkronkan", NoData: true, Extra: web.Map{
				"balance": s.Balance, "full_name": s.FullName, "level": s.Level, "synced_at": now}}, nil
		}
		return Out{Message: "Saldo berhasil disinkronkan", NoData: true, Extra: web.Map{"saldo": s.Balance, "synced_at": now}}, nil
	}
}

func (a *Admin) syncSaldoAidiPay(c *web.Context, _ *Input) (Out, error) {
	saldo, err := a.Svc.SyncSaldoAidiPay(c.Context())
	if err != nil {
		return Out{}, fail(http.StatusBadGateway, "Gagal sinkronisasi saldo AidiPay: "+err.Error())
	}
	a.audit(c, AuditSettingsUpdated, "profil_aplikasi", "saldo", nil, saldo, web.Map{"provider": toko.ProviderAidiPay})
	return Out{Message: "Saldo AidiPay berhasil disinkronkan", NoData: true, Extra: web.Map{"balance": saldo}}, nil
}

func (a *Admin) ProfilPage(c *web.Context) error {
	f, err := a.profilForm(c)
	if err != nil {
		return err
	}
	return a.showProfilPage(c, f, nil, nil)
}

func (a *Admin) showProfilPage(c *web.Context, f Form, in *Input, err error) error {
	p, _, perr := a.firstProfil(c.Context())
	if perr != nil {
		return perr
	}
	f.Errors = map[string]string{}
	ditahan, derr := toko.Of(a.App).SaldoDitahan(c.Context(), a.App.DB)
	if derr != nil {
		return derr
	}
	data := web.Map{"Form": f, "Error": "", "P": p, "Gambar": gambar.Keadaan(), "Ditahan": ditahan}
	if err != nil {
		e, ok := asErr(err)
		if !ok {
			a.log().Error("[ADMIN] "+err.Error(), "path", c.Request.URL.Path)
			e = fail(500, "Terjadi kesalahan server")
		}
		f.withInput(in)
		for k, v := range e.Fields {
			f.Errors[k] = v
		}
		if e.Field != "" {
			f.Errors[e.Field] = e.Msg
		}
		data["Form"], data["Error"] = f, e.Msg
		c.Status(e.Status)
	}
	return a.render(c, "admin/profil", "Profil Aplikasi", data)
}

func (a *Admin) profilForm(c *web.Context) (Form, error) {
	p, _, err := a.firstProfil(c.Context())
	if err != nil {
		return Form{}, err
	}
	f := Form{Title: "Profil Aplikasi", Action: "/admin/profil-aplikasi", Multipart: true, Submit: "Simpan Profil", Fields: []Field{
		{Name: "application_name", Label: "Nama aplikasi", Type: "text", Required: true, Value: p.ApplicationName},
		{Name: "application_fee", Label: "Biaya aplikasi (Rp)", Type: "number", Min: "0", Required: true, Value: orZero(p.ApplicationFee)},
		{Name: "batas_harga_modal", Label: "Harga modal maksimal produk (Rp)", Type: "number", Min: "0", Value: strconv.FormatInt(p.BatasHargaModal, 10),
			Help: "Produk dengan harga modal di atas angka ini tidak tampil dan tidak bisa dipesan. 0 = tanpa batas. Pascabayar tidak kena."},
		{Name: "logo_file", Label: "Upload logo baru (maks. 5MB)", Type: "file", Img: p.Logo},
		{Name: "logo", Label: "URL logo", Type: "text", Value: p.Logo, Help: "Terisi otomatis setelah upload"},
		{Name: "no_wa", Label: "Nomor WhatsApp", Type: "text", Required: true, Value: p.NoWa},
		{Name: "business_email", Label: "Email bisnis", Type: "email", Required: true, Value: p.BusinessEmail},
		{Name: "business_phone", Label: "Telepon bisnis", Type: "text", Required: true, Value: p.BusinessPhone},
		{Name: "business_address", Label: "Alamat bisnis", Type: "text", Required: true, Value: p.BusinessAddress},
		{Name: "instagram", Label: "Instagram", Type: "text", Value: p.Instagram},
		{Name: "facebook", Label: "Facebook", Type: "text", Value: p.Facebook},
		{Name: "twitter", Label: "Twitter", Type: "text", Value: p.Twitter},
		{Name: "saldo", Label: "Saldo (Rp)", Type: "number", Step: "any", Value: ftoa(p.Saldo)},
		{Name: "saldo_vip", Label: "Saldo VIP-Reseller (Rp)", Type: "number", Step: "any", Value: ftoa(p.SaldoVip), Help: "Dipotong setiap order ke VIP dan disamakan otomatis dengan saldo VIP tiap 10 menit; tombol sinkron mengambilnya sekarang"},
		{Name: "terms_condition", Label: "Syarat & Ketentuan", Type: "editor", Value: p.TermsCondition},
		{Name: "privacy_policy", Label: "Kebijakan Privasi", Type: "editor", Value: p.PrivacyPolicy},
		{Name: "refund_policy", Label: "Kebijakan Refund", Type: "editor", Value: p.RefundPolicy},
	}}
	return f, nil
}

func orZero(s string) string {
	if s == "" {
		return "0"
	}
	return s
}

// SaveProfil menyimpan form halaman profil aplikasi (buat atau ubah).
func (a *Admin) SaveProfil(c *web.Context) error {
	in := read(c)
	out, err := a.updateProfil(c, in)
	if err != nil {
		f, ferr := a.profilForm(c)
		if ferr != nil {
			return ferr
		}
		return a.showProfilPage(c, f, in, err)
	}
	c.Session().Flash("status", out.Message)
	return c.Redirect("/admin/profil-aplikasi")
}
