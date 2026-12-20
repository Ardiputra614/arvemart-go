// Package htmlaman membersihkan HTML dari admin (isi blog, kebijakan,
// jawaban FAQ) sebelum ditampilkan. Isi tetap disimpan apa adanya seperti
// di arvemart-nextjs; yang dibersihkan hanya tampilannya.
//
// Hanya tag dan atribut di daftar izin yang dipertahankan. script, style,
// iframe dan sejenisnya dibuang bersama isinya; atribut on* dan style
// dibuang; href/src hanya boleh http, https, mailto, tel atau path lokal.
package htmlaman

import (
	"html/template"
	"io"
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// tags yang boleh tampil, dengan atribut yang boleh ikut.
var tags = map[atom.Atom][]string{
	atom.P: {"align"}, atom.Br: nil, atom.Hr: nil, atom.Div: {"align"}, atom.Span: nil,
	atom.B: nil, atom.Strong: nil, atom.I: nil, atom.Em: nil, atom.U: nil, atom.S: nil,
	atom.Strike: nil, atom.Del: nil, atom.Ins: nil, atom.Mark: nil, atom.Small: nil, atom.Sub: nil, atom.Sup: nil,
	atom.H1: nil, atom.H2: nil, atom.H3: nil, atom.H4: nil, atom.H5: nil, atom.H6: nil,
	atom.Ul: nil, atom.Ol: {"start"}, atom.Li: nil, atom.Blockquote: nil, atom.Pre: nil, atom.Code: nil,
	atom.A: {"href", "title"}, atom.Img: {"src", "alt", "title", "width", "height"},
	atom.Figure: nil, atom.Figcaption: nil,
	atom.Table: nil, atom.Thead: nil, atom.Tbody: nil, atom.Tfoot: nil, atom.Tr: nil,
	atom.Th: {"colspan", "rowspan"}, atom.Td: {"colspan", "rowspan"}, atom.Caption: nil,
}

// dropped adalah tag yang dibuang bersama seluruh isinya.
var dropped = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Iframe: true, atom.Object: true, atom.Embed: true,
	atom.Noscript: true, atom.Template: true, atom.Textarea: true, atom.Select: true,
	atom.Svg: true, atom.Math: true, atom.Title: true, atom.Head: true, atom.Frameset: true, atom.Frame: true,
}

// Clean mengembalikan HTML yang aman dari s.
func Clean(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	var b strings.Builder
	z := html.NewTokenizer(strings.NewReader(s))
	skip := 0                   // kedalaman tag yang sedang dibuang
	var skipTag atom.Atom       // tag pembuka yang sedang dibuang
	open := map[atom.Atom]int{} // tag yang dibuka, supaya penutup tanpa pembuka dibuang
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			if z.Err() == io.EOF {
				// tutup tag yang masih terbuka supaya tampilan sekitar tidak rusak
				for a, n := range open {
					for range n {
						b.WriteString("</" + a.String() + ">")
					}
				}
			}
			return b.String()
		case html.TextToken:
			if skip == 0 {
				b.WriteString(html.EscapeString(string(z.Text())))
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			if skip > 0 {
				if t.DataAtom == skipTag && tt == html.StartTagToken {
					skip++
				}
				continue
			}
			if dropped[t.DataAtom] || t.DataAtom == 0 && strings.Contains(t.Data, ":") {
				if tt == html.StartTagToken && !void(t.DataAtom) {
					skip, skipTag = 1, t.DataAtom
				}
				continue
			}
			allowed, ok := tags[t.DataAtom]
			if !ok {
				continue // tag tidak dikenal dibuang, teksnya tetap
			}
			b.WriteString("<" + t.DataAtom.String())
			writeAttrs(&b, t, allowed)
			b.WriteString(">")
			if tt == html.StartTagToken && !void(t.DataAtom) {
				open[t.DataAtom]++
			}
		case html.EndTagToken:
			t := z.Token()
			if skip > 0 {
				if t.DataAtom == skipTag {
					skip--
				}
				continue
			}
			if open[t.DataAtom] > 0 {
				open[t.DataAtom]--
				b.WriteString("</" + t.DataAtom.String() + ">")
			}
		}
	}
}

// HTML adalah Clean dalam bentuk template.HTML untuk dipakai di view.
func HTML(s string) template.HTML {
	return template.HTML(Clean(s)) // arves:ignore sudah dibersihkan dengan daftar izin
}

// Text membuang semua tag dan mengembalikan teks polos (untuk cuplikan).
func Text(s string) string {
	var b strings.Builder
	z := html.NewTokenizer(strings.NewReader(s))
	skip := 0
	for {
		switch z.Next() {
		case html.ErrorToken:
			return strings.Join(strings.Fields(b.String()), " ")
		case html.TextToken:
			if skip == 0 {
				b.Write(z.Text())
			}
		case html.StartTagToken:
			name, _ := z.TagName()
			if dropped[atom.Lookup(name)] {
				skip++
			}
			b.WriteByte(' ')
		case html.EndTagToken:
			name, _ := z.TagName()
			if dropped[atom.Lookup(name)] && skip > 0 {
				skip--
			}
			b.WriteByte(' ')
		}
	}
}

func void(a atom.Atom) bool {
	switch a {
	case atom.Br, atom.Hr, atom.Img, atom.Input, atom.Meta, atom.Link, atom.Col, atom.Area, atom.Base, atom.Wbr, atom.Source, atom.Track, atom.Param, atom.Embed:
		return true
	}
	return false
}

func writeAttrs(b *strings.Builder, t html.Token, allowed []string) {
	for _, a := range t.Attr {
		if a.Namespace != "" || !contains(allowed, a.Key) {
			continue
		}
		v := a.Val
		if a.Key == "href" || a.Key == "src" {
			if !safeURL(v, a.Key == "src") {
				continue
			}
		}
		b.WriteString(" " + a.Key + `="` + html.EscapeString(v) + `"`)
	}
	if t.DataAtom == atom.A {
		b.WriteString(` rel="nofollow noopener noreferrer"`)
	}
	if t.DataAtom == atom.Img {
		b.WriteString(` loading="lazy"`)
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// safeURL hanya menerima http, https, mailto, tel (bukan untuk gambar) dan
// path lokal. javascript:, data: dan vbscript: ditolak.
func safeURL(raw string, image bool) bool {
	v := strings.TrimSpace(raw)
	if v == "" {
		return false
	}
	// karakter kontrol dan spasi di dalam skema dipakai untuk mengelabui
	for _, r := range v {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	u, err := url.Parse(v)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.Host != ""
	case "mailto", "tel":
		return !image
	case "":
		// path lokal: "/x", "x", "#x", "?x"; "//host" ditolak untuk gambar
		return !strings.HasPrefix(v, "//") && !strings.Contains(strings.SplitN(v, "/", 2)[0], ":")
	}
	return false
}
