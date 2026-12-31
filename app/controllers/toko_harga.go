package controllers

import (
	"cmp"
	"context"
	"net/http"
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

// loadPriceList menyusun semua layanan yang tampil dengan layanan dan
// produknya. Aturannya sama dengan halaman layanan (batas harga modal, nama
// kembar), ditambah produk yang sedang dimatikan provider supaya statusnya
// terlihat. Produk yang dinonaktifkan admin tidak ikut.
func loadPriceList(ctx context.Context, svc *toko.Service) ([]PriceCard, error) {
	q, err := shownServices(ctx, svc)
	if err != nil {
		return nil, err
	}
	svcs, err := q.OrderBy("-display_priority").OrderBy("name").Get(ctx)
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
	perSlug := map[string][]models.Product{}
	for _, p := range products {
		perSlug[p.Slug] = append(perSlug[p.Slug], p)
	}
	bySlug := map[string][]models.Product{}
	for slug, rows := range perSlug {
		bySlug[slug] = svc.Dijual(ctx, svc.SesuaiKategori(ctx, rows))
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
		slices.SortStableFunc(ps, func(a, b models.Product) int {
			return cmp.Or(cmp.Compare(toko.UrutanSeluler(a), toko.UrutanSeluler(b)), cmp.Compare(a.SellingPrice, b.SellingPrice))
		})

		card := PriceCard{Name: s.Name, Slug: s.Slug, Category: cat.Name, Href: cardFor(s, cat.Name).Href}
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

// daftarHarga adalah daftar lengkap dari cache (paling lama 1 menit).
func (h TokoPages) daftarHarga(ctx context.Context) ([]PriceCard, error) {
	return cachedata.Remember(ctx, "daftar-harga", func() ([]PriceCard, error) { return loadPriceList(ctx, h.Svc) })
}

func queryCari(c *web.Context) string {
	q := strings.TrimSpace(c.Query("q"))
	if len(q) > 100 {
		q = q[:100]
	}
	return q
}

// PriceList: GET /daftar-harga, harga jual dan status semua produk per
// layanan. Halaman ini sengaja tidak ada di menu. Yang dikirim hanya nama
// layanan; produknya dimuat saat kartu dibuka (PriceProducts). Tanpa
// JavaScript, ?layanan=slug membuka satu layanan dan ?q= mencari.
func (h TokoPages) PriceList(c *web.Context) error {
	ctx := c.Context()
	all, err := h.daftarHarga(ctx)
	if err != nil {
		return err
	}
	q := queryCari(c)
	cards, found := filterPriceList(all, q)
	if slug := c.Query("layanan"); q == "" && slug != "" {
		if i := slices.IndexFunc(all, func(k PriceCard) bool { return k.Slug == slug }); i >= 0 {
			cards = slices.Clone(all)
			cards[i].Open = true
		}
	}
	profil := profilTampil(ctx)
	return page(c, "toko/daftar-harga", seo.Meta{
		Title:       "Daftar Harga",
		Description: "Daftar harga dan status semua produk di " + profil.ApplicationName + ": game, pulsa, paket data, token listrik dan lainnya.",
		Canonical:   h.App.Config.URL + "/daftar-harga",
		Image:       h.App.Config.URL + "/assets/icons/og.jpg",
	}, web.Map{"Cards": cards, "Query": q, "Found": found})
}

// PriceProducts: GET /daftar-harga/layanan/{slug}, potongan HTML berisi produk
// satu layanan.
func (h TokoPages) PriceProducts(c *web.Context) error {
	all, err := h.daftarHarga(c.Context())
	if err != nil {
		return err
	}
	slug := c.Param("slug")
	i := slices.IndexFunc(all, func(k PriceCard) bool { return k.Slug == slug })
	if i < 0 {
		return c.Text(http.StatusNotFound, "Layanan tidak ditemukan")
	}
	c.SetHeader("X-Robots-Tag", "noindex") // potongan, bukan halaman
	return c.View("toko/harga-produk", web.Map{"Card": all[i]})
}

// PriceSuggest: GET /daftar-harga/saran?q=, potongan HTML berisi saran.
func (h TokoPages) PriceSuggest(c *web.Context) error {
	all, err := h.daftarHarga(c.Context())
	if err != nil {
		return err
	}
	c.SetHeader("X-Robots-Tag", "noindex") // potongan, bukan halaman
	return c.View("toko/harga-saran", web.Map{"Hits": suggestPrices(all, queryCari(c), 8)})
}
