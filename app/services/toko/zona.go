package toko

import (
	"context"
	"strings"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/cachedata"
	"arvemart-go/app/models"
)

// AidiPay tidak mendokumentasikan format server/zona (kita mengirim ID dan zona
// disambung). Sampai admin mencoba satu pesanan lalu menyalakannya per layanan
// (services.aidipay_zona), produk game berzona dari AidiPay tidak dijual di toko
// dan tidak dipakai sebagai cadangan. Topup admin (cash) tetap bisa, untuk uji.

type kunciUji struct{}

// UjiAdmin menandai permintaan admin yang boleh memakai AidiPay berzona yang
// masih ditahan.
func UjiAdmin(ctx context.Context) context.Context { return context.WithValue(ctx, kunciUji{}, true) }

// SedangUji: ctx berasal dari UjiAdmin.
func SedangUji(ctx context.Context) bool { v, _ := ctx.Value(kunciUji{}).(bool); return v }

// Berzona: layanan yang tujuannya ID dan server/zona.
func Berzona(v models.Service) bool {
	return v.CustomerNoFormat == "dua_input" || strings.TrimSpace(deref(v.Field2Label)) != "" || namaBerzona(v.Name)
}

func namaBerzona(name string) bool {
	g, ok := findGame(name)
	return ok && g.field2 != ""
}

type zonaLayanan struct{ ada, tahan map[string]bool }

// ditahan: p tidak boleh dikirim lewat AidiPay oleh pembeli. Produk yang belum
// masuk layanan dinilai dari nama gamenya.
func (z zonaLayanan) ditahan(p models.Product) bool {
	if p.ProductType != SyncGameFeature {
		return false
	}
	if z.ada[p.Slug] {
		return z.tahan[p.Slug]
	}
	return namaBerzona(serviceName(p))
}

func (s *Service) zona(ctx context.Context) zonaLayanan {
	z, err := cachedata.Remember(ctx, "zona:ditahan", func() (zonaLayanan, error) {
		z := zonaLayanan{ada: map[string]bool{}, tahan: map[string]bool{}}
		rows, err := database.For[models.Service](s.DB).Select("slug", "name", "customer_no_format", "field2_label", "aidipay_zona").Get(ctx)
		if err != nil {
			return z, err
		}
		for _, v := range rows {
			z.ada[v.Slug] = true
			if !v.AidiPayZona && Berzona(v) {
				z.tahan[v.Slug] = true
			}
		}
		return z, nil
	})
	if err != nil {
		s.Log.Warn("[ZONA] gagal membaca layanan", "error", err)
	}
	return z
}

// bisaDikirim: p masih bisa dikirim lewat providernya sendiri atau pasangannya.
func (s *Service) bisaDikirim(ctx context.Context, p models.Product, off map[string]bool, z zonaLayanan) bool {
	utama := providerVIP
	if p.Provider == ProviderAidiPay {
		utama = ProviderAidiPay
	}
	if !off[utama] && (utama != ProviderAidiPay || SedangUji(ctx) || !z.ditahan(p)) {
		return true
	}
	// Hanya produk bercadangan yang perlu diperiksa lebih jauh.
	return strings.TrimSpace(deref(p.AltSKUCode)) != "" && len(s.ruteProduk(ctx, p, 1, float64(p.SellingPrice))) > 0
}
