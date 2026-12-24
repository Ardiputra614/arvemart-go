// Package sanitasi menampilkan HTML dari admin (isi artikel, halaman story,
// kebijakan, jawaban FAQ) dengan aman, lewat pembersih htmlclean milik ARVES
// GO. Isi tetap disimpan apa adanya seperti di arvemart-nextjs; yang
// dibersihkan hanya tampilannya.
//
// Yang khusus ARVEMART hanya kelas CSS: style TipTap yang dikenal (perataan,
// lebar gambar) diubah menjadi kelas tetap, karena CSP situs menolak style
// inline.
package sanitasi

import (
	"html/template"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/Ardiputra614/arves-go/htmlclean"
)

// Aman adalah HTML siap tampil untuk view.
func Aman(s string) template.HTML {
	return htmlclean.Policy{Site: strings.TrimSpace(os.Getenv("APP_URL")), Class: kelasBoleh, StyleClass: kelasDariStyle}.HTML(s)
}

// HTML mengembalikan HTML aman untuk ditampilkan apa adanya.
func HTML(s string) string { return string(Aman(s)) }

// Teks membuang semua tag dan merapikan spasi, untuk cuplikan dan meta
// description. maks > 0 memotong teks di batas kata dengan elipsis.
func Teks(s string, maks int) string { return htmlclean.Text(s, maks) }

var reKelas = regexp.MustCompile(`^(ta-(left|center|right|justify)|img-w-(25|33|50|66|75|100)|img-kiri|img-kanan)$`)

// kelasBoleh: kelas yang dibuat kelasDariStyle (lihat resources/css).
func kelasBoleh(k string) bool { return reKelas.MatchString(k) }

var (
	reTextAlign = regexp.MustCompile(`(?i)text-align\s*:\s*(left|center|right|justify)`)
	reWidth     = regexp.MustCompile(`(?i)(?:^|;)\s*width\s*:\s*([\d.]+)\s*(%|px)`)
	reMarginL   = regexp.MustCompile(`(?i)margin-left\s*:\s*0(?:px)?\s*(?:;|$)`)
	reMarginR   = regexp.MustCompile(`(?i)margin-right\s*:\s*0(?:px)?\s*(?:;|$)`)
)

// kelasDariStyle mengubah style TipTap yang dikenal menjadi kelas CSS tetap.
func kelasDariStyle(tag, style string) []string {
	var out []string
	if m := reTextAlign.FindStringSubmatch(style); m != nil {
		out = append(out, "ta-"+strings.ToLower(m[1]))
	}
	if tag != "img" {
		return out
	}
	if m := reWidth.FindStringSubmatch(style); m != nil && m[2] == "%" {
		if p, err := strconv.ParseFloat(m[1], 64); err == nil {
			out = append(out, "img-w-"+strconv.Itoa(lebarTerdekat(p)))
		}
	}
	switch {
	case reMarginL.MatchString(style) && !reMarginR.MatchString(style):
		out = append(out, "img-kiri")
	case reMarginR.MatchString(style) && !reMarginL.MatchString(style):
		out = append(out, "img-kanan")
	}
	return out
}

// lebarTerdekat membulatkan lebar persen ke kelas yang tersedia.
func lebarTerdekat(p float64) int {
	pilihan := []int{25, 33, 50, 66, 75, 100}
	best := 100
	for _, v := range pilihan {
		if math.Abs(float64(v)-p) < math.Abs(float64(best)-p) {
			best = v
		}
	}
	return best
}
