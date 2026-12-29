package toko

import (
	"context"
	"encoding/json"

	"github.com/Ardiputra614/arves-go/packages/payment"

	"arvemart-go/app/models"
)

// Ubah status oleh admin. Status pembayaran tidak pernah diketik: hanya bisa
// dicek ulang ke gateway. Status pesanan boleh ditetapkan Berhasil atau Gagal
// hanya untuk pesanan lunas yang masih tertahan.

// ManualBlock menjelaskan kenapa status pesanan tidak boleh ditetapkan
// manual. Teks kosong berarti boleh.
func ManualBlock(t models.Transaction) string {
	switch {
	case t.PaymentStatus != "settlement":
		return "Pesanan belum lunas. Pakai Cek ulang pembayaran."
	case Done(t.DigiflazzStatus):
		return "Status pesanan sudah final"
	case deref(t.LastErrorCode) == CodeVIPCheck && deref(t.StatusMessage) == msgSending:
		return "Pesanan masih dikirim ke VIP-Reseller, tunggu beberapa menit"
	}
	return ""
}

// SetOrderStatus menetapkan pesanan tertahan sebagai berhasil atau gagal.
// Gagal tidak mengembalikan uang pembeli; saldo VIP yang tercatat dipotong
// dikembalikan (sinkron saldo untuk angka asli).
func (s *Service) SetOrderStatus(ctx context.Context, id int64, success bool, serial string) (before, after models.Transaction, err error) {
	if !s.claim(ctx, id) {
		return before, after, ErrBusy
	}
	defer s.release(id)
	if before, err = s.Load(ctx, id); err != nil {
		return before, after, err
	}
	if why := ManualBlock(before); why != "" {
		return before, after, conflict(why)
	}
	vals := map[string]any{
		"digiflazz_status": "success", "status_message": "Pesanan berhasil",
		"retry_count": 0, "last_error_code": nil, "next_retry_at": nil, "saldo_hold_until": nil,
	}
	if serial != "" {
		vals["serial_number"] = serial
	}
	if !success {
		vals = map[string]any{
			"digiflazz_status": "failed", "status_message": "Pesanan gagal. Hubungi admin untuk pengembalian dana.",
			"next_retry_at": nil, "saldo_hold_until": nil,
		}
		if before.SaldoDebitedAt != nil {
			if err := s.refundSaldo(ctx, before); err != nil {
				return before, after, err
			}
		}
	}
	if err = s.set(ctx, id, vals); err != nil {
		return before, after, err
	}
	if after, err = s.Load(ctx, id); err != nil {
		return before, after, err
	}
	if success {
		s.notifySuccess(after, deref(after.SerialNumber))
	}
	s.Publish(after)
	return before, after, nil
}

// RefundBlock menjelaskan kenapa pesanan tidak boleh ditandai sudah
// direfund. Teks kosong berarti boleh.
func RefundBlock(t models.Transaction) string {
	switch {
	case t.PaymentStatus != "settlement" && t.PaymentStatus != "success":
		return "Pesanan belum dibayar"
	case t.RefundedAt != nil:
		return "Pesanan sudah ditandai direfund"
	case t.DigiflazzStatus != "failed" && t.DigiflazzStatus != "Gagal":
		return "Tandai pesanan sebagai Gagal dulu"
	}
	return ""
}

// MarkRefunded mencatat bahwa admin sudah mengembalikan uang pembeli pesanan
// gagal. Hanya menandai: tidak ada uang yang dikirim. Pesanannya keluar dari
// Perlu aksi dan tidak bisa diproses ulang.
func (s *Service) MarkRefunded(ctx context.Context, id int64) (models.Transaction, error) {
	var t models.Transaction
	if !s.claim(ctx, id) {
		return t, ErrBusy
	}
	defer s.release(id)
	t, err := s.Load(ctx, id)
	if err != nil {
		return t, err
	}
	if why := RefundBlock(t); why != "" {
		return t, conflict(why)
	}
	if err := s.set(ctx, id, map[string]any{
		"refunded_at": s.Now().UTC(), "next_retry_at": nil,
		"status_message": "Pesanan gagal. Dana sudah dikembalikan.",
	}); err != nil {
		return t, err
	}
	if t, err = s.Load(ctx, id); err != nil {
		return t, err
	}
	s.Publish(t)
	return t, nil
}

// RecheckPayment menanyakan status pembayaran ke gateway yang membuat tagihan
// lalu menerapkannya; pesanan yang ternyata lunas langsung diproses.
// ipaymuTrx hanya untuk iPaymu yang callback-nya tidak pernah datang: nomor
// transaksi dari dashboard iPaymu, tetap dicocokkan dengan pesanan.
func (s *Service) RecheckPayment(ctx context.Context, t models.Transaction, ipaymuTrx string) (string, error) {
	switch {
	case t.PaymentStatus == "settlement":
		return "settlement", nil
	case t.PaymentType != nil && *t.PaymentType == "cash":
		return "", bad("Pesanan tunai tidak lewat gateway")
	case IsAidiPay(t):
		return s.AidiPayVerify(ctx, t)
	case IsTripay(t):
		return s.TripayVerify(ctx, t)
	case IsMidtrans(t):
		return s.MidtransVerify(ctx, t)
	}
	if ipaymuTrx == "" {
		ipaymuTrx = deref(t.IpaymuReference)
	}
	if ipaymuTrx == "" {
		return "", bad("Isi nomor transaksi dari dashboard iPaymu")
	}
	st, err := s.IPaymu().Status(ctx, payment.Ref{ID: ipaymuTrx})
	if err != nil {
		s.Log.Warn("cek ulang iPaymu gagal", "order", t.OrderID, "error", err)
		return "", &CheckoutError{Status: 502, Message: "iPaymu belum bisa dicek, periksa nomor transaksinya lalu coba lagi"}
	}
	if !IPaymuOwns(t, st) {
		return "", bad("Transaksi iPaymu itu bukan milik pesanan ini")
	}
	status := IPaymuStatus(st)
	if status == "settlement" && !IPaymuCukup(t, st) {
		return "", bad("Nominal yang dibayar di iPaymu kurang dari tagihan")
	}
	raw, _ := json.Marshal(map[string]any{"verified_status": st.State, "verified_status_desc": st.Detail, "transactionId": ipaymuTrx})
	vals := map[string]any{"payment_status": status, "ipaymu_response": string(raw), "ipaymu_reference": ipaymuTrx}
	return s.applyStatus(ctx, t, status, vals, ipaymuTrx)
}
