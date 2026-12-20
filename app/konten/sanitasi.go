// Package konten berisi logika blog (artikel, story, komentar, rating,
// view), FAQ, banner dan halaman kebijakan. Controller memanggil fungsi di
// sini supaya halaman HTML dan API JSON memakai aturan yang sama.
package konten

import (
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Sanitasi HTML dari editor TipTap admin (artikel, halaman story, kebijakan).
// Hanya tag dan atribut di daftar izin yang dipertahankan; script, style,
// iframe, event handler (onerror, onclick, ...) dan URL javascript: dibuang.
// Atribut style tidak pernah lolos karena CSP situs menolak style inline;
// perataan teks dan ukuran gambar dari TipTap diubah menjadi kelas CSS
// (lihat resources/css/konten.css).

// tagBuang dibuang beserta seluruh isinya.
var tagBuang = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Iframe: true, atom.Object: true,
	atom.Embed: true, atom.Noscript: true, atom.Template: true, atom.Svg: true,
	atom.Math: true, atom.Form: true, atom.Input: true, atom.Button: true,
	atom.Textarea: true, atom.Select: true, atom.Option: true, atom.Link: true,
	atom.Meta: true, atom.Base: true, atom.Title: true, atom.Head: true,
	atom.Frame: true, atom.Frameset: true, atom.Applet: true, atom.Audio: true,
	atom.Video: true, atom.Source: true, atom.Canvas: true, atom.Dialog: true,
}

// tagBoleh adalah tag yang dipertahankan beserta atribut yang diizinkan.
// Tag lain dibuka (isinya tetap tampil sebagai teks/elemen yang diizinkan).
var tagBoleh = map[atom.Atom][]string{
	atom.P: nil, atom.Br: nil, atom.Hr: nil, atom.Div: nil, atom.Span: nil,
	atom.H1: nil, atom.H2: nil, atom.H3: nil, atom.H4: nil, atom.H5: nil, atom.H6: nil,
	atom.Strong: nil, atom.B: nil, atom.Em: nil, atom.I: nil, atom.U: nil,
	atom.S: nil, atom.Strike: nil, atom.Del: nil, atom.Ins: nil, atom.Mark: nil,
	atom.Sub: nil, atom.Sup: nil, atom.Small: nil,
	atom.Blockquote: nil, atom.Pre: nil, atom.Code: nil,
	atom.Ul: nil, atom.Ol: {"start"}, atom.Li: nil,
	atom.A:      {"href", "title", "target"},
	atom.Img:    {"src", "alt", "title", "width", "height"},
	atom.Figure: nil, atom.Figcaption: nil,
	atom.Table: nil, atom.Thead: nil, atom.Tbody: nil, atom.Tfoot: nil,
	atom.Tr: nil, atom.Th: {"colspan", "rowspan"}, atom.Td: {"colspan", "rowspan"},
	atom.Caption: nil,
}

// BersihkanHTML mengembalikan HTML aman untuk ditampilkan apa adanya.
func BersihkanHTML(src string) string {
	if strings.TrimSpace(src) == "" {
		return ""
	}
	wadah := &xhtml.Node{Type: xhtml.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := xhtml.ParseFragment(strings.NewReader(src), wadah)
	if err != nil {
		return html.EscapeString(src)
	}
	var b strings.Builder
	for _, n := range nodes {
		for _, bersih := range bersihkanNode(n) {
			_ = xhtml.Render(&b, bersih)
		}
	}
	return b.String()
}

// bersihkanNode mengembalikan salinan aman dari n (bisa kosong, satu, atau
// beberapa node bila tag n dibuka).
func bersihkanNode(n *xhtml.Node) []*xhtml.Node {
	switch n.Type {
	case xhtml.TextNode:
		return []*xhtml.Node{{Type: xhtml.TextNode, Data: n.Data}}
	case xhtml.ElementNode:
	default:
		return nil // komentar, doctype
	}
	if tagBuang[n.DataAtom] || n.DataAtom == 0 && strings.Contains(n.Data, ":") {
		return nil
	}
	var anak []*xhtml.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		anak = append(anak, bersihkanNode(c)...)
	}
	izin, ok := tagBoleh[n.DataAtom]
	if !ok {
		return anak // tag tak dikenal: buka, isinya tetap
	}
	tag := n.DataAtom
	if tag == atom.H1 {
		tag = atom.H2 // halaman sudah punya satu <h1> (judul); isi mulai dari h2
	}
	el := &xhtml.Node{Type: xhtml.ElementNode, Data: tag.String(), DataAtom: tag}
	el.Attr = atributAman(n, izin)
	if n.DataAtom == atom.Img && attr(el, "src") == "" {
		return nil
	}
	for _, c := range anak {
		el.AppendChild(c)
	}
	return []*xhtml.Node{el}
}

func atributAman(n *xhtml.Node, izin []string) []xhtml.Attribute {
	var out []xhtml.Attribute
	var kelas []string
	for _, a := range n.Attr {
		key := strings.ToLower(a.Key)
		if a.Namespace != "" {
			continue
		}
		if key == "style" {
			kelas = append(kelas, kelasDariStyle(n.DataAtom, a.Val)...)
			continue
		}
		if !contains(izin, key) {
			continue
		}
		val := strings.TrimSpace(a.Val)
		switch key {
		case "href":
			if !urlAman(val, false) {
				continue
			}
		case "src":
			if !urlAman(val, true) {
				continue
			}
		case "target":
			if val != "_blank" {
				continue
			}
		case "width", "height", "start", "colspan", "rowspan":
			if v, err := strconv.Atoi(val); err != nil || v < 0 || v > 5000 {
				continue
			}
		}
		out = append(out, xhtml.Attribute{Key: key, Val: val})
	}
	if n.DataAtom == atom.A {
		// Link keluar dengan tab baru tidak boleh mengakses halaman ini.
		for _, a := range out {
			if a.Key == "target" {
				out = append(out, xhtml.Attribute{Key: "rel", Val: "noopener noreferrer"})
				break
			}
		}
	}
	if n.DataAtom == atom.Img {
		punyaAlt := false
		for _, a := range out {
			punyaAlt = punyaAlt || a.Key == "alt"
		}
		if !punyaAlt {
			out = append(out, xhtml.Attribute{Key: "alt", Val: ""})
		}
		out = append(out, xhtml.Attribute{Key: "loading", Val: "lazy"})
	}
	if len(kelas) > 0 {
		out = append(out, xhtml.Attribute{Key: "class", Val: strings.Join(kelas, " ")})
	}
	return out
}

var (
	reTextAlign = regexp.MustCompile(`(?i)text-align\s*:\s*(left|center|right|justify)`)
	reWidth     = regexp.MustCompile(`(?i)(?:^|;)\s*width\s*:\s*([\d.]+)\s*(%|px)`)
	reMarginL   = regexp.MustCompile(`(?i)margin-left\s*:\s*0(?:px)?\s*(?:;|$)`)
	reMarginR   = regexp.MustCompile(`(?i)margin-right\s*:\s*0(?:px)?\s*(?:;|$)`)
)

// kelasDariStyle mengubah style TipTap yang dikenal menjadi kelas CSS tetap.
func kelasDariStyle(tag atom.Atom, style string) []string {
	var out []string
	if m := reTextAlign.FindStringSubmatch(style); m != nil {
		out = append(out, "ta-"+strings.ToLower(m[1]))
	}
	if tag != atom.Img {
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
		if abs(float64(v)-p) < abs(float64(best)-p) {
			best = v
		}
	}
	return best
}

// urlAman hanya menerima http, https, mailto, tel, path lokal dan #anchor.
// Gambar juga boleh data:image (TipTap mengizinkan base64), selain SVG.
func urlAman(raw string, gambar bool) bool {
	if raw == "" || strings.ContainsAny(raw, "\x00\t\n\r") {
		return false
	}
	lower := strings.ToLower(raw)
	if gambar && strings.HasPrefix(lower, "data:") {
		for _, t := range []string{"data:image/png;", "data:image/jpeg;", "data:image/jpg;", "data:image/gif;", "data:image/webp;"} {
			if strings.HasPrefix(lower, t) {
				return true
			}
		}
		return false
	}
	if strings.HasPrefix(raw, "//") {
		return false // tanpa skema: hindari host yang tidak jelas
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.Host != ""
	case "mailto", "tel":
		return !gambar
	case "":
		return true // /path, path relatif, #anchor, ?q
	}
	return false
}

func attr(n *xhtml.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

// reTagHTML mendeteksi teks yang ditulis sebagai HTML (dari editor).
var reTagHTML = regexp.MustCompile(`(?i)<(p|br|div|h[1-6]|ul|ol|li|strong|b|em|i|u|a|span|table|blockquote)[\s>/]`)

// AdaHTML melaporkan apakah teks berisi tag HTML.
func AdaHTML(s string) bool { return reTagHTML.MatchString(s) }

// TeksKebijakan menyiapkan isi kebijakan/FAQ dari profil_aplikasis dan faqs.
// Teks biasa di-escape dan baris barunya dipertahankan (seperti Next dengan
// whitespace-pre-wrap); kata ARVESHOP disorot seperti di Next. Jika admin
// menulis HTML, HTML itu disanitasi. polos melaporkan teks biasa, supaya view
// memberi kelas whitespace-pre-wrap.
func TeksKebijakan(s string) (isi string, polos bool) {
	if AdaHTML(s) {
		return BersihkanHTML(s), false
	}
	esc := html.EscapeString(s)
	return reArveshop.ReplaceAllStringFunc(esc, func(m string) string {
		return `<span class="sorot-merek">` + m + `</span>`
	}), true
}

var reArveshop = regexp.MustCompile(`(?i)ARVESHOP`)

// TeksPolos membuang semua tag dan merapikan spasi, untuk meta description.
func TeksPolos(s string, maks int) string {
	var b strings.Builder
	z := xhtml.NewTokenizer(strings.NewReader(s))
	for {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			break
		}
		if tt == xhtml.StartTagToken {
			name, _ := z.TagName()
			if a := atom.Lookup(name); tagBuang[a] {
				// lewati isi script/style
				depth := 1
				for depth > 0 {
					t2 := z.Next()
					if t2 == xhtml.ErrorToken {
						break
					}
					if t2 == xhtml.EndTagToken {
						n2, _ := z.TagName()
						if atom.Lookup(n2) == a {
							depth--
						}
					}
				}
			}
			b.WriteByte(' ')
			continue
		}
		if tt == xhtml.TextToken {
			b.Write(z.Text())
		} else {
			b.WriteByte(' ')
		}
	}
	teks := strings.Join(strings.Fields(b.String()), " ")
	if maks > 0 {
		if r := []rune(teks); len(r) > maks {
			cut := string(r[:maks])
			if i := strings.LastIndex(cut, " "); i > maks/2 {
				cut = cut[:i]
			}
			teks = strings.TrimRight(cut, " ,.;:") + "…"
		}
	}
	return teks
}
