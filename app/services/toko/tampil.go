package toko

import (
	"context"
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
		rows, err := database.For[models.Product](s.DB).
			Select("slug", "price", "product_type", "provider", "buyer_sku_code", "alt_sku_code", "alt_provider", "priority_provider",
				"selling_price", "is_active", "buyer_product_status", "seller_product_status", "gangguan").
			Where("is_active", true).Where("buyer_product_status", true).Where("seller_product_status", true).Get(ctx)
		if err != nil {
			return nil, err
		}
		batas := models.Profil(ctx).BatasHargaModal
		_, off := s.menuProvider(ctx)
		ada := map[string]bool{}
		for _, p := range rows {
			if ada[p.Slug] || !Sellable(p) || !DalamBatasModal(p, batas) {
				continue
			}
			utama := providerVIP
			if p.Provider == ProviderAidiPay {
				utama = ProviderAidiPay
			}
			// Penyedia utamanya dimatikan: hanya produk bercadangan yang masih
			// bisa dikirim.
			if off[utama] && (strings.TrimSpace(deref(p.AltSKUCode)) == "" || len(s.ruteProduk(ctx, p, 1, float64(p.SellingPrice))) == 0) {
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
