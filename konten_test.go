package main

import (
	"context"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"

	"arvemart-go/app/konten"
	"arvemart-go/app/models"
)

// Tes tahap 4: blog, komentar, rating, view, halaman kebijakan, API JSON.

func knPtr[T any](v T) *T { return &v }

// setupKonten seperti setup, tetapi IP pengunjung boleh dipilih lewat
// X-Forwarded-For (httptest memakai RemoteAddr 192.0.2.1 sebagai "proxy").
// Dengan KONTEN_TEST_DB dan KONTEN_TEST_DSN (misalnya postgres dan DSN
// database kosong khusus tes) tes konten berjalan di database asli:
//
//	KONTEN_TEST_DB=postgres KONTEN_TEST_DSN=postgres://... go test -run 'Blog|Komentar|Rating|View|API|Kebijakan|Sitemap|Laporan' .
func setupKonten(t *testing.T) (*foundation.App, *arvestest.Client) {
	t.Helper()
	t.Setenv("TRUSTED_PROXIES", "192.0.2.1")
	t.Setenv("APP_URL", "https://arvemart.test")
	db, dsn := os.Getenv("KONTEN_TEST_DB"), os.Getenv("KONTEN_TEST_DSN")
	if db == "" || dsn == "" {
		return setup(t)
	}
	t.Setenv("DB_CONNECTION", db)
	t.Setenv("DB_DSN", dsn)
	t.Setenv("APP_KEY", "base64:q83vEjRWeJCrze8SNFZ4kKvN7xI0VniQq83vEjRWeJA=")
	t.Setenv("APP_ENV", "testing")
	t.Setenv("MAIL_DRIVER", "log")
	t.Setenv("LOG_LEVEL", "error")
	app, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	arvestest.RefreshDatabase(t, app.DB)
	t.Cleanup(func() { app.DB.Close() })
	return app, arvestest.New(t, app.Handler())
}

// knKlien membuat browser baru dengan IP tertentu.
func knKlien(t *testing.T, app *foundation.App, ip string) *arvestest.Client {
	c := arvestest.New(t, app.Handler())
	c.Headers["X-Forwarded-For"] = ip
	return c
}

type dataBlog struct {
	Kategori, KategoriStory models.BlogCategory
	Artikel, Draft          models.BlogArticle
	Story                   models.BlogStory
	Hal1, Hal2              models.BlogStoryPage
}

func isiBlog(t *testing.T, app *foundation.App) dataBlog {
	t.Helper()
	ctx := context.Background()
	var d dataBlog
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	d.Kategori = models.BlogCategory{Name: "Tips Game", Slug: "tips-game", Type: "article", IsActive: true, Order: 1}
	must(database.For[models.BlogCategory](app.DB).Create(ctx, &d.Kategori))
	d.KategoriStory = models.BlogCategory{Name: "Horor", Slug: "horor", Type: "story", IsActive: true, Order: 2}
	must(database.For[models.BlogCategory](app.DB).Create(ctx, &d.KategoriStory))
	terbit := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	d.Artikel = models.BlogArticle{Title: "Cara Top Up Diamond", Slug: "cara-top-up-diamond", Excerpt: knPtr("Panduan singkat top up."),
		Content:    `<p style="text-align: center">Halo <b>gamer</b></p><script>alert('x')</script><img src=x onerror="alert(1)"><img src="https://res.cloudinary.com/a.jpg" onerror="alert(2)">`,
		CoverImage: knPtr("https://res.cloudinary.com/cover.jpg"), CategoryID: d.Kategori.ID, AuthorName: "Ardi", Status: "published",
		MetaTitle: knPtr("Top Up Diamond Murah dan Cepat"), MetaDesc: knPtr("Panduan lengkap top up diamond termurah."), PublishedAt: &terbit}
	must(database.For[models.BlogArticle](app.DB).Create(ctx, &d.Artikel))
	d.Draft = models.BlogArticle{Title: "Artikel Rahasia", Slug: "artikel-rahasia", Content: "<p>draf</p>", CategoryID: d.Kategori.ID,
		AuthorName: "Admin", Status: "draft"}
	must(database.For[models.BlogArticle](app.DB).Create(ctx, &d.Draft))
	d.Story = models.BlogStory{Title: "Rumah Tua", Slug: "rumah-tua", Description: knPtr("Cerita horor bersambung."),
		CategoryID: d.KategoriStory.ID, AuthorName: "Rina", Status: "published", TotalPages: 2, PublishedAt: &terbit}
	must(database.For[models.BlogStory](app.DB).Create(ctx, &d.Story))
	d.Hal1 = models.BlogStoryPage{StoryID: d.Story.ID, PageNum: 1, Title: knPtr("Awal"), Content: "<p>Malam itu sunyi.</p>"}
	must(database.For[models.BlogStoryPage](app.DB).Create(ctx, &d.Hal1))
	d.Hal2 = models.BlogStoryPage{StoryID: d.Story.ID, PageNum: 2, Title: knPtr("Pintu"), Content: "<p>Pintu terbuka sendiri.</p><iframe src=\"https://evil.test\"></iframe>"}
	must(database.For[models.BlogStoryPage](app.DB).Create(ctx, &d.Hal2))
	return d
}

func TestBlogHalamanDanSEO(t *testing.T) {
	app, c := setupKonten(t)
	d := isiBlog(t, app)

	c.Get("/blog").AssertOK().AssertSee(
		"<title>Blog &amp; Artikel - ARVEMART</title>",
		`<link rel="canonical" href="https://arvemart.test/blog">`,
		"Cara Top Up Diamond", "Tips Game", `"@type":"BreadcrumbList"`,
	).AssertDontSee("Artikel Rahasia", "noindex")
	c.Get("/blog?category=tips-game").AssertOK().AssertSee("Cara Top Up Diamond",
		`<link rel="canonical" href="https://arvemart.test/blog?category=tips-game">`)
	c.Get("/blog?category=tidak-ada").AssertOK().AssertSee("Belum ada artikel").AssertDontSee("Cara Top Up Diamond")
	c.Get("/blog?search=diamond").AssertOK().AssertSee("Cara Top Up Diamond", "noindex")
	c.Get("/blog?search=zzz").AssertOK().AssertSee("Artikel tidak ditemukan")

	r := c.Get("/blog/cara-top-up-diamond").AssertOK().AssertSee(
		"<title>Top Up Diamond Murah dan Cepat - ARVEMART</title>",
		`<meta name="description" content="Panduan lengkap top up diamond termurah.">`,
		`<link rel="canonical" href="https://arvemart.test/blog/cara-top-up-diamond">`,
		`<meta property="og:image" content="https://res.cloudinary.com/cover.jpg">`,
		`<meta property="og:type" content="article">`,
		`"@type":"BlogPosting"`, `"@type":"BreadcrumbList"`, `"datePublished":"2026-12-01T03:00:00Z"`,
		`<p class="ta-center">Halo <b>gamer</b></p>`, `src="https://res.cloudinary.com/a.jpg"`,
		"1 Desember 2026", "1 pembaca", "Rating Artikel", "Belum ada komentar",
	)
	r.AssertDontSee("alert(", "onerror", "<script>alert")
	if csp := r.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "img-src 'self' data: https:") || !strings.Contains(csp, "script-src 'self' https:") {
		t.Fatalf("CSP halaman blog = %q", csp)
	}
	c.Get("/blog/artikel-rahasia").AssertStatus(404).AssertSee("Artikel tidak ditemukan", "noindex")
	c.Get("/blog/tidak-ada-sama-sekali").AssertStatus(404)

	c.Get("/blog/story").AssertOK().AssertSee("Rumah Tua", "2 hal", "Horor", `<link rel="canonical" href="https://arvemart.test/blog/story">`)
	c.Get("/blog/story/rumah-tua").AssertOK().AssertSee(
		"<title>Rumah Tua - ARVEMART</title>", `<link rel="canonical" href="https://arvemart.test/blog/story/rumah-tua">`,
		"Halaman 1 dari 2", "Malam itu sunyi.", `"@type":"Article"`, `href="/blog/story/rumah-tua?halaman=2"`,
	).AssertDontSee("Pintu terbuka")
	c.Get("/blog/story/rumah-tua?halaman=2").AssertOK().AssertSee(
		"Rumah Tua: Pintu (Halaman 2)", `<link rel="canonical" href="https://arvemart.test/blog/story/rumah-tua?halaman=2">`,
		"Pintu terbuka sendiri.", "Komentar Hal. 2", `"pagination":"2"`,
	).AssertDontSee("<iframe", "evil.test")
	c.Get("/blog/story/rumah-tua?halaman=9").AssertStatus(404)
	c.Get("/blog/story/rumah-tua?halaman=abc").AssertStatus(404)
	_ = d
}

func TestHalamanKebijakanFAQKontak(t *testing.T) {
	app, c := setupKonten(t)
	ctx := context.Background()
	_, err := database.For[models.ProfilAplikasi](app.DB).Where("id", ">", 0).Update(ctx, map[string]any{
		"privacy_policy":  "Kebijakan ARVESHOP\nBaris dua <script>alert(1)</script>",
		"refund_policy":   `<p>Refund <b>3 hari</b></p><img src=x onerror="alert(1)"><script>alert(2)</script>`,
		"terms_condition": "", "no_wa": "+62 812-3456", "facebook": "javascript:alert(1)",
		"instagram": "https://instagram.com/arvemart", "business_email": "cs@arvemart.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	c.Get("/privacy-policy").AssertOK().AssertSee(
		"<title>Kebijakan Privasi - ARVEMART</title>", `<link rel="canonical" href="https://arvemart.test/privacy-policy">`,
		`<span class="sorot-merek">ARVESHOP</span>`, "whitespace-pre-wrap", "&lt;script&gt;",
	).AssertDontSee("<script>alert")
	c.Get("/refund-policy").AssertOK().AssertSee("Kebijakan Refund", "<b>3 hari</b>").AssertDontSee("onerror", "<script>alert")
	c.Get("/term-condition").AssertOK().AssertSee("Syarat dan Ketentuan", "Data tidak ditemukan")

	for _, f := range []models.Faq{{Question: "Berapa lama proses?", Answer: "Biasanya 1-5 menit.\n<b>cepat</b>", Order: 2}, {Question: "Apakah aman?", Answer: "Aman", Order: 1}} {
		f := f
		if err := database.For[models.Faq](app.DB).Create(ctx, &f); err != nil {
			t.Fatal(err)
		}
	}
	r := c.Get("/faq").AssertOK().AssertSee(`"@type":"FAQPage"`, `"name":"Apakah aman?"`, "Berapa lama proses?",
		`<link rel="canonical" href="https://arvemart.test/faq">`)
	if strings.Index(r.Body, "Apakah aman?") > strings.Index(r.Body, "Berapa lama proses?") {
		t.Fatal("FAQ harus urut kolom order")
	}
	c.Get("/contact").AssertOK().AssertSee("Kontak Kami", "https://wa.me/628123456", "https://instagram.com/arvemart",
		"mailto:cs@arvemart.test", `"@type":"Organization"`).AssertDontSee("javascript:alert")
}

func TestKomentarFormDanAntiSpam(t *testing.T) {
	app, _ := setupKonten(t)
	d := isiBlog(t, app)
	ctx := context.Background()
	c := knKlien(t, app, "10.0.0.1")
	c.Get("/blog/cara-top-up-diamond")
	c.Post("/blog/cara-top-up-diamond/komentar", arvestest.Form{"user_name": "Budi", "content": "Mantap, berhasil!"}).
		AssertRedirect("/blog/cara-top-up-diamond#komentar")
	c.Get("/blog/cara-top-up-diamond").AssertSee("Komentar terkirim", "Mantap, berhasil!", "Komentar (1)")

	// Isi sama ditolak.
	c.Post("/blog/cara-top-up-diamond/komentar", arvestest.Form{"user_name": "Budi", "content": "Mantap, berhasil!"}).AssertStatus(303)
	c.Get("/blog/cara-top-up-diamond").AssertSee("Komentar yang sama sudah dikirim")
	// Honeypot: dianggap berhasil, tidak disimpan.
	c.Post("/blog/cara-top-up-diamond/komentar", arvestest.Form{"user_name": "Bot", "content": "beli murah", "website": "http://spam.test"}).
		AssertRedirect("/blog/cara-top-up-diamond#komentar")
	// Banyak link: disimpan tapi menunggu moderasi, tidak tampil.
	c.Post("/blog/cara-top-up-diamond/komentar", arvestest.Form{"user_name": "Promo", "content": "cek https://a.test https://b.test https://c.test"}).
		AssertRedirect("/blog/cara-top-up-diamond#komentar")
	c.Get("/blog/cara-top-up-diamond").AssertSee("akan tampil setelah diperiksa admin").AssertDontSee("https://a.test", "beli murah")
	n, _ := database.For[models.BlogComment](app.DB).Count(ctx)
	if n != 2 {
		t.Fatalf("komentar tersimpan = %d, mau 2 (biasa + moderasi)", n)
	}
	// Batas 5 kiriman per 10 menit per IP (sudah 4).
	c.Post("/blog/cara-top-up-diamond/komentar", arvestest.Form{"user_name": "Budi", "content": "ke lima"}).AssertStatus(303)
	c.Post("/blog/cara-top-up-diamond/komentar", arvestest.Form{"user_name": "Budi", "content": "ke enam"}).AssertStatus(429)
	// IP lain belum terkena batas.
	c2 := knKlien(t, app, "10.0.0.2")
	c2.Get("/blog/story/rumah-tua?halaman=2")
	c2.Post("/blog/story/rumah-tua/komentar", arvestest.Form{"user_name": "Sari", "content": "Seram!", "story_page_id": knItoa(d.Hal2.ID)}).
		AssertRedirect("/blog/story/rumah-tua?halaman=2#komentar")
	c2.Get("/blog/story/rumah-tua?halaman=2").AssertSee("Seram!")
	c2.Get("/blog/story/rumah-tua").AssertDontSee("Seram!")
	// Validasi.
	c2.Post("/blog/cara-top-up-diamond/komentar", arvestest.Form{"user_name": "", "content": "x"}).AssertStatus(303)
	c2.Get("/blog/cara-top-up-diamond").AssertSee("Nama wajib diisi")
	// Tanpa token CSRF ditolak.
	c3 := knKlien(t, app, "10.0.0.3")
	c3.Post("/blog/cara-top-up-diamond/komentar", arvestest.Form{"user_name": "X", "content": "y", "_token": "salah"}).AssertStatus(419)
}

func TestRatingSatuPerIP(t *testing.T) {
	app, _ := setupKonten(t)
	d := isiBlog(t, app)
	ctx := context.Background()
	a := knKlien(t, app, "10.0.1.1")
	a.Get("/blog/cara-top-up-diamond")
	a.Post("/blog/cara-top-up-diamond/rating", arvestest.Form{"rating": "5"}).AssertRedirect("/blog/cara-top-up-diamond#rating")
	a.Post("/blog/cara-top-up-diamond/rating", arvestest.Form{"rating": "3"}).AssertRedirect("/blog/cara-top-up-diamond#rating")
	a.Get("/blog/cara-top-up-diamond").AssertSee("Rating tersimpan", "Rating kamu: 3 bintang", ">3.0<", "1 rating")
	b := knKlien(t, app, "10.0.1.2")
	b.Get("/blog/cara-top-up-diamond")
	b.Post("/blog/cara-top-up-diamond/rating", arvestest.Form{"rating": "4"})
	b.Get("/blog/cara-top-up-diamond").AssertSee(">3.5<", "2 rating")
	b.Post("/blog/cara-top-up-diamond/rating", arvestest.Form{"rating": "9"}).AssertStatus(303)
	if n, _ := database.For[models.BlogRating](app.DB).Where("article_id", d.Artikel.ID).Count(ctx); n != 2 {
		t.Fatalf("rating tersimpan = %d", n)
	}

	// Story: avg_rating dan rating_count di blog_stories ikut diperbarui.
	a.Get("/blog/story/rumah-tua?halaman=2")
	a.Post("/blog/story/rumah-tua/rating", arvestest.Form{"rating": "4", "halaman": "2"}).AssertRedirect("/blog/story/rumah-tua?halaman=2#rating")
	b.Get("/blog/story/rumah-tua")
	b.Post("/blog/story/rumah-tua/rating", arvestest.Form{"rating": "5"}).AssertRedirect("/blog/story/rumah-tua#rating")
	b.Post("/blog/story/rumah-tua/rating", arvestest.Form{"rating": "2"})
	s, _ := database.For[models.BlogStory](app.DB).Find(ctx, d.Story.ID)
	if s.RatingCount != 2 || s.AvgRating != 3 {
		t.Fatalf("rating story = %v (%d), mau 3 (2)", s.AvgRating, s.RatingCount)
	}

	// API: IP ketiga memberi rating lewat JSON.
	cAPI := knKlien(t, app, "10.0.1.3")
	cAPI.Get("/blog")
	cAPI.JSON("POST", "/api/blog/ratings", map[string]any{"article_id": d.Artikel.ID, "rating": 5}).AssertStatus(201)
	cAPI.JSON("POST", "/api/blog/ratings", map[string]any{"article_id": d.Artikel.ID, "rating": 1}).AssertStatus(201)
	var got struct {
		Message string `json:"message"`
		Data    struct {
			Avg   float64 `json:"avg"`
			Count int     `json:"count"`
		} `json:"data"`
	}
	cAPI.Get("/api/blog/ratings?article_id=" + knItoa(d.Artikel.ID)).AssertOK().AssertJSON(&got)
	if got.Data.Count != 3 || got.Data.Avg != 2.67 {
		t.Fatalf("rating API = %+v", got)
	}
	cAPI.JSON("POST", "/api/blog/ratings", map[string]any{"article_id": d.Artikel.ID, "rating": 0}).AssertStatus(400)
	cAPI.JSON("POST", "/api/blog/ratings", map[string]any{"rating": 3}).AssertStatus(400)
	cAPI.JSON("POST", "/api/blog/ratings", map[string]any{"article_id": d.Draft.ID, "rating": 3}).AssertStatus(404)
	cAPI.Get("/api/blog/ratings").AssertStatus(400)
}

func TestViewTidakDobelPerIP(t *testing.T) {
	app, _ := setupKonten(t)
	d := isiBlog(t, app)
	ctx := context.Background()
	baca := func() (int64, int64) {
		a, _ := database.For[models.BlogArticle](app.DB).Find(ctx, d.Artikel.ID)
		n, _ := database.For[models.BlogView](app.DB).Where("article_id", d.Artikel.ID).Count(ctx)
		return a.ViewCount, n
	}
	a := knKlien(t, app, "10.0.2.1")
	a.Get("/blog/cara-top-up-diamond").AssertSee("1 pembaca")
	a.Get("/blog/cara-top-up-diamond").AssertSee("1 pembaca")
	a.Get("/api/blog/articles/cara-top-up-diamond").AssertOK()
	a.JSON("POST", "/api/blog/views", map[string]any{"article_id": d.Artikel.ID}).AssertStatus(201)
	if vc, n := baca(); vc != 1 || n != 1 {
		t.Fatalf("satu IP: view_count=%d blog_views=%d, mau 1 dan 1", vc, n)
	}
	b := knKlien(t, app, "10.0.2.2")
	b.Get("/blog/cara-top-up-diamond").AssertSee("2 pembaca")
	bot := knKlien(t, app, "10.0.2.3")
	bot.Headers["User-Agent"] = "Mozilla/5.0 (compatible; Googlebot/2.1)"
	bot.Get("/blog/cara-top-up-diamond").AssertOK()
	if vc, n := baca(); vc != 2 || n != 2 {
		t.Fatalf("dua IP + bot: view_count=%d blog_views=%d, mau 2 dan 2", vc, n)
	}
	// Lewat 24 jam: dihitung lagi.
	if _, err := database.For[models.BlogView](app.DB).Where("article_id", d.Artikel.ID).
		Update(ctx, map[string]any{"created_at": time.Now().Add(-25 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	a.Get("/blog/cara-top-up-diamond").AssertSee("3 pembaca")

	// Story lewat API view.
	c := knKlien(t, app, "10.0.2.4")
	c.Get("/blog")
	c.JSON("POST", "/api/blog/views", map[string]any{"story_id": d.Story.ID}).AssertStatus(201)
	c.JSON("POST", "/api/blog/views", map[string]any{"story_id": d.Story.ID}).AssertStatus(201)
	s, _ := database.For[models.BlogStory](app.DB).Find(ctx, d.Story.ID)
	if s.ViewCount != 1 {
		t.Fatalf("story view_count = %d", s.ViewCount)
	}
	c.JSON("POST", "/api/blog/views", map[string]any{}).AssertStatus(400)
	c.JSON("POST", "/api/blog/views", map[string]any{"article_id": d.Draft.ID}).AssertStatus(404)
}

// knKunci mengembalikan nama kunci objek JSON, terurut.
func knKunci(m map[string]any) string {
	var k []string
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return strings.Join(k, ",")
}

func knItoa(n int64) string { return strconv.FormatInt(n, 10) }

func blogSitemap(app *foundation.App) ([]string, error) {
	urls, err := konten.BlogSitemapURLs(context.Background(), app.DB, app.Config.URL)
	out := make([]string, 0, len(urls))
	for _, u := range urls {
		out = append(out, u.Loc)
	}
	return out, err
}

func TestAPIBlogBentukSamaDenganNext(t *testing.T) {
	app, _ := setupKonten(t)
	d := isiBlog(t, app)
	c := knKlien(t, app, "10.0.3.1")

	var list struct {
		Message string           `json:"message"`
		Data    []map[string]any `json:"data"`
		Meta    map[string]any   `json:"meta"`
	}
	c.Get("/api/blog/articles?limit=5").AssertOK().AssertJSON(&list)
	if list.Message != "Berhasil" || len(list.Data) != 1 {
		t.Fatalf("daftar artikel = %+v", list)
	}
	if got, want := knKunci(list.Data[0]), "author_name,category_id,category_name,category_slug,cover_image,created_at,excerpt,id,is_featured,published_at,slug,status,title,view_count"; got != want {
		t.Fatalf("kunci artikel:\n got %s\nwant %s", got, want)
	}
	if got := knKunci(list.Meta); got != "limit,page,total,total_page" || list.Meta["limit"].(float64) != 5 {
		t.Fatalf("meta = %v", list.Meta)
	}
	if list.Data[0]["category_name"] != "Tips Game" {
		t.Fatalf("category_name = %v", list.Data[0]["category_name"])
	}
	c.Get("/api/blog/articles?limit=999&page=-3").AssertOK().AssertJSON(&list)
	if list.Meta["limit"].(float64) != 50 || list.Meta["page"].(float64) != 1 {
		t.Fatalf("limit/page tidak dirapikan: %v", list.Meta)
	}
	c.Get("/api/blog/articles?category=tips-game&search=DIAMOND").AssertOK().AssertJSON(&list)
	if len(list.Data) != 1 {
		t.Fatal("filter kategori + pencarian gagal")
	}

	var one struct {
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	}
	c.Get("/api/blog/articles/cara-top-up-diamond").AssertOK().AssertJSON(&one)
	for _, k := range []string{"id", "title", "slug", "excerpt", "content", "cover_image", "cover_image_pid", "category_id", "author_name",
		"status", "is_featured", "meta_title", "meta_desc", "view_count", "published_at", "created_at", "updated_at", "category_name", "category_slug"} {
		if _, ok := one.Data[k]; !ok {
			t.Errorf("detail artikel tanpa kunci %q", k)
		}
	}
	var gagal map[string]any
	c.Get("/api/blog/articles/artikel-rahasia").AssertStatus(404).AssertJSON(&gagal)
	if gagal["success"] != false || gagal["message"] != "Artikel tidak ditemukan" {
		t.Fatalf("galat = %v", gagal)
	}

	list.Data = nil
	c.Get("/api/blog/stories").AssertOK().AssertJSON(&list)
	if got, want := knKunci(list.Data[0]), "author_name,avg_rating,category_id,category_name,category_slug,cover_image,created_at,description,id,published_at,rating_count,slug,status,title,total_pages,view_count"; got != want {
		t.Fatalf("kunci story:\n got %s\nwant %s", got, want)
	}
	var st struct {
		Data  map[string]any   `json:"data"`
		Pages []map[string]any `json:"pages"`
	}
	c.Get("/api/blog/stories/rumah-tua").AssertOK().AssertJSON(&st)
	if len(st.Pages) != 2 || knKunci(st.Pages[0]) != "content,created_at,id,image,page_num,story_id,title,updated_at" || st.Data["category_slug"] != "horor" {
		t.Fatalf("story detail = %v", st)
	}

	list.Data = nil
	c.Get("/api/blog/categories?type=story").AssertOK().AssertJSON(&list)
	if len(list.Data) != 1 || knKunci(list.Data[0]) != "description,id,image,is_active,name,order,slug,type" {
		t.Fatalf("kategori = %v", list.Data)
	}

	// Komentar lewat API: email tidak pernah keluar.
	c.Get("/blog")
	var kom struct {
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	}
	c.JSON("POST", "/api/blog/comments", map[string]any{"user_name": "Andi", "email": "andi@contoh.com", "content": "Bagus", "article_id": d.Artikel.ID}).
		AssertStatus(201).AssertJSON(&kom)
	if kom.Message != "Komentar berhasil dikirim" || kom.Data["email"] != nil || kom.Data["is_approved"] != true {
		t.Fatalf("komentar API = %+v", kom)
	}
	c.JSON("POST", "/api/blog/comments", map[string]any{"user_name": "Andi", "content": "x"}).AssertStatus(400)
	c.JSON("POST", "/api/blog/comments", map[string]any{"user_name": "Andi", "content": "x", "story_id": d.Story.ID, "story_page_id": 99999}).AssertStatus(404)
	list.Data = nil
	c.Get("/api/blog/comments?article_id=" + knItoa(d.Artikel.ID)).AssertOK().AssertJSON(&list)
	if len(list.Data) != 1 || list.Data[0]["email"] != nil || list.Data[0]["user_name"] != "Andi" {
		t.Fatalf("daftar komentar = %v", list.Data)
	}
	if !strings.Contains(knKunci(list.Data[0]), "article_id,content,created_at,email,id,is_approved,story_id,story_page_id") {
		t.Fatalf("kunci komentar = %s", knKunci(list.Data[0]))
	}
	// API POST tanpa token CSRF dari browser yang punya sesi ditolak.
	tanpa := knKlien(t, app, "10.0.3.9")
	tanpa.JSON("POST", "/api/blog/comments", map[string]any{"user_name": "A", "content": "b", "article_id": d.Artikel.ID}).AssertStatus(419)
}

func TestAPIFAQBannerProfil(t *testing.T) {
	app, c := setupKonten(t)
	ctx := context.Background()
	if err := database.For[models.Faq](app.DB).Create(ctx, &models.Faq{Question: "Q", Answer: "A", Order: 1}); err != nil {
		t.Fatal(err)
	}
	b1 := models.Banner{Title: "Promo", IsActive: true, Order: 1, Image: knPtr("https://res.cloudinary.com/b.jpg")}
	b2 := models.Banner{Title: "Mati", IsActive: false, Order: 0}
	b3 := models.Banner{Title: "Terhapus", IsActive: true, Order: 0}
	for _, b := range []*models.Banner{&b1, &b2, &b3} {
		if err := database.For[models.Banner](app.DB).Create(ctx, b); err != nil {
			t.Fatal(err)
		}
	}
	database.For[models.Banner](app.DB).Where("id", b3.ID).Delete(ctx)

	var faq struct {
		Code int              `json:"code"`
		Data []map[string]any `json:"data"`
	}
	c.Get("/api/faq").AssertOK().AssertJSON(&faq)
	if faq.Code != 200 || len(faq.Data) != 1 || knKunci(faq.Data[0]) != "answer,created_at,id,order,question,updated_at" {
		t.Fatalf("faq = %+v", faq)
	}
	var ban struct {
		Message string           `json:"message"`
		Data    []map[string]any `json:"data"`
	}
	c.Get("/api/banners").AssertOK().AssertJSON(&ban)
	if len(ban.Data) != 1 || ban.Data[0]["title"] != "Promo" {
		t.Fatalf("banner = %+v", ban)
	}
	var prof struct {
		Code int            `json:"code"`
		Data map[string]any `json:"data"`
	}
	c.Get("/api/profil-aplikasi").AssertOK().AssertJSON(&prof)
	if prof.Code != 200 || prof.Data["application_name"] == nil {
		t.Fatalf("profil = %+v", prof)
	}
	if _, ada := prof.Data["saldo"]; ada {
		t.Fatal("saldo tidak boleh dikirim ke publik")
	}
	if _, ada := prof.Data["saldo_vip"]; ada {
		t.Fatal("saldo_vip tidak boleh dikirim ke publik")
	}
	if _, err := database.For[models.ProfilAplikasi](app.DB).Where("id", ">", 0).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	c.Get("/api/profil-aplikasi").AssertStatus(404).AssertSee(`"code":404`)
}

func TestSitemapBlog(t *testing.T) {
	app, _ := setupKonten(t)
	isiBlog(t, app)
	urls, err := blogSitemap(app)
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(urls, "\n")
	for _, want := range []string{"https://arvemart.test/blog", "https://arvemart.test/blog/story",
		"https://arvemart.test/blog/cara-top-up-diamond", "https://arvemart.test/blog/story/rumah-tua",
		"https://arvemart.test/blog/story/rumah-tua?halaman=2", "https://arvemart.test/blog?category=tips-game"} {
		if !strings.Contains(all+"\n", want+"\n") {
			t.Errorf("sitemap tanpa %s", want)
		}
	}
	if strings.Contains(all, "artikel-rahasia") {
		t.Error("draf masuk sitemap")
	}
	if u, _ := url.Parse(urls[0]); u.Host != "arvemart.test" {
		t.Error("host sitemap salah")
	}
}

// Sitemap utama memuat halaman kebijakan dan blog dari tahap 4.
func TestSitemapMemuatKonten(t *testing.T) {
	_, c := setup(t)
	c.Get("/sitemap.xml").AssertOK().AssertSee("/faq", "/privacy-policy", "/blog")
	c.Get("/").AssertOK().AssertSee(`href="/blog"`)
}
