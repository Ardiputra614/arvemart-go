package main

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/Ardiputra614/arves-go/arvestest"
)

type seoPage struct {
	title, desc, canonical, robots string
	og                             map[string]string
	h1                             int
	headings                       []int
	imgNoAlt                       []string
	jsonld                         []string
}

func parseSEO(t *testing.T, body string) seoPage {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	p := seoPage{og: map[string]string{}}
	attr := func(n *html.Node, k string) (string, bool) {
		for _, a := range n.Attr {
			if a.Key == k {
				return a.Val, true
			}
		}
		return "", false
	}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "title":
				if n.FirstChild != nil && p.title == "" {
					p.title = n.FirstChild.Data
				}
			case "meta":
				name, _ := attr(n, "name")
				prop, _ := attr(n, "property")
				content, _ := attr(n, "content")
				switch {
				case name == "description":
					p.desc = content
				case name == "robots":
					p.robots = content
				case strings.HasPrefix(prop, "og:"):
					p.og[prop] = content
				}
			case "link":
				if rel, _ := attr(n, "rel"); rel == "canonical" {
					p.canonical, _ = attr(n, "href")
				}
			case "h1", "h2", "h3", "h4", "h5", "h6":
				lvl := int(n.Data[1] - '0')
				if lvl == 1 {
					p.h1++
				}
				p.headings = append(p.headings, lvl)
			case "img":
				if _, ok := attr(n, "alt"); !ok {
					src, _ := attr(n, "src")
					p.imgNoAlt = append(p.imgNoAlt, src)
				}
			case "script":
				if typ, _ := attr(n, "type"); typ == "application/ld+json" && n.FirstChild != nil {
					p.jsonld = append(p.jsonld, n.FirstChild.Data)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return p
}

var locRe = regexp.MustCompile(`<loc>([^<]+)</loc>`)

// Setiap halaman publik (semua URL di sitemap ditambah halaman utama):
// title unik, description, canonical sama dengan URL-nya, og lengkap,
// JSON-LD valid, tepat satu h1, heading tidak melompat, semua gambar ber-alt,
// tidak noindex. Halaman akun dan 404 noindex.
func TestSEOAllPublicPages(t *testing.T) {
	e := setupToko(t, "APP_URL", "https://arvemart.test")
	e.seed(t)
	isiBlog(t, e.app)
	c := arvestest.New(t, routesHandler(e.app))
	sm := c.Get("/sitemap.xml").AssertOK()
	if !strings.Contains(sm.Header.Get("Content-Type"), "xml") {
		t.Fatalf("sitemap content-type %q", sm.Header.Get("Content-Type"))
	}
	urls := map[string]bool{}
	for _, m := range locRe.FindAllStringSubmatch(sm.Body, -1) {
		if !strings.HasPrefix(m[1], "https://arvemart.test/") {
			t.Errorf("URL sitemap bukan domain situs: %s", m[1])
		}
		if urls[m[1]] {
			t.Errorf("URL ganda di sitemap: %s", m[1])
		}
		urls[m[1]] = true
	}
	for _, p := range []string{"/", "/faq", "/contact", "/privacy-policy", "/refund-policy", "/term-condition", "/blog", "/blog/story", "/cek-transaksi"} {
		if !urls["https://arvemart.test"+p] {
			t.Errorf("sitemap tidak memuat %s", p)
		}
		urls["https://arvemart.test"+p] = true
	}
	for _, bad := range []string{"/layanan-mati", "/artikel-rahasia", "/login", "/history"} {
		if urls["https://arvemart.test"+bad] || urls["https://arvemart.test/blog"+bad] {
			t.Errorf("sitemap memuat halaman yang tidak boleh: %s", bad)
		}
	}
	titles := map[string]string{}
	for u := range urls {
		path := strings.TrimPrefix(u, "https://arvemart.test")
		r := c.Get(path)
		if r.Code != 200 {
			t.Errorf("%s = %d", path, r.Code)
			continue
		}
		p := parseSEO(t, r.Body)
		if p.title == "" || len(p.title) > 70 && !strings.HasPrefix(path, "/blog/") {
			t.Errorf("%s: title %q", path, p.title)
		}
		if prev, ok := titles[p.title]; ok {
			t.Errorf("title sama di %s dan %s: %q", prev, path, p.title)
		}
		titles[p.title] = path
		if strings.TrimSpace(p.desc) == "" || len(p.desc) > 320 {
			t.Errorf("%s: description %d karakter: %q", path, len(p.desc), p.desc)
		}
		if strings.Contains(p.robots, "noindex") {
			t.Errorf("%s: halaman publik noindex", path)
		}
		if canon := strings.Split(p.canonical, "?")[0]; canon != strings.Split(u, "?")[0] && !(path == "/" && canon == "https://arvemart.test/") {
			t.Errorf("%s: canonical %q", path, p.canonical)
		}
		for _, k := range []string{"og:title", "og:description", "og:url", "og:type"} {
			if p.og[k] == "" {
				t.Errorf("%s: %s kosong", path, k)
			}
		}
		if p.h1 != 1 {
			t.Errorf("%s: %d h1", path, p.h1)
		}
		for i := 1; i < len(p.headings); i++ {
			if p.headings[i] > p.headings[i-1]+1 {
				t.Errorf("%s: heading melompat dari h%d ke h%d (%v)", path, p.headings[i-1], p.headings[i], p.headings)
				break
			}
		}
		if len(p.imgNoAlt) > 0 {
			t.Errorf("%s: gambar tanpa alt: %v", path, p.imgNoAlt)
		}
		for _, ld := range p.jsonld {
			var v any
			if err := json.Unmarshal([]byte(ld), &v); err != nil {
				t.Errorf("%s: JSON-LD rusak: %v", path, err)
				continue
			}
			if !strings.Contains(ld, `"@context":"https://schema.org"`) && !strings.Contains(ld, `"@context": "https://schema.org"`) {
				t.Errorf("%s: JSON-LD tanpa @context schema.org: %s", path, ld)
			}
		}
	}
	// Halaman akun, transaksi dan 404: noindex dengan status yang benar.
	for path, code := range map[string]int{"/login": 200, "/register": 200, "/forgot-password": 200, "/tidak-ada": 404, "/blog/tidak-ada": 404, "/history/ORD-X": 404} {
		r := c.Get(path)
		if r.Code != code || !strings.Contains(parseSEO(t, r.Body).robots, "noindex") {
			t.Errorf("%s: status %d (ingin %d), robots %q", path, r.Code, code, parseSEO(t, r.Body).robots)
		}
	}
	// Di luar production robots.txt menutup semua (situs uji tidak diindeks).
	c.Get("/robots.txt").AssertOK().AssertSee("Disallow: /")
	c.Get("/ads.txt").AssertOK().AssertSee("pub-5668302686474887")
	c.Get("/favicon.ico").AssertOK()
}

func TestRobotsProduction(t *testing.T) {
	_, c := setup(t, "APP_ENV", "production", "APP_URL", "https://arvemart.test")
	rb := c.Get("/robots.txt").AssertOK()
	for _, want := range []string{"User-agent: *", "Sitemap: https://arvemart.test/sitemap.xml", "Disallow: /admin", "Disallow: /history"} {
		if !strings.Contains(rb.Body, want) {
			t.Errorf("robots.txt tidak memuat %q:\n%s", want, rb.Body)
		}
	}
	if strings.Contains(rb.Body, "Disallow: /\n") {
		t.Errorf("robots.txt production menutup seluruh situs:\n%s", rb.Body)
	}
}

// /path/ dialihkan permanen ke /path seperti Next; pengalihan tidak keluar
// domain.
func TestTrailingSlashRedirect(t *testing.T) {
	_, c := setup(t)
	c.Get("/faq/").AssertStatus(308)
	for path, want := range map[string]string{"/faq/": "/faq", "/blog/?page=2": "/blog?page=2", "/cek-transaksi///": "/cek-transaksi"} {
		if loc := c.Get(path).Header.Get("Location"); loc != want {
			t.Errorf("%s -> %q, ingin %q", path, loc, want)
		}
	}
	if r := c.Get("//evil.test/"); strings.Contains(r.Header.Get("Location"), "evil") {
		t.Fatalf("pengalihan ke domain lain: %q", r.Header.Get("Location"))
	}
}
