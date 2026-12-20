package konten

import (
	"strings"
	"testing"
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
	}
	for _, in := range cases {
		out := strings.ToLower(BersihkanHTML(in))
		for _, bad := range []string{"<script", "onerror", "onclick", "javascript:", "vbscript:", "<iframe", "<svg", "<style", "style=", "<object", "<embed", "<form", "<input", "data:text", "data:image/svg"} {
			if strings.Contains(out, bad) {
				t.Errorf("BersihkanHTML(%q) = %q masih berisi %q", in, out, bad)
			}
		}
	}
}

func TestBersihkanHTMLMempertahankanIsiTipTap(t *testing.T) {
	in := `<h2>Judul</h2><p style="text-align: center">Halo <strong>dunia</strong> <a href="https://contoh.com" target="_blank">link</a></p>` +
		`<img src="https://res.cloudinary.com/x/a.jpg" alt="Gambar" style="display: block; width: 50%; height: auto; border-radius: 12px; margin-left: 0; margin-right: auto;">` +
		`<ul><li>satu</li></ul><blockquote>kutip</blockquote><pre><code>kode &lt;b&gt;</code></pre>` +
		`<img src="data:image/png;base64,iVBORw0KGgo=">`
	out := BersihkanHTML(in)
	for _, want := range []string{
		"<h2>Judul</h2>",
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
