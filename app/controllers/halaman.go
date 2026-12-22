package controllers

import (
	"html/template"
	"regexp"
	"strings"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/seo"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/konten"
	"arvemart-go/app/models"
)

// HalamanController menampilkan halaman informasi toko: FAQ, kontak, dan
// kebijakan (privasi, refund, syarat dan ketentuan). Isinya dari tabel faqs
// dan profil_aplikasis, sama dengan arvemart-nextjs, tetapi dirender di
// server supaya terbaca mesin pencari.
type HalamanController struct{ App *foundation.App }

func (h HalamanController) link(path string) string {
	return strings.TrimRight(h.App.Config.URL, "/") + path
}

type knFAQView struct {
	ID    int64
	Tanya string
	Jawab template.HTML
	Polos bool
}

// FAQ menampilkan pertanyaan yang sering diajukan (urut kolom order) dengan
// data terstruktur FAQPage.
func (h HalamanController) FAQ(c *web.Context) error {
	faqs, err := database.For[models.Faq](h.App.DB).OrderBy("order").OrderBy("id").Get(c.Context())
	if err != nil {
		return err
	}
	list := make([]knFAQView, 0, len(faqs))
	for _, f := range faqs {
		isi, polos := konten.TeksKebijakan(f.Answer)
		list = append(list, knFAQView{ID: f.ID, Tanya: f.Question, Jawab: knHTML(isi), Polos: polos})
	}
	var ld []template.JS
	if len(faqs) > 0 {
		ld = append(ld, knJSONLD(konten.FAQPage(faqs)))
	}
	nama := models.Profil(c.Context()).ApplicationName
	return page(c, "pages/faq", seo.Meta{
		Title:       "FAQ - Pertanyaan yang Sering Diajukan",
		Description: "Jawaban pertanyaan seputar top up game, pulsa, pembayaran dan transaksi di " + nama + ".",
		Canonical:   h.link("/faq"),
	}, web.Map{"FAQ": list, "JSONLD": ld})
}

var knReBukanAngka = regexp.MustCompile(`[^0-9]`)

// Contact menampilkan kontak bisnis, tombol WhatsApp dan media sosial.
func (h HalamanController) Contact(c *web.Context) error {
	p := models.Profil(c.Context())
	wa := knReBukanAngka.ReplaceAllString(p.NoWa, "")
	ld := map[string]any{
		"@context": "https://schema.org", "@type": "Organization", "name": p.ApplicationName,
		"url": h.link("/"),
	}
	if logo := konten.URLPenuh(h.App.Config.URL, p.Logo); logo != "" {
		ld["logo"] = logo
	}
	var same []string
	for _, s := range []string{p.Facebook, p.Instagram, p.Twitter} {
		if strings.HasPrefix(s, "https://") {
			same = append(same, s)
		}
	}
	if len(same) > 0 {
		ld["sameAs"] = same
	}
	if p.BusinessPhone != "" || p.BusinessEmail != "" {
		cp := map[string]any{"@type": "ContactPoint", "contactType": "customer service", "availableLanguage": "Indonesian"}
		if p.BusinessPhone != "" {
			cp["telephone"] = p.BusinessPhone
		}
		if p.BusinessEmail != "" {
			cp["email"] = p.BusinessEmail
		}
		ld["contactPoint"] = cp
	}
	return page(c, "pages/contact", seo.Meta{
		Title:       "Kontak Kami",
		Description: "Hubungi " + p.ApplicationName + " lewat WhatsApp, telepon, email atau media sosial.",
		Canonical:   h.link("/contact"),
	}, web.Map{
		"Kontak": web.Map{
			"Telepon": knStrip(p.BusinessPhone), "Email": knStrip(p.BusinessEmail), "Alamat": knStrip(p.BusinessAddress),
			"WA": wa, "Facebook": knLinkSosial(p.Facebook), "Instagram": knLinkSosial(p.Instagram), "Twitter": knLinkSosial(p.Twitter),
		},
		"JSONLD": []template.JS{knJSONLD(ld)},
	})
}

func knStrip(s string) string {
	if s = strings.TrimSpace(s); s == "" {
		return "-"
	}
	return s
}

// knLinkSosial hanya menerima alamat http(s); selain itu tidak ditampilkan.
func knLinkSosial(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") {
		return s
	}
	return ""
}

// Kebijakan halaman: path -> judul dan kolom profil_aplikasis.
var knKebijakan = map[string]struct {
	Judul, Deskripsi string
	Isi              func(models.ProfilAplikasi) string
}{
	"/privacy-policy": {"Kebijakan Privasi", "Kebijakan privasi: data apa yang dikumpulkan dan bagaimana data pelanggan dijaga.",
		func(p models.ProfilAplikasi) string { return p.PrivacyPolicy }},
	"/refund-policy": {"Kebijakan Refund", "Kebijakan refund: kapan dan bagaimana dana transaksi dikembalikan.",
		func(p models.ProfilAplikasi) string { return p.RefundPolicy }},
	"/term-condition": {"Syarat dan Ketentuan", "Syarat dan ketentuan penggunaan layanan top up dan pembayaran.",
		func(p models.ProfilAplikasi) string { return p.TermsCondition }},
}

// Kebijakan menampilkan salah satu halaman kebijakan sesuai path.
func (h HalamanController) Kebijakan(path string) web.Handler {
	k := knKebijakan[path]
	return func(c *web.Context) error {
		p := models.Profil(c.Context())
		isi, polos := konten.TeksKebijakan(k.Isi(p))
		meta := seo.Meta{Title: k.Judul, Description: k.Deskripsi, Canonical: h.link(path)}
		if strings.TrimSpace(isi) != "" {
			if d := konten.TeksPolos(k.Isi(p), 160); d != "" {
				meta.Description = d
			}
		}
		ld := konten.Breadcrumb(konten.Remah{Nama: "Beranda", URL: h.link("/")}, konten.Remah{Nama: k.Judul, URL: h.link(path)})
		return page(c, "pages/kebijakan", meta, web.Map{
			"Judul": k.Judul, "Isi": knHTML(isi), "Polos": polos, "Kosong": strings.TrimSpace(isi) == "",
			"JSONLD": []template.JS{knJSONLD(ld)},
		})
	}
}
