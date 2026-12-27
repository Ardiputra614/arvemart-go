package controllers

import (
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/seo"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/konten"
	"arvemart-go/app/models"
)

// BlogController menampilkan blog publik: daftar artikel (/blog), artikel
// (/blog/{slug}), daftar cerita (/blog/story) dan cerita per halaman
// (/blog/story/{slug}?halaman=N). Semua dirender di server; komentar dan
// rating memakai form biasa (tanpa JavaScript), view dihitung saat halaman
// dibuka (satu IP sekali per 24 jam).
type BlogController struct {
	App   *foundation.App
	Iklan *IklanBlog
	// Adsense adalah ID penerbit; kosong berarti tanpa AdSense.
	Adsense string
}

// Jumlah artikel per halaman di /blog (Next: limit 9) dan cerita (12).
const (
	artikelPerHalaman = 9
	storyPerHalaman   = 12
)

type kartuArtikel struct {
	Judul, Slug, Ringkasan, Gambar, Kategori, Tanggal string
	Dilihat                                           int64
}

type kartuStory struct {
	Judul, Slug, Deskripsi, Gambar, Kategori, Rating string
	Halaman                                          int
	Dilihat                                          int64
}

type linkKategori struct {
	Nama, URL string
	Aktif     bool
}

type komentarView struct {
	Nama, Inisial, Tanggal, Isi string
}

// data menambahkan isian layout blog.
func (b BlogController) data(nav string, d web.Map) web.Map {
	d["Nav"] = nav
	d["Iklan"] = b.Iklan
	d["Adsense"] = b.Adsense
	d["Tahun"] = time.Now().In(konten.WIB).Year()
	d["Domain"] = b.domain()
	d["Bintang"] = []int{5, 4, 3, 2, 1} // terbalik: CSS row-reverse untuk efek hover
	return d
}

// domain adalah nama situs dari APP_URL, misalnya arvemart.com.
func (b BlogController) domain() string {
	if u, err := url.Parse(b.App.Config.URL); err == nil && u.Hostname() != "" {
		return strings.TrimPrefix(u.Hostname(), "www.")
	}
	return "arvemart.com"
}

func (b BlogController) base() string { return strings.TrimRight(b.App.Config.URL, "/") }

// Index menampilkan daftar artikel: pencarian, kategori, artikel utama
// (artikel terbaru di halaman 1 tanpa filter) dan paginasi.
func (b BlogController) Index(c *web.Context) error {
	ctx := c.Context()
	f := konten.Filter{Page: knAngka(c.Query("page")), Limit: artikelPerHalaman,
		Search: c.Query("search"), Category: c.Query("category")}.Rapikan()
	hasil, err := konten.DaftarArtikel(ctx, b.App.DB, f)
	if err != nil {
		return err
	}
	kats, err := konten.Kategoris(ctx, b.App.DB, "article", true)
	if err != nil {
		return err
	}
	var utama *kartuArtikel
	kartu := make([]kartuArtikel, 0, len(hasil.Items))
	for _, a := range hasil.Items {
		kartu = append(kartu, kartuArtikel{Judul: a.Title, Slug: a.Slug, Ringkasan: knStr(a.Excerpt),
			Gambar: knStr(a.CoverImage), Kategori: knStr(a.CategoryName), Tanggal: knTanggalTerbit(a.PublishedAt, a.CreatedAt, false),
			Dilihat: a.ViewCount})
	}
	if f.Page == 1 && f.Search == "" && f.Category == "" && len(kartu) > 0 {
		utama, kartu = &kartu[0], kartu[1:]
	}

	q := url.Values{}
	if f.Category != "" {
		q.Set("category", f.Category)
	}
	canonical := b.base() + "/blog"
	if f.Category != "" {
		canonical += "?" + q.Encode()
	}
	if f.Page > 1 {
		canonical = b.base() + "/blog?" + knDenganPage(q, f.Page)
	}
	if f.Search != "" {
		q.Set("search", f.Search)
	}
	judul := "Blog & Artikel"
	desc := "Temukan artikel menarik seputar tips, trik, berita, dan panduan top up game, pulsa dan PPOB dari ARVE Blog."
	namaKat := ""
	for _, k := range kats {
		if k.Slug == f.Category {
			namaKat = k.Name
			judul = "Artikel " + k.Name
			if k.Description != nil && *k.Description != "" {
				desc = konten.TeksPolos(*k.Description, 160)
			}
		}
	}
	if f.Page > 1 {
		judul += " - Halaman " + strconv.Itoa(f.Page)
	}
	links := []linkKategori{{Nama: "Semua", URL: "/blog" + knCari(f.Search), Aktif: f.Category == ""}}
	for _, k := range kats {
		v := url.Values{"category": {k.Slug}}
		if f.Search != "" {
			v.Set("search", f.Search)
		}
		links = append(links, linkKategori{Nama: k.Name, URL: "/blog?" + v.Encode(), Aktif: k.Slug == f.Category})
	}
	remah := []seo.Crumb{{Name: "Beranda", URL: b.base() + "/"}, {Name: "Blog", URL: b.base() + "/blog"}}
	if namaKat != "" {
		remah = append(remah, seo.Crumb{Name: namaKat, URL: b.base() + "/blog?category=" + url.QueryEscape(f.Category)})
	}
	meta := seo.Meta{Title: judul, Description: desc, Canonical: canonical, NoIndex: f.Search != ""}
	if utama != nil {
		meta.Image = konten.URLPenuh(b.base(), utama.Gambar)
	}
	return page(c, "blog/index", meta, b.data("artikel", web.Map{
		"Utama":    utama,
		"Artikel":  kartu,
		"Kategori": links,
		"Cari":     f.Search,
		"Filter":   f.Category,
		"Paginasi": knPaginasi("/blog", q, f.Page, hasil.TotalPage),
		"JSONLD":   []template.HTML{knJSONLD(seo.Breadcrumbs(remah...))},
	}))
}

// Stories menampilkan daftar cerita bersambung.
func (b BlogController) Stories(c *web.Context) error {
	ctx := c.Context()
	f := konten.Filter{Page: knAngka(c.Query("page")), Limit: storyPerHalaman,
		Search: c.Query("search"), Category: c.Query("category")}.Rapikan()
	hasil, err := konten.DaftarStory(ctx, b.App.DB, f)
	if err != nil {
		return err
	}
	kats, err := konten.Kategoris(ctx, b.App.DB, "story", true)
	if err != nil {
		return err
	}
	kartu := make([]kartuStory, 0, len(hasil.Items))
	for _, s := range hasil.Items {
		kartu = append(kartu, kartuStory{Judul: s.Title, Slug: s.Slug, Deskripsi: knStr(s.Description),
			Gambar: knStr(s.CoverImage), Kategori: knStr(s.CategoryName), Rating: fmt.Sprintf("%.1f", s.AvgRating),
			Halaman: s.TotalPages, Dilihat: s.ViewCount})
	}
	q := url.Values{}
	if f.Category != "" {
		q.Set("category", f.Category)
	}
	canonical := b.base() + "/blog/story"
	if f.Category != "" {
		canonical += "?" + q.Encode()
	}
	if f.Page > 1 {
		canonical = b.base() + "/blog/story?" + knDenganPage(q, f.Page)
	}
	if f.Search != "" {
		q.Set("search", f.Search)
	}
	judul := "Cerita Bersambung"
	namaKat := ""
	for _, k := range kats {
		if k.Slug == f.Category {
			namaKat = k.Name
			judul = "Cerita " + k.Name
		}
	}
	if f.Page > 1 {
		judul += " - Halaman " + strconv.Itoa(f.Page)
	}
	links := []linkKategori{{Nama: "Semua", URL: "/blog/story" + knCari(f.Search), Aktif: f.Category == ""}}
	for _, k := range kats {
		v := url.Values{"category": {k.Slug}}
		if f.Search != "" {
			v.Set("search", f.Search)
		}
		links = append(links, linkKategori{Nama: k.Name, URL: "/blog/story?" + v.Encode(), Aktif: k.Slug == f.Category})
	}
	remah := []seo.Crumb{{Name: "Beranda", URL: b.base() + "/"}, {Name: "Blog", URL: b.base() + "/blog"},
		{Name: "Cerita", URL: b.base() + "/blog/story"}}
	if namaKat != "" {
		remah = append(remah, seo.Crumb{Name: namaKat, URL: canonical})
	}
	meta := seo.Meta{Title: judul, Canonical: canonical, NoIndex: f.Search != "",
		Description: "Nikmati cerita bersambung dengan banyak halaman. Setiap halaman punya rating dan komentar tersendiri."}
	return page(c, "blog/stories", meta, b.data("cerita", web.Map{
		"Cerita":   kartu,
		"Kategori": links,
		"Cari":     f.Search,
		"Filter":   f.Category,
		"Paginasi": knPaginasi("/blog/story", q, f.Page, hasil.TotalPage),
		"JSONLD":   []template.HTML{knJSONLD(seo.Breadcrumbs(remah...))},
	}))
}

// Show menampilkan satu artikel beserta rating dan komentarnya.
func (b BlogController) Show(c *web.Context) error {
	ctx := c.Context()
	a, err := konten.ArtikelBySlug(ctx, b.App.DB, c.Param("slug"))
	if errors.Is(err, konten.ErrTidakAda) {
		return b.tidakAda(c, "Artikel tidak ditemukan", "/blog", "Kembali ke Blog", "artikel")
	}
	if err != nil {
		return err
	}
	target := konten.Target{ArticleID: &a.ID}
	if baru, err := konten.CatatView(ctx, b.App.DB, target, knIP(c), c.Header("User-Agent"), c.Header("Referer")); err != nil {
		return err
	} else if baru {
		a.ViewCount++
	}
	rating, err := konten.RingkasanRating(ctx, b.App.DB, target)
	if err != nil {
		return err
	}
	kom, err := konten.KomentarDisetujui(ctx, b.App.DB, konten.KomentarFilter{ArticleID: &a.ID})
	if err != nil {
		return err
	}

	link := b.base() + "/blog/" + url.PathEscape(a.Slug)
	judul := a.Title
	if a.MetaTitle != nil && strings.TrimSpace(*a.MetaTitle) != "" {
		judul = strings.TrimSpace(*a.MetaTitle)
	}
	desc := knDeskripsi(a.MetaDesc, a.Excerpt, a.Content)
	gambar := konten.URLPenuh(b.base(), knStr(a.CoverImage))
	profil := models.Profil(ctx)
	remah := []seo.Crumb{{Name: "Beranda", URL: b.base() + "/"}, {Name: "Blog", URL: b.base() + "/blog"}}
	if a.CategorySlug != nil {
		remah = append(remah, seo.Crumb{Name: knStr(a.CategoryName), URL: b.base() + "/blog?category=" + url.QueryEscape(*a.CategorySlug)})
	}
	remah = append(remah, seo.Crumb{Name: a.Title, URL: link})
	ld := konten.Artikel(konten.InfoArtikel{Tipe: "BlogPosting", Judul: a.Title, Deskripsi: desc, URL: link, Gambar: gambar,
		Penulis: a.AuthorName, Terbit: a.PublishedAt, Diubah: a.UpdatedAt, Penerbit: profil.ApplicationName,
		LogoPenerbit: konten.URLPenuh(b.base(), profil.Logo), Kategori: knStr(a.CategoryName)})

	meta := seo.Meta{Title: judul, Description: desc, Canonical: link, Image: gambar, Type: "article", SiteName: profil.ApplicationName}
	return page(c, "blog/show", meta, b.data("artikel", web.Map{
		"Artikel": web.Map{
			"Judul": a.Title, "Slug": a.Slug, "Kategori": knStr(a.CategoryName), "KategoriSlug": knStr(a.CategorySlug),
			"Tanggal": knTanggalTerbit(a.PublishedAt, a.CreatedAt, true), "TanggalISO": knISOTerbit(a.PublishedAt, a.CreatedAt),
			"Dilihat": a.ViewCount, "Penulis": a.AuthorName, "Inisial": knInisial(a.AuthorName, "A"),
			"Gambar": knStr(a.CoverImage), "Isi": knHTML(konten.BersihkanHTML(a.Content)),
		},
		"Rating":    web.Map{"Avg": fmt.Sprintf("%.1f", rating.Avg), "Count": rating.Count},
		"RatingIP":  konten.RatingIP(ctx, b.App.DB, target, knIP(c)),
		"Komentar":  knKomentarViews(kom),
		"AksiKomen": "/blog/" + url.PathEscape(a.Slug) + "/komentar",
		"AksiRate":  "/blog/" + url.PathEscape(a.Slug) + "/rating",
		"JSONLD":    []template.HTML{knJSONLD(ld), knJSONLD(seo.Breadcrumbs(remah...))},
	}))
}

// Story menampilkan cerita per halaman: ?halaman=N (mulai 1). Setiap
// halaman punya URL, judul dan canonical sendiri supaya terindeks.
func (b BlogController) Story(c *web.Context) error {
	ctx := c.Context()
	s, pages, err := konten.StoryBySlug(ctx, b.App.DB, c.Param("slug"))
	if errors.Is(err, konten.ErrTidakAda) {
		return b.tidakAda(c, "Cerita tidak ditemukan", "/blog/story", "Kembali ke Daftar Cerita", "cerita")
	}
	if err != nil {
		return err
	}
	nomor := 1
	if h := c.Query("halaman"); h != "" {
		nomor = knAngka(h)
		if nomor < 1 || (nomor > len(pages) && !(nomor == 1 && len(pages) == 0)) {
			return b.tidakAda(c, "Halaman cerita tidak ditemukan", "/blog/story/"+url.PathEscape(s.Slug), "Kembali ke halaman 1", "cerita")
		}
	}
	target := konten.Target{StoryID: &s.ID}
	if baru, err := konten.CatatView(ctx, b.App.DB, target, knIP(c), c.Header("User-Agent"), c.Header("Referer")); err != nil {
		return err
	} else if baru {
		s.ViewCount++
	}
	rating, err := konten.RingkasanRating(ctx, b.App.DB, target)
	if err != nil {
		return err
	}
	var hal *models.BlogStoryPage
	if len(pages) > 0 {
		hal = &pages[nomor-1]
	}
	filter := konten.KomentarFilter{StoryID: &s.ID}
	if hal != nil {
		filter.StoryPageID = &hal.ID
		filter.TanpaHalaman = nomor == 1
	}
	kom, err := konten.KomentarDisetujui(ctx, b.App.DB, filter)
	if err != nil {
		return err
	}

	dasar := b.base() + "/blog/story/" + url.PathEscape(s.Slug)
	link := dasar
	if nomor > 1 {
		link += "?halaman=" + strconv.Itoa(nomor)
	}
	judul := s.Title
	if s.MetaTitle != nil && strings.TrimSpace(*s.MetaTitle) != "" {
		judul = strings.TrimSpace(*s.MetaTitle)
	}
	desc := knDeskripsi(s.MetaDesc, s.Description, "")
	if nomor > 1 {
		judul += " - Halaman " + strconv.Itoa(nomor)
		if hal != nil {
			if hal.Title != nil && *hal.Title != "" {
				judul = s.Title + ": " + *hal.Title + " (Halaman " + strconv.Itoa(nomor) + ")"
			}
			desc = knDeskripsi(nil, nil, hal.Content)
		}
	}
	gambar := konten.URLPenuh(b.base(), knStr(s.CoverImage))
	if hal != nil && nomor > 1 && hal.Image != nil {
		if g := konten.URLPenuh(b.base(), *hal.Image); g != "" {
			gambar = g
		}
	}
	profil := models.Profil(ctx)
	remah := []seo.Crumb{{Name: "Beranda", URL: b.base() + "/"}, {Name: "Blog", URL: b.base() + "/blog"},
		{Name: "Cerita", URL: b.base() + "/blog/story"}, {Name: s.Title, URL: dasar}}
	if nomor > 1 {
		remah = append(remah, seo.Crumb{Name: "Halaman " + strconv.Itoa(nomor), URL: link})
	}
	bagian := 0
	if nomor > 1 {
		bagian = nomor
	}
	ld := konten.Artikel(konten.InfoArtikel{Tipe: "Article", Judul: judul, Deskripsi: desc, URL: link, Gambar: gambar,
		Penulis: s.AuthorName, Terbit: s.PublishedAt, Diubah: s.UpdatedAt, Penerbit: profil.ApplicationName,
		LogoPenerbit: konten.URLPenuh(b.base(), profil.Logo), Kategori: knStr(s.CategoryName), Bagian: bagian})

	var halView web.Map
	nav := []knTautan{}
	for i := range pages {
		u := "/blog/story/" + url.PathEscape(s.Slug)
		if i > 0 {
			u += "?halaman=" + strconv.Itoa(i+1)
		}
		nav = append(nav, knTautan{Nomor: i + 1, URL: u, Aktif: i+1 == nomor})
	}
	sebelum, sesudah := "", ""
	if nomor > 1 {
		sebelum = nav[nomor-2].URL
	}
	if nomor < len(pages) {
		sesudah = nav[nomor].URL
	}
	halID := int64(0)
	if hal != nil {
		halID = hal.ID
		halView = web.Map{"Judul": knStr(hal.Title), "Gambar": knStr(hal.Image),
			"Isi": knHTML(konten.BersihkanHTML(hal.Content))}
	}
	persen := 0
	if len(pages) > 0 {
		persen = nomor * 100 / len(pages)
	}
	meta := seo.Meta{Title: judul, Description: desc, Canonical: link, Image: gambar, Type: "article", SiteName: profil.ApplicationName}
	return page(c, "blog/story", meta, b.data("cerita", web.Map{
		"Cerita": web.Map{
			"Judul": s.Title, "Slug": s.Slug, "Kategori": knStr(s.CategoryName), "Penulis": s.AuthorName,
			"Dilihat": s.ViewCount, "Gambar": knStr(s.CoverImage), "JumlahHalaman": len(pages),
		},
		"Isi":       halView,
		"Nomor":     nomor,
		"Persen":    persen,
		"Navigasi":  nav,
		"Sebelum":   sebelum,
		"Sesudah":   sesudah,
		"Rating":    web.Map{"Avg": fmt.Sprintf("%.1f", rating.Avg), "Count": rating.Count},
		"RatingIP":  konten.RatingIP(ctx, b.App.DB, target, knIP(c)),
		"Komentar":  knKomentarViews(kom),
		"AksiKomen": "/blog/story/" + url.PathEscape(s.Slug) + "/komentar",
		"AksiRate":  "/blog/story/" + url.PathEscape(s.Slug) + "/rating",
		"HalamanID": halID,
		"JSONLD":    []template.HTML{knJSONLD(ld), knJSONLD(seo.Breadcrumbs(remah...))},
	}))
}

// formKomentar adalah isian form komentar di halaman artikel/cerita.
type formKomentar struct {
	UserName    string `form:"user_name"`
	Email       string `form:"email"`
	Content     string `form:"content"`
	Website     string `form:"website"`
	StoryPageID int64  `form:"story_page_id"`
	Halaman     int    `form:"halaman"`
}

// KomentarArtikel menyimpan komentar dari form artikel.
func (b BlogController) KomentarArtikel(c *web.Context) error {
	a, err := konten.ArtikelBySlug(c.Context(), b.App.DB, c.Param("slug"))
	if errors.Is(err, konten.ErrTidakAda) {
		return web.Abort(404, "")
	}
	if err != nil {
		return err
	}
	return b.simpanKomentar(c, konten.Target{ArticleID: &a.ID}, "/blog/"+url.PathEscape(a.Slug))
}

// KomentarStory menyimpan komentar untuk satu halaman cerita.
func (b BlogController) KomentarStory(c *web.Context) error {
	ctx := c.Context()
	s, pages, err := konten.StoryBySlug(ctx, b.App.DB, c.Param("slug"))
	if errors.Is(err, konten.ErrTidakAda) {
		return web.Abort(404, "")
	}
	if err != nil {
		return err
	}
	var f formKomentar
	if err := c.Bind(&f); err != nil {
		return err
	}
	t := konten.Target{StoryID: &s.ID}
	kembali := "/blog/story/" + url.PathEscape(s.Slug)
	for i, p := range pages {
		if p.ID == f.StoryPageID {
			id := p.ID
			t.StoryPageID = &id
			if i > 0 {
				kembali += "?halaman=" + strconv.Itoa(i+1)
			}
		}
	}
	return b.simpanKomentar(c, t, kembali)
}

func (b BlogController) simpanKomentar(c *web.Context, t konten.Target, kembali string) error {
	var f formKomentar
	if err := c.Bind(&f); err != nil {
		return err
	}
	h, err := konten.KirimKomentar(c.Context(), b.App.DB, konten.KomentarBaru{Target: t,
		UserName: f.UserName, Email: f.Email, Content: f.Content, Website: f.Website})
	switch {
	case errors.Is(err, konten.ErrNamaKosong):
		return fieldError("user_name", "Nama wajib diisi")
	case errors.Is(err, konten.ErrIsiKosong):
		return fieldError("content", "Komentar wajib diisi")
	case errors.Is(err, konten.ErrTerlaluPanjang), errors.Is(err, konten.ErrKomentarSama):
		return fieldError("content", knPesan(err))
	case errors.Is(err, konten.ErrEmail):
		return fieldError("email", "Email tidak valid")
	case errors.Is(err, konten.ErrTidakAda):
		return web.Abort(404, "")
	case err != nil:
		return err
	}
	pesan := "Komentar terkirim. Terima kasih!"
	if h.Moderasi {
		pesan = "Komentar terkirim dan akan tampil setelah diperiksa admin."
	}
	c.Session().Flash("komentar", pesan)
	return c.Redirect(kembali + "#komentar")
}

// RatingArtikel menyimpan rating artikel (satu IP satu rating).
func (b BlogController) RatingArtikel(c *web.Context) error {
	a, err := konten.ArtikelBySlug(c.Context(), b.App.DB, c.Param("slug"))
	if errors.Is(err, konten.ErrTidakAda) {
		return web.Abort(404, "")
	}
	if err != nil {
		return err
	}
	return b.simpanRating(c, konten.Target{ArticleID: &a.ID}, "/blog/"+url.PathEscape(a.Slug))
}

// RatingStory menyimpan rating cerita.
func (b BlogController) RatingStory(c *web.Context) error {
	s, _, err := konten.StoryBySlug(c.Context(), b.App.DB, c.Param("slug"))
	if errors.Is(err, konten.ErrTidakAda) {
		return web.Abort(404, "")
	}
	if err != nil {
		return err
	}
	kembali := "/blog/story/" + url.PathEscape(s.Slug)
	if n := knAngka(c.Form("halaman")); n > 1 && n <= 10000 {
		kembali += "?halaman=" + strconv.Itoa(n)
	}
	return b.simpanRating(c, konten.Target{StoryID: &s.ID}, kembali)
}

func (b BlogController) simpanRating(c *web.Context, t konten.Target, kembali string) error {
	nilai := knAngka(c.Form("rating"))
	if nilai < 1 || nilai > 5 {
		return fieldError("rating", "Pilih rating 1 sampai 5")
	}
	if err := konten.SimpanRating(c.Context(), b.App.DB, t, knIP(c), nilai); err != nil {
		return err
	}
	c.Session().Flash("rating", "Rating tersimpan. Terima kasih!")
	return c.Redirect(kembali + "#rating")
}

// tidakAda menampilkan halaman 404 yang ramah (seperti Next) tanpa indeks.
func (b BlogController) tidakAda(c *web.Context, judul, link, teks, nav string) error {
	c.Status(404)
	b.Adsense = "" // halaman tidak ditemukan tanpa iklan (kebijakan AdSense)
	return page(c, "blog/tidak-ada", seo.Meta{Title: judul, NoIndex: true}, b.data(nav, web.Map{
		"Judul": judul, "Link": link, "Teks": teks, "JSONLD": []template.HTML{},
	}))
}

func knKomentarViews(rows []models.BlogComment) []komentarView {
	out := make([]komentarView, 0, len(rows))
	for _, k := range rows {
		out = append(out, komentarView{Nama: k.UserName, Inisial: knInisial(k.UserName, "U"),
			Tanggal: konten.TanggalPendekTanpaTahun(k.CreatedAt), Isi: k.Content})
	}
	return out
}

// knDeskripsi memilih meta_desc, lalu ringkasan, lalu awal isi (maks 160).
func knDeskripsi(meta, ringkas *string, isi string) string {
	for _, p := range []*string{meta, ringkas} {
		if p != nil && strings.TrimSpace(*p) != "" {
			return konten.TeksPolos(*p, 160)
		}
	}
	return konten.TeksPolos(isi, 160)
}

func knDenganPage(q url.Values, page int) string {
	v := url.Values{}
	for k, val := range q {
		v[k] = val
	}
	v.Set("page", strconv.Itoa(page))
	return v.Encode()
}

func knCari(s string) string {
	if s == "" {
		return ""
	}
	return "?" + url.Values{"search": {s}}.Encode()
}

func knPesan(err error) string {
	s := err.Error()
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
