package toko

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// Ganti provider secara manual (detail transaksi web dan aplikasi admin):
// pesanan yang gagal dikirim ulang lewat pasangannya di provider lain.
// Pesanan yang sedang dikirim, sudah diterima provider, berhasil atau sudah
// direfund tidak pernah dipindah. Kalau belum pasti provider lama menolak,
// admin harus menegaskan bahwa sudah mengeceknya.

// Alihan adalah pilihan ganti provider untuk satu pesanan.
type Alihan struct {
	Tujuan string // nama provider tujuan; kosong kalau tidak bisa dipindah
	Ingat  string // peringatan yang harus ditegaskan admin
	Halang string // untuk pesanan gagal: kenapa tidak bisa dipindah
	rute   rute
}

// gagalPasti: provider lama pasti tidak menyelesaikan pesanan ini.
func gagalPasti(t models.Transaction) (ok bool, ingat string) {
	lama := namaProvider(providerDari(t))
	code := deref(t.LastErrorCode)
	switch {
	case t.DigiflazzStatus == "failed" || t.DigiflazzStatus == "Gagal":
		return true, "Pesanan ini ditandai gagal. Pastikan uang pembeli belum dikembalikan dan pesanan tidak masuk di " + lama + "."
	case code == CodeVIPCheck && deref(t.StatusMessage) == msgSending, code == CodeVIPPending, code == "":
		return false, ""
	case code == CodeVIPCheck:
		return true, "Jawaban " + lama + " belum diketahui. Cek riwayat " + lama + " dulu: kalau pesanan sudah masuk, pembeli akan terisi dua kali."
	case !slices.Contains(editableCodes, code):
		return false, ""
	// Kode "belum dikirim" tidak menjawab kiriman sebelumnya yang tak terjawab.
	case deref(t.ProviderFallback) == fallbackUnsure && code != codeAPFailed && code != "VIP_ERR" && code != "VIP_FAILED":
		return true, "Ada kiriman ke " + lama + " yang hasilnya tidak diketahui. Cek riwayat " + lama + " dulu supaya pembeli tidak terisi dua kali."
	}
	return true, ""
}

// PilihanAlihan memeriksa apakah pesanan bisa dipindah ke provider lain.
// Kosong seluruhnya berarti pesanannya tidak sedang gagal.
func (s *Service) PilihanAlihan(ctx context.Context, t models.Transaction) Alihan {
	if t.PaymentStatus != "settlement" || sukses(t) || t.RefundedAt != nil || t.DigiflazzStatus == "cancelled" {
		return Alihan{}
	}
	ok, ingat := gagalPasti(t)
	if !ok {
		return Alihan{}
	}
	if t.PartialRemain != nil && *t.PartialRemain < max(t.Quantity, 1) {
		return Alihan{Halang: "Pesanan sudah terisi sebagian."}
	}
	r, halang := s.ruteLain(ctx, t)
	if halang != "" {
		return Alihan{Halang: halang}
	}
	return Alihan{Tujuan: namaProvider(r.Provider), Ingat: ingat, rute: r}
}

// ruteLain adalah cara mengirim pesanan lewat provider selain yang sekarang,
// atau alasan kenapa tidak ada.
func (s *Service) ruteLain(ctx context.Context, t models.Transaction) (rute, string) {
	const tanpa = "Produk ini belum punya pasangan di provider lain. Isi \"Provider cadangan\" dan \"SKU cadangan\" di produknya."
	if strings.EqualFold(deref(t.ProductType), SyncPostpaid) {
		return rute{}, "Tagihan pascabayar tidak bisa dipindah provider."
	}
	if t.ProductID == nil {
		return rute{}, tanpa
	}
	p, err := database.For[models.Product](s.DB).Find(ctx, *t.ProductID)
	if err != nil {
		return rute{}, "Produk pesanan ini sudah tidak ada."
	}
	asal := providerVIP
	if p.Provider == ProviderAidiPay {
		asal = ProviderAidiPay
	}
	tujuan := providerVIP
	if providerDari(t) == providerVIP {
		tujuan = ProviderAidiPay
	}
	sku := p.BuyerSKUCode
	if tujuan != asal {
		sku = strings.TrimSpace(deref(p.AltSKUCode))
		if sku == "" || strings.ToLower(strings.TrimSpace(deref(p.AltProvider))) != tujuan {
			return rute{}, tanpa
		}
		if tujuan == ProviderAidiPay && s.AidiPayPPOB().Sandbox() {
			return rute{}, "AidiPay masih sandbox, isinya tidak benar-benar terkirim."
		}
		if tujuan == ProviderAidiPay && !strings.HasPrefix(sku, aidipaySKU) {
			sku = aidipaySKU + sku
		}
	}
	nama := namaProvider(tujuan)
	b, err := database.For[models.Product](s.DB).Where("buyer_sku_code", sku).Where("provider", tujuan).First(ctx)
	switch {
	case err != nil:
		return rute{}, "SKU " + sku + " di " + nama + " tidak ada di daftar produk."
	case !Sellable(b) || (b.ProductType != SyncPrepaid && b.ProductType != SyncGameFeature):
		return rute{}, "Produk pasangannya di " + nama + " sedang tidak aktif."
	case float64(b.Price)*float64(max(t.Quantity, 1)) > t.SellingPrice:
		return rute{}, fmt.Sprintf("Modal di %s (Rp%.0f) lebih mahal dari yang dibayar pembeli (Rp%.0f).",
			nama, float64(b.Price)*float64(max(t.Quantity, 1)), t.SellingPrice)
	case !s.providerSiap(tujuan):
		return rute{}, nama + " belum dikonfigurasi."
	}
	if _, off := s.menuProvider(ctx); off[tujuan] {
		return rute{}, nama + " sedang dimatikan di menu Provider."
	}
	return rute{tujuan, b.BuyerSKUCode, b.ProductType, b.Price}, ""
}

// GantiProvider memindah pesanan gagal ke provider lain lalu mengirimnya.
// yakin berarti admin sudah menegaskan peringatannya. Kabar dari provider
// lama yang datang belakangan tidak mengubah pesanan lagi.
func (s *Service) GantiProvider(ctx context.Context, id int64, yakin bool) (before, after models.Transaction, err error) {
	before, after, err = s.gantiProvider(ctx, id, yakin)
	if err != nil {
		return before, after, err
	}
	s.Dispatch(ctx, id, 0)
	s.Publish(after)
	return before, after, nil
}

func (s *Service) gantiProvider(ctx context.Context, id int64, yakin bool) (before, after models.Transaction, err error) {
	if !s.claim(ctx, id) {
		return before, after, ErrBusy
	}
	defer s.release(id)
	if before, err = s.Load(ctx, id); err != nil {
		return before, after, err
	}
	a := s.PilihanAlihan(ctx, before)
	switch {
	case a.Halang != "":
		return before, after, conflict(a.Halang)
	case a.Tujuan == "":
		return before, after, conflict("Pesanan ini tidak sedang gagal, jadi tidak bisa dipindah provider")
	case a.Ingat != "" && !yakin:
		return before, after, conflict(a.Ingat)
	}
	if before.SaldoDebitedAt != nil {
		if err := s.refundSaldo(ctx, before); err != nil {
			return before, after, err
		}
	}
	// Bersyarat: kabar sukses atau pengalihan otomatis yang masuk di antara
	// pemeriksaan dan perubahan ini tidak boleh tertimpa.
	vals := s.nilaiPindah(before, a.rute, "Dialihkan admin ke "+a.Tujuan)
	q := s.Transactions().Where("id", id).Where("provider", before.Provider).
		Where("digiflazz_status", before.DigiflazzStatus)
	if before.LastErrorCode != nil {
		q = q.Where("last_error_code", *before.LastErrorCode)
	}
	n, err := q.Update(ctx, vals)
	if err != nil {
		return before, after, err
	}
	if n == 0 {
		return before, after, conflict("Status pesanan baru saja berubah, muat ulang halamannya")
	}
	s.Log.Warn("[CADANGAN] pesanan dipindah admin", "order", before.OrderID, "dari", providerDari(before), "ke", a.rute.Provider)
	after, err = s.Load(ctx, id)
	return before, after, err
}
