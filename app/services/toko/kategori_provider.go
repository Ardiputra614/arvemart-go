package toko

import (
	"context"
	"slices"
	"strings"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/cachedata"
	"arvemart-go/app/models"
	"arvemart-go/app/services/wa"
)

// Tiap kategori punya provider utama dan cadangan (tabel provider_kategori).
// Toko menampilkan produk provider utama; produk cadangan hanya tampil bila
// utamanya tidak punya produk itu yang bisa dibeli (lihat SesuaiKategori), dan
// cadangan pesanan hanya pasangan yang sama persis. Tagihan hanya AidiPay.

const jenisTagihan = "tagihan"

// JenisProvider adalah kategori yang bisa diatur, urut tampil di admin.
var JenisProvider = []struct{ Kode, Nama string }{
	{"game", "Game dan voucher"}, {"sosmed", "Sosmed"}, {"lain", "Aplikasi premium dan lainnya"},
	{"pulsa", "Pulsa"}, {"data", "Paket data"}, {"pln", "Token PLN"}, {"emoney", "E-wallet"},
}

// PilihanProvider: Cadangan kosong berarti tanpa cadangan.
type PilihanProvider struct{ Utama, Cadangan string }

func pilihanBawaan(jenis string) PilihanProvider {
	switch jenis {
	case "pulsa", "data", "pln", "emoney":
		return PilihanProvider{ProviderAidiPay, providerVIP}
	}
	return PilihanProvider{providerVIP, ""}
}

// jenisProduk mengelompokkan produk untuk aturan provider.
func jenisProduk(p models.Product) string {
	switch {
	case p.ProductType == SyncPostpaid:
		return jenisTagihan
	case p.ProductType == SyncSocialMedia:
		return "sosmed"
	case p.ProductType == SyncGameFeature:
		return "game"
	}
	// Kategori AidiPay pasti; VIP ditebak dari nama dan brand.
	if p.Provider == ProviderAidiPay {
		switch p.Category {
		case "Pulsa":
			return "pulsa"
		case "Data":
			return "data"
		case "PLN":
			return "pln"
		case "E-Money":
			return "emoney"
		}
	}
	switch k := kindOf(p); k {
	case "games":
		return "game"
	case "pulsa", "data", "pln", "emoney":
		return k
	}
	return "lain"
}

// SemuaSeluler: semua produknya pulsa atau paket data operator Indonesia, jadi
// tujuannya nomor HP berawalan 08 (halaman pesan memeriksanya).
func SemuaSeluler(products []models.Product) bool {
	for _, p := range products {
		if j := jenisProduk(p); j != "pulsa" && j != "data" || operatorLuar(p) {
			return false
		}
	}
	return len(products) > 0
}

// penyedia adalah provider sebuah produk; data lama selain AidiPay dikirim
// lewat VIP.
func penyedia(p models.Product) string {
	if p.Provider == ProviderAidiPay {
		return ProviderAidiPay
	}
	return providerVIP
}

// AturanKategori: pilihan admin per kategori, atau bawaannya.
func (s *Service) AturanKategori(ctx context.Context) (map[string]PilihanProvider, error) {
	return cachedata.Remember(ctx, "provider:kategori", func() (map[string]PilihanProvider, error) {
		out := map[string]PilihanProvider{}
		for _, j := range JenisProvider {
			out[j.Kode] = pilihanBawaan(j.Kode)
		}
		rows, err := database.For[models.ProviderKategori](s.DB).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if _, ok := out[r.Jenis]; ok {
				out[r.Jenis] = PilihanProvider{r.Utama, r.Cadangan}
			}
		}
		return out, nil
	})
}

// SimpanAturanKategori menyimpan pilihan admin.
func (s *Service) SimpanAturanKategori(ctx context.Context, pilih map[string]PilihanProvider) error {
	rows, err := database.For[models.ProviderKategori](s.DB).Get(ctx)
	if err != nil {
		return err
	}
	ada := map[string]int64{}
	for _, r := range rows {
		ada[r.Jenis] = r.ID
	}
	for _, j := range JenisProvider {
		p, ok := pilih[j.Kode]
		if !ok {
			continue
		}
		if id := ada[j.Kode]; id > 0 {
			_, err = database.For[models.ProviderKategori](s.DB).Where("id", id).
				Update(ctx, map[string]any{"utama": p.Utama, "cadangan": p.Cadangan})
		} else {
			err = database.For[models.ProviderKategori](s.DB).Create(ctx, &models.ProviderKategori{Jenis: j.Kode, Utama: p.Utama, Cadangan: p.Cadangan})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// bisaDipakai: provider dinyalakan di menu Provider dan sudah diatur di server.
func (s *Service) bisaDipakai(name string, off map[string]bool) bool {
	return name != "" && !off[name] && s.providerSiap(name)
}

// pilihan untuk satu kategori. Bila utamanya tidak bisa dipakai, cadangan
// menjadi utama. ok false untuk tagihan (tanpa aturan).
func (s *Service) pilihan(ctx context.Context, jenis string, off map[string]bool) (PilihanProvider, bool) {
	if jenis == jenisTagihan {
		return PilihanProvider{}, false
	}
	all, err := s.AturanKategori(ctx)
	if err != nil {
		s.Log.Warn("[PROVIDER] gagal membaca aturan kategori", "error", err)
	}
	p, ok := all[jenis]
	if !ok {
		p = pilihanBawaan(jenis)
	}
	if !s.bisaDipakai(p.Utama, off) && s.bisaDipakai(p.Cadangan, off) {
		p.Utama, p.Cadangan = p.Cadangan, p.Utama
	}
	return p, true
}

// SesuaiKategori menyaring produk satu layanan menurut provider kategorinya.
// rows berisi semua produk yang dinyalakan admin, termasuk yang sedang ditutup
// penyedia, supaya cadangan hanya muncul saat memang diperlukan.
func (s *Service) SesuaiKategori(ctx context.Context, rows []models.Product) []models.Product {
	_, off := s.menuProvider(ctx)
	z := s.zona(ctx)
	utamaAda := map[string]bool{}
	for _, p := range rows {
		j := jenisProduk(p)
		if pil, ok := s.pilihan(ctx, j, off); ok && penyedia(p) == pil.Utama && Sellable(p) && s.bisaDikirim(ctx, p, off, z) {
			utamaAda[j] = true
		}
	}
	out := make([]models.Product, 0, len(rows))
	for _, p := range rows {
		j := jenisProduk(p)
		pil, ok := s.pilihan(ctx, j, off)
		switch {
		case !ok || penyedia(p) == pil.Utama:
		case penyedia(p) == pil.Cadangan && (!utamaAda[j] || menggantikan(p, rows, pil.Utama)):
		default:
			continue
		}
		out = append(out, p)
	}
	return out
}

// menggantikan: c sama persis dengan produk utama yang sedang tidak bisa
// dibeli.
func menggantikan(c models.Product, rows []models.Product, utama string) bool {
	k, punyaKunci := KunciBarang(c)
	mati := false
	for _, u := range rows {
		if penyedia(u) != utama {
			continue
		}
		uk, ok := KunciBarang(u)
		sama := punyaKunci && ok && uk == k
		pasangan := strings.TrimSpace(deref(u.AltSKUCode)) == c.BuyerSKUCode || strings.TrimSpace(deref(c.AltSKUCode)) == u.BuyerSKUCode
		if !sama && !pasangan {
			continue
		}
		if Sellable(u) {
			return false
		}
		mati = true
	}
	return mati
}

// PeringatanProvider adalah kalimat untuk admin bila provider utama sebuah
// kategori tidak bisa dipakai atau saldonya menipis.
func (s *Service) PeringatanProvider(ctx context.Context) []string {
	const menipis = 50_000
	all, err := s.AturanKategori(ctx)
	if err != nil {
		return nil
	}
	_, off := s.menuProvider(ctx)
	var out []string
	dipakai := map[string][]string{}
	for _, j := range JenisProvider {
		p := all[j.Kode]
		if s.bisaDipakai(p.Utama, off) {
			dipakai[p.Utama] = append(dipakai[p.Utama], j.Nama)
			continue
		}
		// Belum diatur sama sekali (misalnya belum punya kunci AidiPay) tidak
		// perlu diributkan bila cadangannya jalan.
		sebab := "belum diatur di server"
		if off[p.Utama] {
			sebab = "dimatikan di menu Provider"
		}
		switch {
		case !s.bisaDipakai(p.Cadangan, off):
			out = append(out, j.Nama+": "+namaProvider(p.Utama)+" "+sebab+" dan tidak ada cadangan, produknya tidak bisa dibeli.")
		case off[p.Utama]:
			out = append(out, j.Nama+": "+namaProvider(p.Utama)+" "+sebab+", sementara dipakai "+namaProvider(p.Cadangan)+".")
		}
	}
	profil := models.Profil(ctx)
	saldo := map[string]float64{providerVIP: profil.SaldoVip, ProviderAidiPay: profil.SaldoAidiPay}
	for _, name := range []string{providerVIP, ProviderAidiPay} {
		if kategori := dipakai[name]; len(kategori) > 0 && saldo[name] < menipis {
			slices.Sort(kategori)
			out = append(out, "Saldo "+namaProvider(name)+" tinggal Rp"+wa.Rupiah(max(saldo[name], 0))+
				". Isi supaya pesanan "+strings.Join(kategori, ", ")+" tidak gagal.")
		}
	}
	return out
}
