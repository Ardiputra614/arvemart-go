package toko

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/cachedata"
	"arvemart-go/app/models"
)

// SlugBisaDibeli adalah slug layanan yang punya minimal satu yang bisa dibeli:
// produk yang aktif di admin dan di penyedia, tidak gangguan, di bawah batas
// harga modal dan penyedianya (atau cadangannya) aktif, atau tagihan
// pascabayar lama (product_pascas). Layanan di luar daftar ini tidak tampil di
// toko; services.is_active tidak diubah, jadi ia muncul lagi sendiri.
func (s *Service) SlugBisaDibeli(ctx context.Context) (map[string]bool, error) {
	return cachedata.Remember(ctx, "layanan:bisa-dibeli", func() (map[string]bool, error) {
		ctx := SekaliBaca(ctx)
		rows, err := database.For[models.Product](s.DB).
			Select("slug", "price", "product_type", "provider", "buyer_sku_code", "alt_sku_code", "alt_provider", "priority_provider",
				"selling_price", "brand", "category", "type", "product_name", "is_active", "buyer_product_status", "seller_product_status", "gangguan").
			Where("is_active", true).Where("buyer_product_status", true).Where("seller_product_status", true).Get(ctx)
		if err != nil {
			return nil, err
		}
		SiapkanCadangan(ctx, rows)
		batas := BatasHargaModal(ctx)
		_, off := s.menuProvider(ctx)
		z := s.zona(ctx)
		ada := map[string]bool{}
		for _, p := range rows {
			if ada[p.Slug] || !Sellable(p) || !DalamBatasModal(p, batas) {
				continue
			}
			// Produk provider di luar aturan kategorinya tidak dijual.
			if pil, ok := s.pilihan(ctx, jenisProduk(p), off); ok && penyedia(p) != pil.Utama && penyedia(p) != pil.Cadangan {
				continue
			}
			if !s.bisaDikirim(ctx, p, off, z) {
				continue
			}
			ada[p.Slug] = true
		}
		pasca, err := database.For[models.ProductPasca](s.DB).Select("slug", "buyer_sku_code").
			Where("buyer_product_status", true).Where("seller_product_status", true).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, p := range pasca {
			provider := providerVIP
			if strings.HasPrefix(p.BuyerSKUCode, aidipaySKU) {
				provider = ProviderAidiPay
			}
			if !off[provider] {
				ada[p.Slug] = true
			}
		}
		return ada, nil
	})
}

var (
	angkaRe  = regexp.MustCompile(`\d[\d.,]*`)
	nolRe    = regexp.MustCompile(`\(\s*(\d[\d.,]*)\s*\+\s*0\s*\)`)
	ribuanRe = regexp.MustCompile(`\b[1-9]\d{0,2}(?:[.,]\d{3})+\b`)
)

func tanpaPemisah(s string) string { return strings.NewReplacer(".", "", ",", "").Replace(s) }

// tanpaBonusNol membuang "(60 + 0)" sesudah jumlah yang sama.
func tanpaBonusNol(name string) string {
	pertama := tanpaPemisah(angkaRe.FindString(name))
	return nolRe.ReplaceAllStringFunc(name, func(m string) string {
		if tanpaPemisah(nolRe.FindStringSubmatch(m)[1]) == pertama && strings.Index(name, m) > 0 {
			return " "
		}
		return m
	})
}

// KunciTampil: produk berkunci sama adalah barang yang sama, jadi di toko
// cukup tampil sekali (yang termurah). Hanya beda tulisan yang pasti tidak
// berarti yang disamakan: titik ribuan ("4.680" dan "4680"), "Coin" dan
// "Coins", bonus nol "(60 + 0)" dan kata "Instant". Voucher, PROMO,
// membership, wilayah dan bonus lain tetap terpisah.
func KunciTampil(p models.Product) string {
	if p.NormalizedName != nil && *p.NormalizedName != "" {
		return *p.NormalizedName
	}
	name := tanpaBonusNol(strings.ToLower(p.ProductName))
	// Kuota data boleh berdesimal ("1.500 GB"), jadi dibiarkan.
	if !ukuranData.MatchString(name) {
		name = ribuanRe.ReplaceAllStringFunc(name, tanpaPemisah)
	}
	words := slices.DeleteFunc(strings.Fields(name), func(w string) bool { return w == "instant" })
	for i, w := range words {
		if s, ok := satuanGame[w]; ok {
			words[i] = s
		}
	}
	if len(words) == 0 {
		return p.BuyerSKUCode
	}
	return strings.Join([]string{p.ProductType, strings.ToLower(p.Category), KunciMerek(p.Brand), strings.Join(words, " ")}, "|")
}
