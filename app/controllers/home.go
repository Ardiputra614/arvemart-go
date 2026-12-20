package controllers

import (
	"net/http"

	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/seo"
	"github.com/Ardiputra614/arves-go/web"
)

// HomeController menampilkan beranda. Katalog layanan menyusul di tahap 2.
type HomeController struct{ App *foundation.App }

// Index menampilkan beranda.
func (h HomeController) Index(c *web.Context) error {
	return page(c, "home", seo.Meta{
		Title:       "Top Up Game, Pulsa dan Tagihan",
		Description: "Top up game, pulsa, paket data, token listrik dan bayar tagihan dengan cepat dan aman.",
		Canonical:   h.App.Config.URL + "/",
	}, nil)
}

// Sitemap daftar halaman publik untuk mesin pencari.
func (h HomeController) Sitemap(c *web.Context) error {
	seo.Sitemap(func(_ *http.Request) ([]seo.URL, error) {
		base := h.App.Config.URL
		return []seo.URL{
			{Loc: base + "/", ChangeFreq: "daily", Priority: "1.0"},
		}, nil
	})(c.Response, c.Request)
	return nil
}

// Robots mengizinkan crawler hanya di production, dan menutup halaman akun.
func (h HomeController) Robots(c *web.Context) error {
	seo.Robots(h.App.Config.IsProduction(), h.App.Config.URL+"/sitemap.xml",
		"/admin", "/profile", "/history", "/login", "/register")(c.Response, c.Request)
	return nil
}
