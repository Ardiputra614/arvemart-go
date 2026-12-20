package konten

import (
	"strings"
	"testing"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func TestBersihkanHTMLMembuangSerangan(t *testing.T) {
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
	}
	for _, in := range cases {
		out := strings.ToLower(BersihkanHTML(in))
		for _, bad := range []string{"<script", "srcset", "autofocus", "onfocus", "onmouseover", "onload", "<base", "<meta", "expression(", "onerror", "onclick", "javascript:", "vbscript:", "<iframe", "<svg", "<style", "style=", "<object", "<embed", "<form", "<input", "data:text", "data:image/svg"} {
			if strings.Contains(out, bad) {
				t.Errorf("BersihkanHTML(%q) = %q masih berisi %q", in, out, bad)
			}
		}
	}
}

func TestBersihkanHTMLMempertahankanIsiTipTap(t *testing.T) {
	in := `<h1>Besar</h1><h2>Judul</h2><p style="text-align: center">Halo <strong>dunia</strong> <a href="https://contoh.com" target="_blank">link</a></p>` +
		`<img src="https://res.cloudinary.com/x/a.jpg" alt="Gambar" style="display: block; width: 50%; height: auto; border-radius: 12px; margin-left: 0; margin-right: auto;">` +
		`<ul><li>satu</li></ul><blockquote>kutip</blockquote><pre><code>kode &lt;b&gt;</code></pre>` +
		`<img src="data:image/png;base64,iVBORw0KGgo=">`
	out := BersihkanHTML(in)
	for _, want := range []string{
		"<h2>Besar</h2><h2>Judul</h2>",
		`<p class="ta-center">`,
		"<strong>dunia</strong>",
		`href="https://contoh.com" target="_blank" rel="noopener noreferrer"`,
		`src="https://res.cloudinary.com/x/a.jpg" alt="Gambar" loading="lazy" class="img-w-50 img-kiri"`,
		"<ul><li>satu</li></ul>",
		"<blockquote>kutip</blockquote>",
		"<pre><code>kode &lt;b&gt;</code></pre>",
		`src="data:image/png;base64,iVBORw0KGgo="`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("hasil tidak berisi %q\n%s", want, out)
		}
	}
}

func TestTeksKebijakan(t *testing.T) {
	isi, polos := TeksKebijakan("Baris 1\n<b>tebal</b> ARVESHOP & <script>alert(1)</script>")
	if polos {
		t.Fatalf("teks dengan <b> harus dianggap HTML: %q", isi)
	}
	if strings.Contains(isi, "<script") || !strings.Contains(isi, "<b>tebal</b>") {
		t.Fatalf("HTML kebijakan salah: %q", isi)
	}
	isi, polos = TeksKebijakan("Kebijakan ARVESHOP\n1 < 2 & \"x\"")
	if !polos {
		t.Fatal("teks biasa harus polos")
	}
	if !strings.Contains(isi, `<span class="sorot-merek">ARVESHOP</span>`) || !strings.Contains(isi, "1 &lt; 2 &amp;") {
		t.Fatalf("teks polos salah: %q", isi)
	}
}

func TestTeksPolos(t *testing.T) {
	got := TeksPolos(`<p>Halo   <b>dunia</b></p><script>jahat()</script><p>kedua</p>`, 0)
	if got != "Halo dunia kedua" {
		t.Fatalf("TeksPolos = %q", got)
	}
	if got := TeksPolos("satu dua tiga empat lima enam", 14); got != "satu dua tiga…" {
		t.Fatalf("potong = %q", got)
	}
}

// FuzzBersihkanHTML: apa pun masukannya, hasil sanitasi hanya berisi tag
// yang diizinkan, tanpa atribut on*/style, dan tanpa URL berbahaya.
func FuzzBersihkanHTML(f *testing.F) {
	for _, s := range []string{`<p>a</p>`, `<img src=x onerror=alert(1)>`, `<a href="javascript:x">y</a>`,
		`<svg><script>x</script></svg>`, `<table><tr><td colspan=2>x</td></tr></table>`, `<<p>>`, `<a href=" &#14;javascript:x">`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		out := BersihkanHTML(in)
		nodes, err := xhtml.ParseFragment(strings.NewReader(out), &xhtml.Node{Type: xhtml.ElementNode, Data: "div", DataAtom: atom.Div})
		if err != nil {
			return
		}
		var cek func(n *xhtml.Node)
		cek = func(n *xhtml.Node) {
			if n.Type == xhtml.ElementNode {
				if _, ok := tagBoleh[n.DataAtom]; !ok {
					t.Fatalf("tag %q lolos dari %q -> %q", n.Data, in, out)
				}
				for _, a := range n.Attr {
					k := strings.ToLower(a.Key)
					if strings.HasPrefix(k, "on") || k == "style" || k == "srcset" {
						t.Fatalf("atribut %q lolos dari %q", k, in)
					}
					if (k == "href" || k == "src") && !urlAman(a.Val, k == "src") {
						t.Fatalf("URL %q lolos dari %q", a.Val, in)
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
