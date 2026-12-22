package konten

import (
	"strings"
	"testing"
)

// Aturan lengkap dan tes serangan ada di app/sanitasi; di sini hanya
// memastikan BersihkanHTML memakai pembersih itu.
func TestBersihkanHTMLMemakaiSanitasi(t *testing.T) {
	if got := BersihkanHTML(`<h1>J</h1><img src=x onerror=alert(1)>`); strings.Contains(got, "onerror") || !strings.Contains(got, "<h2>J</h2>") {
		t.Fatalf("BersihkanHTML = %q", got)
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
