// Package konten berisi logika blog (artikel, story, komentar, rating,
// view), FAQ, banner dan halaman kebijakan. Controller memanggil fungsi di
// sini supaya halaman HTML dan API JSON memakai aturan yang sama.
package konten

import (
	"html"
	"regexp"

	"arvemart-go/app/sanitasi"
)

// BersihkanHTML mengembalikan HTML aman dari editor admin. Aturannya ada di
// satu tempat: package app/sanitasi.
func BersihkanHTML(src string) string { return sanitasi.HTML(src) }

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
func TeksPolos(s string, maks int) string { return sanitasi.Teks(s, maks) }
