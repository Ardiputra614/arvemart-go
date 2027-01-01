package toko

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// Provider utama dan cadangan (VIP Reseller dan AidiPay). Sebuah produk punya
// cadangan bila "Provider cadangan" dan "SKU cadangan"-nya diisi. Urutannya
// dari menu Provider (angka Urutan, 1 = utama), atau "Prioritas provider" di
// produk. Pesanan hanya dialihkan bila provider pertama pasti menolak; hasil
// yang belum jelas tidak pernah dikirim ke provider lain.

const (
	providerVIP = "vipreseller"
	// fallbackUnsure: ada kiriman yang hasilnya tidak diketahui.
	fallbackUnsure = "unsure"
)

// rute adalah satu cara mengirim produk.
type rute struct {
	Provider, SKU, ProductType string
	Price                      int64
}

// urutanBawaan dipakai selama angka Urutan di menu Provider masih 0.
var urutanBawaan = map[string]int{ProviderAidiPay: 1, providerVIP: 2}

// Hasilnya tidak boleh diubah pemanggil (bisa dari memo, lihat SekaliBaca).
func (s *Service) menuProvider(ctx context.Context) (order map[string]int, off map[string]bool) {
	m := memoDari(ctx)
	if m != nil && m.menu != nil {
		return m.menu.order, m.menu.off
	}
	order, off = map[string]int{}, map[string]bool{}
	for k, v := range urutanBawaan {
		order[k] = v
	}
	rows, err := database.For[models.Provider](s.DB).Get(ctx)
	if err != nil {
		return order, off
	}
	for _, p := range rows {
		if p.Priority > 0 {
			order[p.Name] = p.Priority
		}
		off[p.Name] = !p.IsActive
	}
	if m != nil {
		m.menu = &providerMenu{order, off}
	}
	return order, off
}

// produkSKU mencari produk sebuah provider menurut SKU-nya.
func (s *Service) produkSKU(ctx context.Context, provider, sku string) (models.Product, bool) {
	m, k := memoDari(ctx), kunciSKU{provider, sku}
	if m != nil {
		if p, ok := m.sku[k]; ok || m.lengkap {
			if p == nil {
				return models.Product{}, false
			}
			return *p, true
		}
	}
	p, err := database.For[models.Product](s.DB).Where("buyer_sku_code", sku).Where("provider", provider).First(ctx)
	// Galat selain "tidak ada" tidak diingat.
	if m != nil && err == nil {
		m.sku[k] = &p
	} else if m != nil && database.IsNotFound(err) {
		m.sku[k] = nil
	}
	return p, err == nil
}

func (s *Service) providerSiap(name string) bool {
	if name == ProviderAidiPay {
		return s.AidiPayPPOB().Configured()
	}
	return s.VIP().Configured()
}

// ProviderMati: provider itu dimatikan di menu Provider.
func (s *Service) ProviderMati(ctx context.Context, name string) bool {
	_, off := s.menuProvider(ctx)
	return off[name]
}

// Dijual menyaring produk yang masih bisa dikirim lewat provider yang aktif:
// providernya sendiri, atau pasangannya (lihat juga zona.go).
func (s *Service) Dijual(ctx context.Context, rows []models.Product) []models.Product {
	_, off := s.menuProvider(ctx)
	z := s.zona(ctx)
	out := make([]models.Product, 0, len(rows))
	for _, p := range rows {
		if s.bisaDikirim(ctx, p, off, z) {
			out = append(out, p)
		}
	}
	return out
}

// ruteProduk mengembalikan cara mengirim produk p, yang diutamakan lebih dulu.
// selling adalah harga yang dibayar pembeli: cadangan yang modalnya lebih
// mahal dari itu tidak dipakai. Provider yang dimatikan tidak pernah ikut,
// jadi hasilnya bisa kosong.
func (s *Service) ruteProduk(ctx context.Context, p models.Product, qty int, selling float64) []rute {
	routes := s.semuaRute(ctx, p, qty, selling)
	_, off := s.menuProvider(ctx)
	// Admin yang menguji memilih produk AidiPay-nya sendiri.
	tahan := s.zona(ctx).ditahan(p) && !(SedangUji(ctx) && p.Provider == ProviderAidiPay)
	// Hanya provider utama dan cadangan kategorinya.
	pil, diatur := s.pilihan(ctx, jenisProduk(p), off)
	return slices.DeleteFunc(routes, func(r rute) bool {
		return off[r.Provider] || tahan && r.Provider == ProviderAidiPay ||
			diatur && r.Provider != pil.Utama && r.Provider != pil.Cadangan
	})
}

// semuaRute adalah ruteProduk sebelum provider yang dimatikan dibuang.
func (s *Service) semuaRute(ctx context.Context, p models.Product, qty int, selling float64) []rute {
	utama := rute{providerVIP, p.BuyerSKUCode, p.ProductType, p.Price}
	if p.Provider == ProviderAidiPay {
		utama.Provider = ProviderAidiPay
	}
	routes := []rute{utama}
	alt, sku := strings.ToLower(strings.TrimSpace(deref(p.AltProvider))), strings.TrimSpace(deref(p.AltSKUCode))
	if (alt != ProviderAidiPay && alt != providerVIP) || alt == utama.Provider || sku == "" ||
		(p.ProductType != SyncPrepaid && p.ProductType != SyncGameFeature) {
		return routes
	}
	// Sandbox tidak pernah menggantikan produk asli: isinya tidak terkirim.
	if alt == ProviderAidiPay && s.AidiPayPPOB().Sandbox() {
		return routes
	}
	if alt == ProviderAidiPay && !strings.HasPrefix(sku, aidipaySKU) {
		sku = aidipaySKU + sku
	}
	b, ada := s.produkSKU(ctx, alt, sku)
	switch {
	case !ada:
		s.Log.Warn("[CADANGAN] SKU cadangan tidak ada di daftar produk", "sku", p.BuyerSKUCode, "cadangan", sku)
	case bedaOperator(p, b):
		s.Log.Warn("[CADANGAN] cadangan milik operator lain, tidak dipakai", "sku", p.BuyerSKUCode, "cadangan", sku)
	case !Sellable(b) || (b.ProductType != SyncPrepaid && b.ProductType != SyncGameFeature):
		s.Log.Warn("[CADANGAN] produk cadangan sedang tidak aktif", "cadangan", sku)
	case float64(b.Price)*float64(max(qty, 1)) > selling:
		s.Log.Warn("[CADANGAN] modal cadangan melebihi harga jual, tidak dipakai", "cadangan", sku, "modal", b.Price)
	case s.providerSiap(alt):
		routes = append(routes, rute{alt, b.BuyerSKUCode, b.ProductType, b.Price})
	}
	if len(routes) < 2 {
		return routes
	}
	// Provider utama kategorinya lebih dulu, kecuali produknya punya prioritas.
	_, off := s.menuProvider(ctx)
	pil, _ := s.pilihan(ctx, jenisProduk(p), off)
	utamaKategori := func(name string) int {
		if name == pil.Utama {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(routes, func(a, b rute) int {
		if want := p.PriorityProvider; want == a.Provider || want == b.Provider {
			if want == a.Provider {
				return -1
			}
			return 1
		}
		return utamaKategori(a.Provider) - utamaKategori(b.Provider)
	})
	return routes
}

// pilihRute menentukan provider pesanan baru dan harga modalnya. Bila saldo
// VIP tidak cukup dan cadangannya AidiPay, AidiPay yang dipakai.
func (s *Service) pilihRute(ctx context.Context, q *Quote) error {
	if q.Bill != nil {
		return nil
	}
	routes := s.ruteProduk(ctx, q.Product, q.Quantity, q.Selling)
	if len(routes) == 0 {
		return bad("Produk sedang tidak tersedia")
	}
	r := routes[0]
	if len(routes) > 1 && r.Provider == providerVIP && routes[1].Provider == ProviderAidiPay &&
		s.cekSaldo(ctx, s.DB, float64(r.Price)*float64(q.Quantity)) != nil {
		r = routes[1]
	}
	q.Rute = &r
	q.Purchase = float64(r.Price) * float64(q.Quantity)
	return nil
}

// provider pesanan dari Quote.
func (q Quote) provider() string {
	if q.Rute != nil {
		return q.Rute.Provider
	}
	if q.Product.Provider == ProviderAidiPay {
		return ProviderAidiPay
	}
	return providerVIP
}

func namaProvider(p string) string {
	if p == ProviderAidiPay {
		return "AidiPay"
	}
	return "VIPayment"
}

// tandaiRagu mencatat bahwa hasil sebuah kiriman tidak diketahui, sehingga
// pesanan ini tidak pernah dialihkan ke provider lain.
func (s *Service) tandaiRagu(ctx context.Context, id int64) error {
	_, err := s.Transactions().Where("id", id).WhereNull("provider_fallback").
		Update(ctx, map[string]any{"provider_fallback": fallbackUnsure})
	return err
}

// providerDari adalah provider pesanan; data lama ("digiflazz" atau kosong)
// dikirim lewat VIP.
func providerDari(t models.Transaction) string {
	if t.Provider == ProviderAidiPay {
		return ProviderAidiPay
	}
	return providerVIP
}

// pindahCadangan mengalihkan pesanan ke provider lain setelah provider dari
// pasti menolaknya, paling banyak sekali per pesanan. final berarti provider
// sudah memberi status akhir gagal, jadi kiriman yang tadinya ragu sudah
// terjawab. true juga bila pesanan ternyata sudah dialihkan proses lain,
// sehingga kabar ini tidak boleh mengubahnya. false: tidak ada cadangan,
// pemanggil melanjutkan seperti biasa.
func (s *Service) pindahCadangan(ctx context.Context, id int64, dari, alasan string, final bool) (bool, error) {
	t, err := s.Load(ctx, id)
	if err != nil {
		return false, err
	}
	if providerDari(t) != dari {
		return true, nil
	}
	used := deref(t.ProviderFallback)
	if t.PaymentStatus != "settlement" || Done(t.DigiflazzStatus) || t.ProductID == nil ||
		(used != "" && !(final && used == fallbackUnsure)) {
		return false, nil
	}
	p, err := database.For[models.Product](s.DB).Find(ctx, *t.ProductID)
	if database.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	routes := s.ruteProduk(ctx, p, t.Quantity, t.SellingPrice)
	i := slices.IndexFunc(routes, func(r rute) bool { return r.Provider != dari })
	if i < 0 {
		return false, nil
	}
	r := routes[i]
	if t.SaldoDebitedAt != nil {
		if err := s.refundSaldo(ctx, t); err != nil {
			return false, err
		}
	}
	n, err := s.Transactions().Where("id", id).Where("provider", t.Provider).
		WhereRaw("provider_fallback IS NULL OR provider_fallback = ?", fallbackUnsure).
		Update(ctx, s.nilaiPindah(t, r, "Dialihkan ke provider cadangan"))
	if err != nil {
		return false, err
	}
	if n == 0 {
		now, err := s.Load(ctx, id)
		return err == nil && providerDari(now) != dari, err
	}
	s.Log.Warn("[CADANGAN] pesanan dialihkan", "order", t.OrderID, "dari", t.Provider, "ke", r.Provider, "alasan", samarkan(t, alasan))
	s.Dispatch(ctx, id, time.Second)
	s.PublishID(ctx, id)
	return true, nil
}

// nilaiPindah adalah perubahan kolom saat pesanan dipindah ke provider rute r.
// Kiriman lama dilupakan supaya kabarnya tidak mengubah kiriman baru, kecuali
// ref AidiPay: ref yang hasilnya belum pasti dipakai lagi (transaksi yang
// sama), dan riwayatnya disimpan supaya sukses yang terlambat tetap dikenali.
func (s *Service) nilaiPindah(t models.Transaction, r rute, pesan string) map[string]any {
	modal := float64(r.Price) * float64(max(t.Quantity, 1))
	vals := map[string]any{
		"provider": r.Provider, "provider_name": namaProvider(r.Provider), "buyer_sku_code": r.SKU,
		"product_type": r.ProductType, "purchase_price": modal, "profit": math.Round(t.SellingPrice - modal - t.Fee),
		"provider_fallback": providerDari(t), "provider_trx_id": nil, "digiflazz_request": nil, "digiflazz_sent_at": nil,
		"saldo_hold_until": nil, "last_error_code": nil, "retry_count": 0, "digiflazz_status": "pending",
		"next_retry_at":  s.Now().UTC().Add(SafetyRetry),
		"status_message": pesan,
	}
	if a := apState(t); a.Attempt > 0 || len(a.Refs) > 0 {
		raw, _ := json.Marshal(apRequest{Attempt: a.Attempt, ExternalID: a.ExternalID, Refs: a.Refs})
		vals["digiflazz_request"] = string(raw)
	}
	return vals
}
