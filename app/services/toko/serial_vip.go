package toko

import (
	"context"
	"strings"
	"time"
	"unicode"

	"arvemart-go/app/models"
	"arvemart-go/app/services/vip"
)

// serialVIP memilih SN/token dari pesanan VIP yang sukses. Menurut dokumentasi
// VIP, data berisi nomor tujuan yang kita kirim, dan contoh responsnya menaruh
// SN di note (tidak ditulis tegas). data yang bukan nomor tujuan tetap dipakai
// sebagai SN, supaya token tidak hilang bila VIP mengisinya di sana.
func serialVIP(t models.Transaction, d vip.OrderData) string {
	if data := strings.TrimSpace(d.Data); data != "" && !nomorTujuan(t, data) {
		return clip255(data)
	}
	note := strings.TrimSpace(d.Note)
	if nomorTujuan(t, note) || pemasokRe.MatchString(note) {
		return ""
	}
	return clip255(note)
}

// nomorTujuan memberi tahu apakah v hanya nomor tujuan pesanan itu sendiri
// (dengan atau tanpa zone).
func nomorTujuan(t models.Transaction, v string) bool {
	got := polos(v)
	if got == "" {
		return false
	}
	no, zone := SplitZone(deref(t.ProductType), t.CustomerNo)
	return got == polos(t.CustomerNo) || got == polos(no) || got == polos(no+zone)
}

// polos menyisakan huruf dan angka, dengan awalan 62 disamakan dengan 0.
func polos(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
	if rest, ok := strings.CutPrefix(s, "62"); ok {
		return "0" + rest
	}
	return s
}

// serialDariStatus menanyakan status sekali untuk SN yang tidak ikut di
// callback. Gagal bertanya tidak menahan pesanan yang sudah sukses.
func (s *Service) serialDariStatus(ctx context.Context, t models.Transaction) string {
	client, trx := s.VIP(), deref(t.ProviderTrxID)
	if trx == "" || !client.Configured() || deref(t.ProductType) == SyncSocialMedia {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res, err := client.Status(ctx, deref(t.ProductType), trx)
	if err != nil || !res.Result {
		return ""
	}
	if d := res.Order(); d.TrxID == trx {
		return serialVIP(t, d)
	}
	return ""
}
