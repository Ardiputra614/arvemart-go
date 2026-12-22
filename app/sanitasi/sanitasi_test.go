package sanitasi

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Tes gabungan dari dua pembersih lama (app/konten dan app/htmlaman).
func TestHTMLMembuangSerangan(t *testing.T) {
	cases := []string{
		`<script>alert(1)</script>`,
		`<img src=x onerror="alert(1)">`,
		`<img src="javascript:alert(1)">`,
		`<a href="javascript:alert(1)">x</a>`,
		`<a href=" JaVaScRiPt:alert(1)">x</a>`,
		"<a href=\"java\tscript:alert(1)\">x</a>",
		`<a href="data:text/html;base64,PHNjcmlwdD4=">x</a>`,
		`<iframe src="https://evil.test"></iframe>`,
		`<svg><script>alert(1)</script></svg>`,
		`<svg onload=alert(1)>`,
		`<p onclick="alert(1)" style="background:url(javascript:alert(1))">x</p>`,
		`<style>body{display:none}</style>`,
		`<math><mi xlink:href="javascript:alert(1)">x</mi></math>`,
		`<img src="data:image/svg+xml;base64,PHN2Zz4=">`,
		`<a href="vbscript:msgbox(1)">x</a>`,
		`<object data="x.swf"></object><embed src="x.swf">`,
		`<form action="https://evil.test"><input name=a></form>`,
		`<<script>script>alert(1)<</script>/script>`,
		`<noscript><p title="</noscript><img src=x onerror=alert(1)>"></noscript>`,
		`<a href="&#106;avascript:alert(1)">x</a>`,
		`<a href="jav&#x09;ascript:alert(1)">x</a>`,
		`<a href="javascript&colon;alert(1)">x</a>`,
		`<img src="x" srcset="javascript:alert(1)">`,
		`<div><p><b onmouseover=alert(1)>x</b></p></div>`,
		`<a href="https://ok.test" onfocus="alert(1)" autofocus>x</a>`,
		`<xss style="x:expression(alert(1))" onload=alert(1)>teks</xss>`,
		`<base href="javascript:alert(1)//">`,
		`<meta http-equiv="refresh" content="0;url=javascript:alert(1)">`,
		`<p class="x" class="ta-center onclick">a</p>`,
		`<p class="ta-center&quot; onmouseover=&quot;alert(1)">a</p>`,
		`<textarea><img src=x onerror=alert(1)></textarea>`,
		`<template><img src=x onerror=alert(1)></template>`,
		`<title><img src=x onerror=alert(1)></title>`,
		`<select><option><img src=x onerror=alert(1)></option></select>`,
		`<a href="//evil.test/x">x</a>`,
		`<img src="//evil.test/x.png">`,
		`<a href="%0Ajavascript:alert(1)">x</a>`,
		`<details open ontoggle=alert(1)>x</details>`,
	}
	for _, in := range cases {
		out := strings.ToLower(HTML(in))
		for _, bad := range []string{"<script", "srcset", "autofocus", "onfocus", "onmouseover", "onload", "ontoggle", "<base", "<meta",
			"expression(", "onerror", "onclick", "javascript:", "vbscript:", "<iframe", "<svg", "<style", "style=", "<object", "<embed",
			"<form", "<input", "<textarea", "<select", "<template", "<title", "data:text", "data:image/svg", "evil.test", "class=\"x"} {
			if strings.Contains(out, bad) {
				t.Errorf("HTML(%q) = %q masih berisi %q", in, out, bad)
			}
		}
	}
}

func TestHTMLHasilTepat(t *testing.T) {
	t.Setenv("APP_URL", "https://arvemart.com")
	cases := map[string]string{
		`<p>Halo <b>dunia</b></p>`:                                   `<p>Halo <b>dunia</b></p>`,
		`<script>alert(1)</script><p>x</p>`:                          `<p>x</p>`,
		`<img src=x onerror=alert(1)>`:                               `<img src="x" alt="" loading="lazy" decoding="async"/>`,
		`<a href="javascript:alert(1)">klik</a>`:                     `<a>klik</a>`,
		`<a href="https://contoh.com/a?b=1&c=2">k</a>`:               `<a href="https://contoh.com/a?b=1&amp;c=2" rel="nofollow noopener noreferrer">k</a>`,
		`<a href="https://arvemart.com/mobile-legends">k</a>`:        `<a href="https://arvemart.com/mobile-legends">k</a>`,
		`<a href="/blog/tips">k</a>`:                                 `<a href="/blog/tips">k</a>`,
		`<p style="color:red" onclick="x()">t</p>`:                   `<p>t</p>`,
		`<iframe src="https://evil"></iframe>ok`:                     `ok`,
		`<style>body{}</style><h2>J</h2>`:                            `<h2>J</h2>`,
		`<svg><script>x</script></svg>teks`:                          `teks`,
		`<div><p>tidak ditutup`:                                      `<div><p>tidak ditutup</p></div>`,
		`</p>penutup liar`:                                           `<p></p>penutup liar`,
		`<ul><li>a</li><li>b</li></ul>`:                              `<ul><li>a</li><li>b</li></ul>`,
		`teks &lt;b&gt; tetap`:                                       `teks &lt;b&gt; tetap`,
		`<form action="/x"><input name=a></form>isi`:                 `isi`,
		`<p align="center">x</p>`:                                    `<p class="ta-center">x</p>`,
		`<p class="ta-right jahat">x</p>`:                            `<p class="ta-right">x</p>`,
		`<h1>Judul</h1>`:                                             `<h2>Judul</h2>`,
		`<img src="https://res.cloudinary.com/a.jpg" alt="Diamond">`: `<img src="https://res.cloudinary.com/a.jpg" alt="Diamond" loading="lazy" decoding="async"/>`,
	}
	for in, want := range cases {
		if got := HTML(in); got != want {
			t.Errorf("HTML(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestHTMLMempertahankanIsiTipTap(t *testing.T) {
	in := `<h1>Besar</h1><h2>Judul</h2><p style="text-align: center">Halo <strong>dunia</strong> <a href="https://contoh.com" target="_blank">link</a></p>` +
		`<img src="https://res.cloudinary.com/x/a.jpg" alt="Gambar" style="display: block; width: 50%; height: auto; border-radius: 12px; margin-left: 0; margin-right: auto;">` +
		`<ul><li>satu</li></ul><blockquote>kutip</blockquote><pre><code>kode &lt;b&gt;</code></pre>` +
		`<img src="data:image/png;base64,iVBORw0KGgo=">`
	out := HTML(in)
	for _, want := range []string{
		"<h2>Besar</h2><h2>Judul</h2>",
		`<p class="ta-center">`,
		"<strong>dunia</strong>",
		`href="https://contoh.com" target="_blank" rel="nofollow noopener noreferrer"`,
		`src="https://res.cloudinary.com/x/a.jpg" alt="Gambar" loading="lazy" decoding="async" class="img-w-50 img-kiri"`,
		"<ul><li>satu</li></ul>",
		"<blockquote>kutip</blockquote>",
		"<pre><code>kode &lt;b&gt;</code></pre>",
		`src="data:image/png;base64,iVBORw0KGgo="`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("hasil tidak berisi %q\n%s", want, out)
		}
	}
	// Disimpan ulang dari editor admin (hasil pembersihan): tetap sama.
	if again := HTML(out); again != out {
		t.Errorf("tidak stabil saat disimpan ulang:\n%s\n%s", out, again)
	}
}

func TestTeks(t *testing.T) {
	if got := Teks(`<p>Halo   <b>dunia</b></p><script>jahat()</script><p>kedua</p>`, 0); got != "Halo dunia kedua" {
		t.Fatalf("Teks = %q", got)
	}
	if got := Teks("satu dua tiga empat lima enam", 14); got != "satu dua tiga…" {
		t.Fatalf("potong = %q", got)
	}
	if got := Teks(`<style>p{}</style>a &amp; b`, 0); got != "a & b" {
		t.Fatalf("entitas = %q", got)
	}
}

// FuzzHTML: apa pun masukannya, hasilnya hanya berisi tag yang diizinkan,
// tanpa atribut on*/style, tanpa URL berbahaya, dan stabil bila dibersihkan
// lagi (tidak ada mutasi saat diparse ulang browser).
var reURLBahaya = regexp.MustCompile(`(?i)^\s*(javascript:|vbscript:|data:text|data:image/svg|//)`)

func FuzzHTML(f *testing.F) {
	for _, s := range []string{`<p>a</p>`, `<img src=x onerror=alert(1)>`, `<a href="javascript:x">y</a>`,
		`<svg><script>x</script></svg>`, `<table><tr><td colspan=2>x</td></tr></table>`, `<<p>>`, `<a href=" &#14;javascript:x">`,
		`<noscript><p title="</noscript><img src=x onerror=alert(1)>">`, `<p class="ta-center img-kiri">x</p>`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		out := HTML(in)
		nodes, err := xhtml.ParseFragment(strings.NewReader(out), &xhtml.Node{Type: xhtml.ElementNode, Data: "div", DataAtom: atom.Div})
		if err != nil {
			return
		}
		var cek func(n *xhtml.Node)
		cek = func(n *xhtml.Node) {
			if n.Type == xhtml.ElementNode {
				if slices.Contains([]string{"script", "style", "iframe", "svg", "math", "form", "input", "object", "embed", "base", "meta", "link", "h1"}, n.Data) {
					t.Fatalf("tag %q lolos dari %q -> %q", n.Data, in, out)
				}
				for _, a := range n.Attr {
					k := strings.ToLower(a.Key)
					if strings.HasPrefix(k, "on") || k == "style" || k == "srcset" {
						t.Fatalf("atribut %q lolos dari %q", k, in)
					}
					if (k == "href" || k == "src") && reURLBahaya.MatchString(a.Val) {
						t.Fatalf("URL %q lolos dari %q", a.Val, in)
					}
					if k == "class" {
						for _, c := range strings.Fields(a.Val) {
							if !kelasBoleh(c) {
								t.Fatalf("kelas %q lolos dari %q", c, in)
							}
						}
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				cek(c)
			}
		}
		for _, n := range nodes {
			cek(n)
		}
	})
}
