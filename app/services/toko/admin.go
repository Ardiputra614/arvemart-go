package toko

import (
	"context"
	"sort"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// CategoryRefresh adalah hasil tarik ulang kategori provider, bentuknya
// sama dengan refreshProviderCategories di lib/product-sync.ts.
type CategoryRefresh struct {
	Synced     int `json:"synced"`
	Backfilled int `json:"backfilled"`
	Total      int `json:"total"`
}

// ProviderError adalah kesalahan dari sisi provider (belum didukung atau
// belum dikonfigurasi) yang aman ditampilkan ke admin. Kesalahan lain dari
// RefreshCategoriesFromProvider berasal dari database.
type ProviderError string

func (e ProviderError) Error() string { return string(e) }

// RefreshCategoriesFromProvider menarik daftar kategori dari katalog VIP
// (prabayar, sosmed, game & streaming), menyimpannya ke provider_categories
// lalu melengkapinya dari kategori produk. Satu katalog yang gagal tidak
// menggagalkan katalog lain. Dipakai tombol "Tarik Kategori VIP" di admin.
func (s *Service) RefreshCategoriesFromProvider(ctx context.Context, provider string) (CategoryRefresh, error) {
	provider = NormalizeProvider(provider)
	var out CategoryRefresh
	if provider != "vipreseller" {
		return out, ProviderError(`Provider "` + provider + `" belum didukung`)
	}
	c := s.VIP()
	if !c.Configured() {
		return out, ProviderError("VIP-Reseller belum dikonfigurasi")
	}
	sources := []struct {
		t     string
		fetch func(context.Context) ([]map[string]any, error)
	}{
		{SyncPrepaid, c.Services},
		{SyncSocialMedia, c.SocialMediaServices},
		{SyncGameFeature, c.GameFeatureServices},
	}
	counts := map[string]int{}
	for _, src := range sources {
		list, err := src.fetch(ctx)
		if err != nil {
			s.Log.Info("[SYNC] katalog kategori dilewati", "type", src.t, "error", err)
			continue
		}
		for _, raw := range list {
			it := item(raw)
			cat := it.str("category")
			if src.t == SyncGameFeature {
				cat = normalizeGame(it)
			}
			if cat == "" {
				cat = "Umum"
			}
			counts[clip255(cat)]++
		}
	}
	now := s.Now().UTC()
	names := make([]string, 0, len(counts))
	for c := range counts {
		names = append(names, c)
	}
	sort.Strings(names)
	rows := make([]models.ProviderCategory, 0, len(names))
	for _, c := range names {
		rows = append(rows, models.ProviderCategory{Provider: provider, Category: c, ProductCount: counts[c], IsActive: true, LastSyncAt: &now})
	}
	if len(rows) > 0 {
		// updated_at ditambahkan Upsert sendiri (ditulis dua kali ditolak PostgreSQL).
		if _, err := database.For[models.ProviderCategory](s.DB).Upsert(ctx, rows,
			[]string{"provider", "category"}, []string{"product_count", "is_active", "last_sync_at"}); err != nil {
			return out, err
		}
	}
	out.Synced, out.Total = len(rows), len(rows)
	n, err := s.BackfillProviderCategories(ctx, provider)
	out.Backfilled = n
	return out, err
}
