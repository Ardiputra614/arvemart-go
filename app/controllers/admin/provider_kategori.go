package admin

import (
	"net/http"

	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/services/toko"
)

// Provider per kategori: provider utama dan cadangan tiap jenis produk.

var opsiProvider = []Opt{{"vipreseller", "VIPayment"}, {"aidipay", "AidiPay"}}

func (a *Admin) kategoriForm(c *web.Context) (Form, error) {
	aturan, err := a.Svc.AturanKategori(c.Context())
	if err != nil {
		return Form{}, err
	}
	f := Form{Title: "Provider per kategori", Action: "/admin/provider-kategori",
		Subtitle: "Toko menjual produk provider utama. Cadangan dipakai untuk pesanan yang produknya sama persis, dan saat utamanya tidak punya produknya atau dimatikan. Tagihan hanya lewat AidiPay."}
	cadangan := append([]Opt{{"", "Tanpa cadangan"}}, opsiProvider...)
	for _, j := range toko.JenisProvider {
		p := aturan[j.Kode]
		f.Fields = append(f.Fields,
			Field{Name: j.Kode + "_utama", Label: j.Nama + ": utama", Type: "select", Value: p.Utama, Options: opsiProvider},
			Field{Name: j.Kode + "_cadangan", Label: j.Nama + ": cadangan", Type: "select", Value: p.Cadangan, Options: cadangan})
	}
	for _, w := range a.Svc.PeringatanProvider(c.Context()) {
		if f.Note != "" {
			f.Note += " "
		}
		f.Note += w
	}
	return f, nil
}

// ProviderKategoriPage: GET /admin/provider-kategori.
func (a *Admin) ProviderKategoriPage(c *web.Context) error {
	f, err := a.kategoriForm(c)
	if err != nil {
		return err
	}
	return a.showForm(c, f, nil, nil)
}

// SaveProviderKategori: POST /admin/provider-kategori.
func (a *Admin) SaveProviderKategori(c *web.Context) error {
	in := read(c)
	pilih := map[string]toko.PilihanProvider{}
	for _, j := range toko.JenisProvider {
		utama, cadangan := in.Str(j.Kode+"_utama"), in.Str(j.Kode+"_cadangan")
		if utama != "vipreseller" && utama != "aidipay" || cadangan != "" && cadangan != "vipreseller" && cadangan != "aidipay" {
			f, err := a.kategoriForm(c)
			if err != nil {
				return err
			}
			return a.showForm(c, f, in, fail(http.StatusBadRequest, "Pilihan provider "+j.Nama+" tidak dikenal"))
		}
		if cadangan == utama {
			cadangan = ""
		}
		pilih[j.Kode] = toko.PilihanProvider{Utama: utama, Cadangan: cadangan}
	}
	lama, err := a.Svc.AturanKategori(c.Context())
	if err != nil {
		return err
	}
	if err := a.Svc.SimpanAturanKategori(c.Context(), pilih); err != nil {
		return err
	}
	a.audit(c, AuditSettingsUpdated, "provider_kategori", "semua", lama, pilih, nil)
	c.Session().Flash("status", "Provider per kategori disimpan")
	return c.Redirect("/admin/provider-kategori")
}
