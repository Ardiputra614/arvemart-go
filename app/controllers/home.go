package controllers

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/seo"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/cachedata"
	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// HomeController menampilkan beranda: banner, layanan populer, kategori dan
// daftar layanan (app/(user)/page.jsx), serta sitemap dan robots.
type HomeController struct{ App *foundation.App }

// perPage adalah jumlah layanan per muatan, sama dengan limit=12 di Next.
const perPage = 12

// ServiceCard adalah satu layanan di beranda.
type ServiceCard struct {
	Name, Href, Logo, Category string
	// Dipakai bila layanan belum punya logo: kotak berwarna berisi inisial.
	Initials string
	Tone     int
}

func cardFor(s models.Service, cat string) ServiceCard {
	href := "/" + s.Slug
	if strings.EqualFold(cat, "pascabayar") {
		href += "/pascabayar"
	}
	logo := deref(s.Logo)
	return ServiceCard{Name: s.Name, Href: href, Logo: logo, Category: cat, Initials: tileInitials(s.Name), Tone: tone(s.Name)}
}

func cardsFor(ctx context.Context, svcs []models.Service) []ServiceCard {
	cats, _ := categoryMap(ctx, svcs)
	out := make([]ServiceCard, 0, len(svcs))
	for _, s := range svcs {
		out = append(out, cardFor(s, cats[s.CategoryID].Name))
	}
	return out
}

// BannerView adalah banner aktif di beranda.
type BannerView struct {
	ID         int64
	Title, Img string
	Link       string
}

// Index menampilkan beranda. ?kategori=ID memilih kategori, ?page=N
// memuat lebih banyak layanan, ?q= mencari layanan.
func (h HomeController) Index(c *web.Context) error {
	ctx := c.Context()
	cats, err := activeCategories(ctx)
	if err != nil {
		return err
	}
	data := web.Map{"Categories": cats, "Selected": int64(0), "SelectedName": "Layanan", "Services": []ServiceCard{},
		"HasMore": false, "NextPage": 2, "Query": "", "Results": []ServiceCard{}}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		rows, err := SearchServices(ctx, toko.Of(h.App), q)
		if err != nil {
			return err
		}
		var res []ServiceCard
		for _, m := range rows {
			slug, _ := m["slug"].(string)
			name, _ := m["name"].(string)
			logo, _ := m["logo"].(string)
			cat, _ := m["category_name"].(string)
			res = append(res, cardFor(models.Service{Name: name, Slug: slug, Logo: &logo}, cat))
		}
		data["Query"], data["Results"] = q, res
	}
	if len(cats) > 0 {
		sel := cats[0]
		if id, err := strconv.ParseInt(c.Query("kategori"), 10, 64); err == nil {
			for _, k := range cats {
				if k.ID == id {
					sel = k
				}
			}
		}
		page := min(max(atoiDefault(c.Query("page"), 1), 1), 50)
		type daftar struct {
			Total int64
			Cards []ServiceCard
		}
		d, err := cachedata.Remember(ctx, "beranda:"+strconv.FormatInt(sel.ID, 10)+":"+strconv.Itoa(page), func() (daftar, error) {
			q, err := shownServices(ctx, toko.Of(h.App))
			if err != nil {
				return daftar{}, err
			}
			q = q.Where("category_id", sel.ID)
			total, err := q.Count(ctx)
			if err != nil {
				return daftar{}, err
			}
			rows, err := q.OrderBy("-display_priority").OrderBy("-id").Limit(page * perPage).Get(ctx)
			if err != nil {
				return daftar{}, err
			}
			return daftar{Total: total, Cards: cardsFor(ctx, rows)}, nil
		})
		if err != nil {
			return err
		}
		data["Selected"], data["SelectedName"] = sel.ID, sel.Name
		data["Services"] = d.Cards
		data["HasMore"] = int64(page*perPage) < d.Total
		data["NextPage"] = page + 1
	}
	popular, err := cachedata.Remember(ctx, "beranda:populer", func() ([]ServiceCard, error) {
		rows, err := PopularServices(ctx, toko.Of(h.App))
		return cardsFor(ctx, rows), err
	})
	if err != nil {
		return err
	}
	data["Popular"] = popular
	data["Banners"] = activeBanners(ctx)
	meta := seo.Meta{
		Title:       "Top Up Game, Pulsa dan Tagihan",
		Description: "Top up game, pulsa, paket data, token listrik dan bayar tagihan dengan cepat dan aman. Bayar apa aja disini!",
		Canonical:   h.App.Config.URL + "/",
		Image:       h.App.Config.URL + "/assets/icons/og.jpg",
	}
	return page(c, "home", meta, data)
}

// activeBanners adalah banner aktif menurut urutan (tabel banners).
func activeBanners(ctx context.Context) []BannerView {
	rows, err := cachedata.Remember(ctx, "banner:aktif", func() ([]models.Banner, error) {
		return database.For[models.Banner](database.Default()).Where("is_active", true).OrderBy("order").OrderBy("id").Get(ctx)
	})
	if err != nil {
		return nil
	}
	out := make([]BannerView, 0, len(rows))
	for _, b := range rows {
		img := deref(b.Image)
		if img == "" {
			continue
		}
		out = append(out, BannerView{ID: b.ID, Title: b.Title, Img: UkuranGambar(img, 1280, 0) + "?v=" + strconv.FormatInt(b.ID, 10), Link: deref(b.Link)})
	}
	return out
}

// SitemapSource menambah URL publik ke /sitemap.xml. Bagian lain (misalnya
// blog di tahap 4) mendaftarkan sumbernya dengan RegisterSitemap.
type SitemapSource func(ctx context.Context, base string) ([]seo.URL, error)

var (
	sitemapMu      sync.Mutex
	sitemapSources []SitemapSource
)

// RegisterSitemap menambah sumber URL sitemap.
func RegisterSitemap(src SitemapSource) {
	sitemapMu.Lock()
	sitemapSources = append(sitemapSources, src)
	sitemapMu.Unlock()
}

// serviceSitemap berisi halaman layanan yang tampil (/{slug} atau
// /{slug}/pascabayar), /cek-transaksi dan /daftar-harga.
func serviceSitemap(ctx context.Context, svc *toko.Service, base string) ([]seo.URL, error) {
	q, err := shownServices(ctx, svc)
	if err != nil {
		return nil, err
	}
	rows, err := q.OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	cats, err := categoryMap(ctx, rows)
	if err != nil {
		return nil, err
	}
	out := []seo.URL{{Loc: base + "/cek-transaksi", ChangeFreq: "daily", Priority: "0.5"},
		{Loc: base + "/daftar-harga", ChangeFreq: "daily", Priority: "0.5"}}
	for _, s := range rows {
		cat, ok := cats[s.CategoryID]
		if ok && !cat.IsActive {
			continue
		}
		card := cardFor(s, cat.Name)
		updated := s.UpdatedAt
		out = append(out, seo.URL{Loc: base + card.Href, LastMod: &updated, ChangeFreq: "daily", Priority: "0.8"})
	}
	return out, nil
}

// Sitemap daftar halaman publik untuk mesin pencari.
func (h HomeController) Sitemap(c *web.Context) error {
	seo.Sitemap(func(r *http.Request) ([]seo.URL, error) {
		base := h.App.Config.URL
		urls := []seo.URL{{Loc: base + "/", ChangeFreq: "daily", Priority: "1.0"}}
		services, err := serviceSitemap(r.Context(), toko.Of(h.App), base)
		if err != nil {
			return nil, err
		}
		urls = append(urls, services...)
		sitemapMu.Lock()
		srcs := append([]SitemapSource(nil), sitemapSources...)
		sitemapMu.Unlock()
		for _, src := range srcs {
			more, err := src(r.Context(), base)
			if err != nil {
				return nil, err
			}
			urls = append(urls, more...)
		}
		return urls, nil
	})(c.Response, c.Request)
	return nil
}

// Robots mengizinkan crawler hanya di production, dan menutup halaman akun,
// riwayat transaksi, API dan admin.
func (h HomeController) Robots(c *web.Context) error {
	seo.Robots(h.App.Config.IsProduction(), h.App.Config.URL+"/sitemap.xml",
		"/admin", "/profile", "/history", "/login", "/register", "/api/", "/transaction/", "/realtime")(c.Response, c.Request)
	return nil
}
