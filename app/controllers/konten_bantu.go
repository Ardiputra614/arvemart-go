package controllers

import (
	"html/template"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/config"
	"github.com/Ardiputra614/arves-go/middleware"
	"github.com/Ardiputra614/arves-go/seo"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/konten"
)

// IklanBlog adalah slot iklan Adsterra seperti komponen AdsterraBanner di Next.
// Kosong (nil) bila BLOG_ADS_SCRIPT tidak diisi.
type IklanBlog struct {
	Script    string
	Container string
}

// reAdsterra: https://<host>/<kode hex>/invoke.js
var reAdsterra = regexp.MustCompile(`^https://[a-z0-9.-]+/([a-f0-9]{16,64})/invoke\.js$`)

// IklanDariEnv membaca BLOG_ADS_SCRIPT. Alamat yang bentuknya tidak dikenal
// diabaikan supaya tidak ada skrip sembarang di halaman.
func IklanDariEnv() *IklanBlog {
	s := strings.TrimSpace(config.Env("BLOG_ADS_SCRIPT", ""))
	m := reAdsterra.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	return &IklanBlog{Script: s, Container: "container-" + m[1]}
}

// reAdsense: ca-pub-<angka>
var reAdsense = regexp.MustCompile(`^ca-pub-[0-9]{10,20}$`)

// AdsenseDariEnv adalah ID penerbit AdSense untuk halaman blog, sama dengan
// public/ads.txt. ADSENSE_CLIENT menggantinya; nilai lain (misalnya "off")
// mematikan iklan.
func AdsenseDariEnv() string {
	s := strings.TrimSpace(config.Env("ADSENSE_CLIENT", "ca-pub-5668302686474887"))
	if !reAdsense.MatchString(s) {
		return ""
	}
	return s
}

// knIP adalah IP pengunjung (setelah TRUSTED_PROXIES diterapkan).
func knIP(c *web.Context) string { return middleware.ClientIP(c.Request) }

// knHTML menandai HTML yang SUDAH lewat konten.BersihkanHTML atau
// konten.TeksKebijakan.
func knHTML(s string) template.HTML {
	return template.HTML(s) // arves:ignore sudah disanitasi oleh paket konten
}

// knJSONLD membuat tag data terstruktur untuk mesin pencari.
func knJSONLD(v any) template.HTML {
	h, _ := seo.JSONLD(v) // galat hanya untuk nilai yang bukan JSON: tag dilewati
	return h
}

func knStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func knInisial(s, def string) string {
	for _, r := range strings.TrimSpace(s) {
		return strings.ToUpper(string(r))
	}
	return def
}

// knAngka membaca bilangan bulat positif dari teks; selain itu 0.
func knAngka(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// knTautan adalah satu tombol paginasi.
type knTautan struct {
	Nomor int
	URL   string
	Aktif bool
}

// knPaginasi membuat tombol halaman 1..total dengan filter yang sama.
func knPaginasi(path string, q url.Values, sekarang, total int) []knTautan {
	if total <= 1 {
		return nil
	}
	var out []knTautan
	for i := 1; i <= total; i++ {
		v := url.Values{}
		for k, val := range q {
			v[k] = val
		}
		if i == 1 {
			v.Del("page")
		} else {
			v.Set("page", strconv.Itoa(i))
		}
		u := path
		if enc := v.Encode(); enc != "" {
			u += "?" + enc
		}
		out = append(out, knTautan{Nomor: i, URL: u, Aktif: i == sekarang})
	}
	return out
}

// knTanggalTerbit menulis tanggal terbit (atau tanggal dibuat) dalam WIB.
func knTanggalTerbit(terbit *time.Time, dibuat time.Time, panjang bool) string {
	if terbit != nil {
		return konten.Tanggal(*terbit, panjang)
	}
	return konten.Tanggal(dibuat, panjang)
}

// knISOTerbit untuk atribut datetime pada <time>.
func knISOTerbit(terbit *time.Time, dibuat time.Time) string {
	if terbit != nil {
		return terbit.UTC().Format(time.RFC3339)
	}
	return dibuat.UTC().Format(time.RFC3339)
}
