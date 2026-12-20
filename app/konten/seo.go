package konten

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/seo"

	"arvemart-go/app/models"
)

// BlogSitemapURLs mengembalikan URL blog untuk sitemap.xml: daftar artikel,
// daftar story, kategori, setiap artikel dan story terbit, dan halaman
// story ke-2 dan seterusnya (?halaman=N). HomeController memanggilnya:
//
//	urls, err := konten.BlogSitemapURLs(ctx, app.DB, app.Config.URL)
func BlogSitemapURLs(ctx context.Context, db *database.DB, baseURL string) ([]seo.URL, error) {
	base := strings.TrimRight(baseURL, "/")
	urls := []seo.URL{
		{Loc: base + "/blog", ChangeFreq: "daily", Priority: "0.8"},
		{Loc: base + "/blog/story", ChangeFreq: "daily", Priority: "0.7"},
	}
	kats, err := Kategoris(ctx, db, "", false)
	if err != nil {
		return nil, err
	}
	for _, k := range kats {
		if k.Type != "story" {
			urls = append(urls, seo.URL{Loc: base + "/blog?category=" + url.QueryEscape(k.Slug), ChangeFreq: "weekly", Priority: "0.5"})
		}
		if k.Type != "article" {
			urls = append(urls, seo.URL{Loc: base + "/blog/story?category=" + url.QueryEscape(k.Slug), ChangeFreq: "weekly", Priority: "0.5"})
		}
	}
	err = database.For[models.BlogArticle](db).Select("id", "slug", "updated_at", "published_at").
		Where("status", StatusTerbit).WhereNotNull("published_at").
		Chunk(ctx, 500, func(rows []models.BlogArticle) error {
			for _, a := range rows {
				mod := a.UpdatedAt
				urls = append(urls, seo.URL{Loc: base + "/blog/" + url.PathEscape(a.Slug), LastMod: &mod, ChangeFreq: "weekly", Priority: "0.7"})
			}
			return nil
		})
	if err != nil {
		return nil, err
	}
	var stories []models.BlogStory
	err = database.For[models.BlogStory](db).Select("id", "slug", "updated_at", "published_at", "total_pages").
		Where("status", StatusTerbit).WhereNotNull("published_at").
		Chunk(ctx, 500, func(rows []models.BlogStory) error {
			stories = append(stories, rows...)
			return nil
		})
	if err != nil {
		return nil, err
	}
	jumlah, err := jumlahHalamanStory(ctx, db)
	if err != nil {
		return nil, err
	}
	for _, s := range stories {
		mod := s.UpdatedAt
		loc := base + "/blog/story/" + url.PathEscape(s.Slug)
		urls = append(urls, seo.URL{Loc: loc, LastMod: &mod, ChangeFreq: "weekly", Priority: "0.6"})
		for n := 2; n <= jumlah[s.ID]; n++ {
			urls = append(urls, seo.URL{Loc: loc + "?halaman=" + strconv.Itoa(n), LastMod: &mod, ChangeFreq: "monthly", Priority: "0.4"})
		}
	}
	return urls, nil
}

// HalamanSitemapURLs mengembalikan halaman statis konten: FAQ, kontak dan
// kebijakan.
func HalamanSitemapURLs(baseURL string) []seo.URL {
	base := strings.TrimRight(baseURL, "/")
	var out []seo.URL
	for _, p := range []string{"/faq", "/contact", "/privacy-policy", "/refund-policy", "/term-condition"} {
		out = append(out, seo.URL{Loc: base + p, ChangeFreq: "monthly", Priority: "0.3"})
	}
	return out
}

// jumlahHalamanStory menghitung halaman (yang tidak terhapus) setiap story.
func jumlahHalamanStory(ctx context.Context, db *database.DB) (map[int64]int, error) {
	out := map[int64]int{}
	err := database.For[models.BlogStoryPage](db).Select("id", "story_id").Chunk(ctx, 1000, func(rows []models.BlogStoryPage) error {
		for _, p := range rows {
			out[p.StoryID]++
		}
		return nil
	})
	return out, err
}

// ---- JSON-LD (data terstruktur schema.org) ----

// JSONLD mengubah data menjadi isi <script type="application/ld+json">.
// json.Marshal meng-escape <, > dan &, jadi aman di dalam tag script.
func JSONLD(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// Remah adalah satu langkah breadcrumb.
type Remah struct {
	Nama string
	URL  string
}

// Breadcrumb membuat BreadcrumbList schema.org.
func Breadcrumb(items ...Remah) map[string]any {
	list := make([]map[string]any, 0, len(items))
	for i, it := range items {
		e := map[string]any{"@type": "ListItem", "position": i + 1, "name": it.Nama}
		if it.URL != "" {
			e["item"] = it.URL
		}
		list = append(list, e)
	}
	return map[string]any{"@context": "https://schema.org", "@type": "BreadcrumbList", "itemListElement": list}
}

// InfoArtikel adalah data untuk JSON-LD Article/BlogPosting.
type InfoArtikel struct {
	Tipe         string // BlogPosting atau Article
	Judul        string
	Deskripsi    string
	URL          string
	Gambar       string
	Penulis      string
	Terbit       *time.Time
	Diubah       time.Time
	Penerbit     string
	LogoPenerbit string
	Kategori     string
	Bagian       int // nomor halaman story (0 = bukan story)
}

// Artikel membuat JSON-LD artikel.
func Artikel(a InfoArtikel) map[string]any {
	tipe := a.Tipe
	if tipe == "" {
		tipe = "BlogPosting"
	}
	m := map[string]any{
		"@context":         "https://schema.org",
		"@type":            tipe,
		"headline":         potong(a.Judul, 110),
		"mainEntityOfPage": map[string]any{"@type": "WebPage", "@id": a.URL},
		"url":              a.URL,
		"inLanguage":       "id-ID",
		"author":           map[string]any{"@type": "Person", "name": a.Penulis},
	}
	if a.Deskripsi != "" {
		m["description"] = a.Deskripsi
	}
	if a.Gambar != "" {
		m["image"] = []string{a.Gambar}
	}
	if a.Terbit != nil {
		m["datePublished"] = a.Terbit.UTC().Format(time.RFC3339)
	}
	if !a.Diubah.IsZero() {
		m["dateModified"] = a.Diubah.UTC().Format(time.RFC3339)
	}
	if a.Kategori != "" {
		m["articleSection"] = a.Kategori
	}
	if a.Bagian > 0 {
		m["pagination"] = strconv.Itoa(a.Bagian)
	}
	pub := map[string]any{"@type": "Organization", "name": a.Penerbit}
	if a.LogoPenerbit != "" {
		pub["logo"] = map[string]any{"@type": "ImageObject", "url": a.LogoPenerbit}
	}
	m["publisher"] = pub
	return m
}

// FAQPage membuat JSON-LD FAQPage dari daftar FAQ (jawaban sebagai teks).
func FAQPage(faqs []models.Faq) map[string]any {
	items := make([]map[string]any, 0, len(faqs))
	for _, f := range faqs {
		items = append(items, map[string]any{
			"@type": "Question",
			"name":  TeksPolos(f.Question, 0),
			"acceptedAnswer": map[string]any{
				"@type": "Answer",
				"text":  TeksPolos(f.Answer, 0),
			},
		})
	}
	return map[string]any{"@context": "https://schema.org", "@type": "FAQPage", "mainEntity": items}
}

// URLPenuh menjadikan alamat gambar absolut (og:image wajib URL penuh).
func URLPenuh(base, s string) string {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return ""
	case strings.HasPrefix(s, "https://"), strings.HasPrefix(s, "http://"):
		return s
	case strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//"):
		return strings.TrimRight(base, "/") + s
	}
	return "" // data:, path relatif aneh: tidak dipakai sebagai og:image
}

// ---- Tanggal Indonesia ----

var bulanPanjang = []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli",
	"Agustus", "September", "Oktober", "November", "Desember"}

// WIB adalah zona waktu tampilan.
var WIB = func() *time.Location {
	if l, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return l
	}
	return time.FixedZone("WIB", 7*3600)
}()

// Tanggal menulis tanggal seperti toLocaleDateString("id-ID"):
// panjang "20 Desember 2026", pendek "20 Des 2026".
func Tanggal(t time.Time, panjang bool) string {
	if t.IsZero() {
		return ""
	}
	t = t.In(WIB)
	b := bulanPanjang[t.Month()-1]
	if !panjang {
		b = b[:3]
		if t.Month() == time.August {
			b = "Agu"
		}
	}
	return strconv.Itoa(t.Day()) + " " + b + " " + strconv.Itoa(t.Year())
}

// TanggalPendekTanpaTahun menulis "20 Des" (dipakai di komentar, seperti Next).
func TanggalPendekTanpaTahun(t time.Time) string {
	s := Tanggal(t, false)
	if i := strings.LastIndex(s, " "); i > 0 {
		return s[:i]
	}
	return s
}
