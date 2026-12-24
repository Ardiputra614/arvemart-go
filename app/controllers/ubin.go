package controllers

import (
	"hash/fnv"
	"strings"
	"unicode"
)

// tileInitials adalah huruf awal dua kata pertama nama layanan ("Mobile
// Legends" jadi "ML"), atau dua huruf pertama bila namanya satu kata.
func tileInitials(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) == 0 {
		return "?"
	}
	out := []rune(words[0])
	if len(words) > 1 {
		out = []rune{out[0], []rune(words[1])[0]}
	}
	return strings.ToUpper(string(out[:min(len(out), 2)]))
}

// tone memilih satu dari enam warna kotak (.ubin-1 sampai .ubin-6 di
// app.css); nama yang sama selalu mendapat warna yang sama.
func tone(name string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return int(h.Sum32()%6) + 1
}
