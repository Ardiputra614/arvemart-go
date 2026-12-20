package htmlaman

import (
	"strings"
	"testing"
)

func TestClean(t *testing.T) {
	cases := map[string]string{
		`<p>Halo <b>dunia</b></p>`:                     `<p>Halo <b>dunia</b></p>`,
		`<script>alert(1)</script><p>x</p>`:            `<p>x</p>`,
		`<img src=x onerror=alert(1)>`:                 `<img src="x" loading="lazy">`,
		`<a href="javascript:alert(1)">klik</a>`:       `<a rel="nofollow noopener noreferrer">klik</a>`,
		`<a href=" JaVaScRiPt:alert(1)">k</a>`:         `<a rel="nofollow noopener noreferrer">k</a>`,
		"<a href=\"java\tscript:x\">k</a>":             `<a rel="nofollow noopener noreferrer">k</a>`,
		`<a href="https://contoh.com/a?b=1&c=2">k</a>`: `<a href="https://contoh.com/a?b=1&amp;c=2" rel="nofollow noopener noreferrer">k</a>`,
		`<p style="color:red" onclick="x()">t</p>`:     `<p>t</p>`,
		`<iframe src="https://evil"></iframe>ok`:       `ok`,
		`<style>body{}</style><h2>J</h2>`:              `<h2>J</h2>`,
		`<img src="data:image/png;base64,AAA">`:        `<img loading="lazy">`,
		`<svg><script>x</script></svg>teks`:            `teks`,
		`<div><p>tidak ditutup`:                        `<div><p>tidak ditutup</p></div>`,
		`</p>penutup liar`:                             `penutup liar`,
		`<ul><li>a</li><li>b</li></ul>`:                `<ul><li>a</li><li>b</li></ul>`,
		`teks &lt;b&gt; tetap`:                         `teks &lt;b&gt; tetap`,
		`<img src="//evil.com/x.png">`:                 `<img loading="lazy">`,
		`<form action="/x"><input name=a></form>isi`:   `isi`,
	}
	for in, want := range cases {
		got := Clean(in)
		// urutan tag yang ditutup otomatis bisa berbeda; cek isinya saja untuk kasus itu
		if strings.HasPrefix(in, "<div><p>") {
			if !strings.Contains(got, "<div><p>tidak ditutup") || strings.Count(got, "</") != 2 {
				t.Errorf("Clean(%q) = %q", in, got)
			}
			continue
		}
		if got != want {
			t.Errorf("Clean(%q) = %q, mau %q", in, got, want)
		}
	}
}

func TestText(t *testing.T) {
	if got := Text(`<p>Halo <b>dunia</b></p><script>x()</script>`); got != "Halo dunia" {
		t.Fatalf("Text = %q", got)
	}
}
