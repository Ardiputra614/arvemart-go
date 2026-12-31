package toko

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// Perbaikan data pesanan (User ID, Server/Zone ID, nomor HP) lalu proses
// ulang. Uang asli dipertaruhkan, jadi aturannya: pesanan hanya dikirim lagi
// bila provider pasti belum menerima atau pasti tidak menyelesaikannya.

// editableCodes adalah last_error_code yang memastikan hal itu. VIP_FAILED:
// order ditolak; VIP_ERR: VIP menjawab gagal; VIP_ERROR, INSUFF, NOPROF dan
// CUTOFF: belum dikirim; 54 dan 02: kode gagal dari data lama.
// AP_FAILED: AidiPay menolak atau menjawab gagal.
var editableCodes = []string{"VIP_FAILED", "VIP_ERR", "VIP_ERROR", "INSUFF", "NOPROF", "CUTOFF", codeAPFailed, "54", "02"}

func conflict(msg string) error { return &CheckoutError{Status: http.StatusConflict, Message: msg} }

// ErrBusy: pesanan sedang dipegang proses lain.
var ErrBusy = conflict("Pesanan sedang diproses, coba lagi sebentar lagi")

// EditBlock menjelaskan kenapa data tujuan pesanan tidak boleh diubah lalu
// diproses ulang. Teks kosong berarti boleh.
func EditBlock(t models.Transaction) string {
	code := deref(t.LastErrorCode)
	switch {
	case t.PaymentStatus != "settlement":
		return "Transaksi belum dibayar"
	case t.DigiflazzStatus == "success" || t.DigiflazzStatus == "Sukses":
		return "Transaksi sudah berhasil"
	case t.RefundedAt != nil:
		return "Dana pesanan ini sudah dikembalikan"
	case t.DigiflazzStatus == "cancelled":
		return "Transaksi sudah dibatalkan"
	case code == CodeVIPCheck:
		return "Jawaban VIP-Reseller belum diketahui. Cek riwayat di VIP-Reseller dulu."
	case code == CodeVIPPending:
		return "Pesanan sudah diterima VIP-Reseller, tunggu hasilnya"
	case code == "":
		return "Pesanan sedang diproses, tunggu hasilnya"
	case !slices.Contains(editableCodes, code):
		return "Kode " + code + " tidak bisa diproses ulang"
	// Status gagal pada pesanan VIP hanya berasal dari perubahan tangan
	// (mungkin uang pembeli sudah dikembalikan).
	case (t.DigiflazzStatus == "failed" || t.DigiflazzStatus == "Gagal") && code != "54" && code != "02":
		return "Transaksi sudah ditandai gagal"
	case t.PartialRemain != nil && *t.PartialRemain < max(t.Quantity, 1):
		return "Pesanan sudah terisi sebagian"
	case t.Provider == ProviderAidiPay && code != codeAPFailed && deref(t.ProviderFallback) == fallbackUnsure:
		return "Jawaban AidiPay sebelumnya belum diketahui. Cek riwayat di AidiPay dulu."
	// Harga pascabayar adalah tagihan milik nomor yang dicek saat checkout.
	case strings.EqualFold(deref(t.ProductType), "postpaid"):
		return "Tagihan pascabayar terikat ke nomor ini. Kalau nomornya salah, kembalikan uang pembeli dan buat pesanan baru."
	}
	return ""
}

// RetryWithNumber mengganti data tujuan lalu memproses ulang pesanan. Boleh
// atau tidaknya diperiksa ulang sambil memegang transaksi, jadi ketukan ganda
// atau job yang sedang berjalan tidak membuat pesanan terkirim dua kali. Saldo
// yang sudah dikembalikan dipotong lagi oleh ProcessTopup.
func (s *Service) RetryWithNumber(ctx context.Context, t models.Transaction, customerNo string) (models.Transaction, error) {
	// Kode produk hanya dikenal provider pesanannya, jadi provider tidak
	// pernah diganti di sini.
	fresh, err := s.replaceNumber(ctx, t.ID, strings.TrimSpace(customerNo))
	if err != nil {
		return fresh, err
	}
	s.Dispatch(ctx, t.ID, 0)
	s.Publish(fresh)
	return fresh, nil
}

func (s *Service) replaceNumber(ctx context.Context, id int64, customerNo string) (models.Transaction, error) {
	if !s.claim(ctx, id) {
		return models.Transaction{}, ErrBusy
	}
	defer s.release(id)
	t, err := s.Load(ctx, id)
	if err != nil {
		return t, err
	}
	if why := EditBlock(t); why != "" {
		return t, conflict(why)
	}
	if customerNo == "" {
		return t, bad("Masukkan data tujuan")
	}
	if t.ProductID != nil {
		if p, err := database.For[models.Product](s.DB).Find(ctx, *t.ProductID); err == nil {
			if err := cekNomorSeluler(p, customerNo); err != nil {
				return t, err
			}
		}
	}
	// next_retry_at adalah cadangan bila job antrean hilang saat restart.
	// provider_trx_id lama dikosongkan supaya callback percobaan sebelumnya
	// tidak mengubah percobaan baru.
	if err := s.set(ctx, id, map[string]any{
		"customer_no": customerNo, "provider_trx_id": nil, "provider": providerDari(t),
		"digiflazz_status": "processing", "retry_count": 0, "next_retry_at": s.Now().UTC().Add(SafetyRetry),
		"last_error_code": nil, "status_message": "Data diperbarui, memproses ulang...",
	}); err != nil {
		return t, err
	}
	return s.Load(ctx, id)
}

// ForceRetry memproses ulang transaksi yang masih aktif tanpa mengubah
// datanya (tombol admin). Pesanan yang sudah diterima VIP tidak dikirim lagi;
// statusnya ditanyakan ke VIP. Pesanan VIP_CHECK dikirim ulang karena admin
// sudah mengecek riwayat VIP. Mengembalikan false jika transaksi sudah tidak
// aktif.
func (s *Service) ForceRetry(ctx context.Context, id int64) (models.Transaction, bool, error) {
	t, ok, err := s.scheduleRetry(ctx, id)
	if err != nil || !ok {
		return t, ok, err
	}
	if deref(t.LastErrorCode) == CodeVIPPending {
		return t, false, s.askProvider(ctx, t)
	}
	s.Dispatch(ctx, id, 0)
	return t, true, nil
}

func (s *Service) scheduleRetry(ctx context.Context, id int64) (models.Transaction, bool, error) {
	if !s.claim(ctx, id) {
		return models.Transaction{}, false, ErrBusy
	}
	defer s.release(id)
	t, err := s.Load(ctx, id)
	if err != nil {
		return t, false, err
	}
	if t.DigiflazzStatus != "pending" && t.DigiflazzStatus != "processing" {
		return t, false, nil
	}
	code := deref(t.LastErrorCode)
	switch {
	case code == CodeVIPPending:
		return t, true, nil
	case code == CodeVIPCheck && deref(t.StatusMessage) == msgSending:
		return t, false, conflict("Pesanan masih dikirim ke VIP-Reseller, tunggu beberapa menit")
	}
	vals := map[string]any{"next_retry_at": s.Now().UTC()}
	if code == CodeVIPCheck {
		vals["last_error_code"] = nil
	}
	if err := s.set(ctx, id, vals); err != nil {
		return t, false, err
	}
	return t, true, nil
}

// askProvider mengambil status pesanan yang sudah diterima VIP dan
// menerapkannya. Selalu mengembalikan pesan untuk admin, karena tidak ada
// yang dikirim ulang.
func (s *Service) askProvider(ctx context.Context, t models.Transaction) error {
	const kept = "Pesanan sudah diterima VIP-Reseller, jadi tidak dikirim ulang. "
	if t.Provider == ProviderAidiPay {
		st, err := s.checkAidiPay(ctx, t)
		if err != nil {
			return conflict("Pesanan sudah diterima AidiPay, statusnya belum bisa diambil.")
		}
		return conflict("Pesanan sudah diterima AidiPay. Status sekarang: " + st + ".")
	}
	client := s.VIP()
	if t.ProviderTrxID == nil || !client.Configured() {
		return conflict(kept + "Tunggu hasilnya.")
	}
	res, err := client.Status(ctx, deref(t.ProductType), deref(t.ProviderTrxID))
	if err != nil || !res.Result || res.Order().Status == "" {
		return conflict(kept + "Statusnya belum bisa diambil, coba lagi nanti.")
	}
	d := res.Order()
	if err := s.ApplyProviderStatus(ctx, t, d); err != nil {
		return err
	}
	return conflict(kept + "Status di VIP sekarang: " + d.Status + ".")
}
