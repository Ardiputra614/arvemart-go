package controllers

import (
	"cmp"
	"slices"
	"strings"
)

// Tipe dan pencarian daftar harga. Sengaja hanya memakai pustaka standar.

// PriceRow adalah satu produk di daftar harga. Hanya harga jual: harga modal
// dan nama provider tidak pernah masuk ke halaman.
type PriceRow struct {
	Name   string
	Price  int64
	Unit   bool // sosmed: harga per item
	Bill   bool // tagihan: harganya dari cek tagihan
	Status string
}

// PriceCard adalah satu layanan beserta produknya.
type PriceCard struct {
	Name, Slug, Category, Href string
	Rows                       []PriceRow
	Open, Hidden               bool
}

// PriceHit adalah satu saran pencarian: layanan, atau produk bila Product
// diisi.
type PriceHit struct {
	Slug, Service, Category, Product string
	Price                            int64
	Unit, Bill                       bool
}

// jatahBaris membatasi produk yang langsung ditampilkan hasil ?q=; kartu cocok
// selebihnya tetap tertutup.
const jatahBaris = 120

func kataCari(q string) []string { return strings.Fields(strings.ToLower(q)) }

// memuat memberi tahu apakah semua kata ada di teks (huruf kecil).
func memuat(teks string, kata []string) bool {
	return !slices.ContainsFunc(kata, func(w string) bool { return !strings.Contains(teks, w) })
}

// filterPriceList dipakai halaman ?q= (juga tanpa JavaScript): semua kata
// harus ada di nama layanan, kategori atau produk. Kartu yang cocok hanya
// berisi produk yang cocok dan terbuka sampai jatah baris habis; yang tidak
// cocok disembunyikan. Hasilnya salinan, karena daftar asal ada di cache.
// found false bila tidak ada satu pun yang cocok.
func filterPriceList(cards []PriceCard, q string) (out []PriceCard, found bool) {
	kata := kataCari(q)
	if len(kata) == 0 {
		return cards, len(cards) > 0
	}
	out = slices.Clone(cards)
	sisa := jatahBaris
	for i := range out {
		c := &out[i]
		var rows []PriceRow
		for _, r := range c.Rows {
			if memuat(strings.ToLower(c.Name+" "+c.Category+" "+r.Name), kata) {
				rows = append(rows, r)
			}
		}
		c.Rows, c.Hidden, c.Open = rows, len(rows) == 0, len(rows) > 0 && sisa > 0
		sisa -= len(rows)
		found = found || len(rows) > 0
	}
	return out, found
}

// suggestPrices memberi paling banyak n saran: layanan yang namanya cocok
// dulu (yang diawali q paling atas), lalu produk. Produk dari layanan yang
// sudah disarankan lewat namanya tidak diulang.
func suggestPrices(cards []PriceCard, q string, n int) []PriceHit {
	kata := kataCari(q)
	if len(kata) == 0 {
		return nil
	}
	awal := strings.Join(kata, " ")
	var out []PriceHit
	kena := map[int]bool{}
	for i, c := range cards {
		if memuat(strings.ToLower(c.Name+" "+c.Category), kata) {
			kena[i] = true
			out = append(out, PriceHit{Slug: c.Slug, Service: c.Name, Category: c.Category})
		}
	}
	peringkat := func(h PriceHit) int {
		if strings.HasPrefix(strings.ToLower(h.Service), awal) {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(out, func(a, b PriceHit) int { return cmp.Compare(peringkat(a), peringkat(b)) })
	for i, c := range cards {
		if len(out) >= n {
			break
		}
		if kena[i] {
			continue
		}
		for _, r := range c.Rows {
			if len(out) >= n {
				break
			}
			if memuat(strings.ToLower(c.Name+" "+c.Category+" "+r.Name), kata) {
				out = append(out, PriceHit{Slug: c.Slug, Service: c.Name, Category: c.Category, Product: r.Name,
					Price: r.Price, Unit: r.Unit, Bill: r.Bill})
			}
		}
	}
	return out[:min(len(out), n)]
}
