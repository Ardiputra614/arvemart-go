package controllers

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/seo"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/cachedata"
	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Status produk di daftar harga.
const (
	statusTersedia = "Tersedia"
	statusGangguan = "Gangguan"
	statusKosong   = "Tidak tersedia" // dimatikan provider
)

// PriceRow adalah satu produk di daftar harga. Hanya harga jual: harga modal
// dan nama provider tidak pernah masuk ke halaman.
type PriceRow struct {
	Name   string
	Price  int64
	Unit   bool // sosmed: harga per item
	Bill   bool // tagihan: harganya dari cek tagihan
	Status string
	Hidden bool // tidak cocok dengan pencarian
}

// PriceCard adalah satu layanan beserta produknya.
type PriceCard struct {
	Name, Category, Href string
	Rows                 []PriceRow
	Open, Hidden         bool
}

// loadPriceList menyusun semua layanan aktif dengan dua query (layanan dan
// produk). Aturannya sama dengan halaman layanan (batas harga modal, nama
// kembar), ditambah produk yang sedang dimatikan provider supaya statusnya
// terlihat. Produk yang dinonaktifkan admin tidak ikut.
func loadPriceList(ctx context.Context, svc *toko.Service) ([]PriceCard, error) {
	svcs, err := activeServices().OrderBy("-display_priority").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	cats, err := categoryMap(ctx, svcs)
	if err != nil {
		return nil, err
	}
	products, err := database.For[models.Product](database.Default()).
		Select("id", "slug", "product_name", "price", "selling_price", "product_type", "provider", "normalized_name",
			"buyer_sku_code", "alt_sku_code", "alt_provider", "priority_provider", "brand", "category", "type", "buyer_product_status", "seller_product_status", "is_active", "gangguan").
		Where("is_active", true).OrderBy("selling_price").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	bySlug := map[string][]models.Product{}
	for _, p := range svc.Dijual(ctx, products) {
		bySlug[p.Slug] = append(bySlug[p.Slug], p)
	}
	batas := models.Profil(ctx).BatasHargaModal
	var out []PriceCard
	for _, s := range svcs {
		cat, ok := cats[s.CategoryID]
		if ok && !cat.IsActive {
			continue
		}
		var hidup, mati []models.Product
		for _, p := range bySlug[s.Slug] {
			if p.BuyerProductStatus && p.SellerProductStatus {
				hidup = append(hidup, p)
			} else {
				mati = append(mati, p)
			}
		}
		// Yang hidup didahulukan, supaya kembaran yang mati tidak menutupinya.
		seen := map[string]bool{}
		kembar := cadanganKembar(hidup, batas)
		ps := produkUnik(hidup, batas, seen, kembar)
		tampil := map[string]bool{}
		for _, p := range ps {
			tampil[p.BuyerSKUCode] = true
		}
		// Yang mati tetapi barangnya masih dijual lewat pasangannya tidak
		// diulang sebagai "Tidak tersedia".
		mati = slices.DeleteFunc(mati, func(p models.Product) bool {
			return kembar[p.BuyerSKUCode] || p.AltSKUCode != nil && tampil[*p.AltSKUCode]
		})
		ps = append(ps, produkUnik(mati, batas, seen, cadanganKembar(mati, batas))...)
		slices.SortStableFunc(ps, func(a, b models.Product) int { return cmp.Compare(a.SellingPrice, b.SellingPrice) })

		card := PriceCard{Name: s.Name, Category: cat.Name, Href: cardFor(s, cat.Name).Href}
		for _, p := range ps {
			bill := toko.IsBill(p)
			if !bill && p.SellingPrice <= 0 {
				continue
			}
			status := statusTersedia
			switch {
			case !p.BuyerProductStatus || !p.SellerProductStatus:
				status = statusKosong
			case p.Gangguan:
				status = statusGangguan
			}
			card.Rows = append(card.Rows, PriceRow{Name: p.ProductName, Price: p.SellingPrice, Bill: bill,
				Unit: p.ProductType == toko.SyncSocialMedia, Status: status})
		}
		if len(card.Rows) > 0 {
			out = append(out, card)
		}
	}
	return out, nil
}

// filterPriceList menandai produk yang cocok dengan q: semua kata harus ada
// di nama layanan, kategori atau produk. Kartu yang cocok terbuka. Hasilnya
// salinan, karena daftar asal ada di cache. found false bila tidak ada satu
// pun yang cocok.
func filterPriceList(cards []PriceCard, q string) (out []PriceCard, found bool) {
	words := strings.Fields(strings.ToLower(q))
	if len(words) == 0 {
		return cards, len(cards) > 0
	}
	out = slices.Clone(cards)
	for i := range out {
		c := &out[i]
		c.Rows = slices.Clone(c.Rows)
		n := 0
		for j := range c.Rows {
			hay := strings.ToLower(c.Name + " " + c.Category + " " + c.Rows[j].Name)
			c.Rows[j].Hidden = slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(hay, w) })
			if !c.Rows[j].Hidden {
				n++
			}
		}
		c.Open, c.Hidden = n > 0, n == 0
		found = found || n > 0
	}
	return out, found
}

// PriceList: GET /daftar-harga?q=, harga jual dan status semua produk per
// layanan. Halaman ini sengaja tidak ada di menu.
func (h TokoPages) PriceList(c *web.Context) error {
	ctx := c.Context()
	all, err := cachedata.Remember(ctx, "daftar-harga", func() ([]PriceCard, error) { return loadPriceList(ctx, h.Svc) })
	if err != nil {
		return err
	}
	q := strings.TrimSpace(c.Query("q"))
	if len(q) > 100 {
		q = q[:100]
	}
	cards, found := filterPriceList(all, q)
	profil := profilTampil(ctx)
	return page(c, "toko/daftar-harga", seo.Meta{
		Title:       "Daftar Harga",
		Description: "Daftar harga dan status semua produk di " + profil.ApplicationName + ": game, pulsa, paket data, token listrik dan lainnya.",
		Canonical:   h.App.Config.URL + "/daftar-harga",
		Image:       h.App.Config.URL + "/assets/icons/og.jpg",
	}, web.Map{"Cards": cards, "Query": q, "Found": found})
}
