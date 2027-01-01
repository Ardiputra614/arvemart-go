package toko

import (
	"context"
	"time"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// Kuota voucher dipakai sejak pesanan dibuat dan dikembalikan bila pesanan
// tidak pernah dibayar. Pengembaliannya menunggu batas bayar lewat, bukan
// sekadar status "expired": halaman pesanan bisa ditutup lebih awal sementara
// tagihan di gateway masih bisa dibayar, jadi mengembalikan kuota saat itu
// membuat satu kuota bisa dipakai banyak pesanan.

const (
	// kuotaTenggang memberi waktu notifikasi pembayaran yang terlambat.
	kuotaTenggang = time.Hour
	// kuotaTanpaBatas: umur pesanan yang gateway-nya tidak memberi batas
	// bayar sebelum dianggap tidak akan dibayar.
	kuotaTanpaBatas = 48 * time.Hour
)

const batasBayarSQL = "COALESCE(aidipay_expiry, tripay_expiry, midtrans_expiry, ipaymu_expiry)"

// RapikanKuotaVoucher (jadwal) mengembalikan kuota voucher pesanan yang tidak
// dibayar, dan menghitungnya lagi bila pesanan itu ternyata dibayar.
func (s *Service) RapikanKuotaVoucher(ctx context.Context) error {
	now := s.Now().UTC()
	closed := []any{"expired", "failed", "cancel", "deny"}
	args := append([]any{now.Add(-kuotaTenggang)}, closed...)
	args = append(args, now.Add(-kuotaTanpaBatas))
	args = append(args, closed...)
	unpaid, err := s.Transactions().Where("voucher_held", true).WhereNull("paid_at").
		WhereRaw("("+batasBayarSQL+" < ? AND payment_status IN (?, ?, ?, ?)) OR ("+
			batasBayarSQL+" IS NULL AND created_at < ? AND payment_status IN (?, ?, ?, ?, 'pending'))", args...).
		OrderBy("id").Limit(200).Get(ctx)
	if err != nil {
		return err
	}
	for _, t := range unpaid {
		if err := s.lepasKuota(ctx, t); err != nil {
			return err
		}
	}
	paid, err := s.Transactions().Where("voucher_held", false).Where("payment_status", "settlement").
		OrderBy("id").Limit(200).Get(ctx)
	if err != nil {
		return err
	}
	for _, t := range paid {
		if err := s.hitungLagiKuota(ctx, t); err != nil {
			return err
		}
	}
	return nil
}

// lepasKuota mengembalikan kuota satu pesanan. Tandanya diubah di klausa
// WHERE, jadi satu pesanan tidak pernah dikembalikan dua kali.
func (s *Service) lepasKuota(ctx context.Context, t models.Transaction) error {
	return s.DB.Transaction(ctx, func(tx *database.DB) error {
		res, err := tx.Exec(ctx, "UPDATE transactions SET voucher_held = ? WHERE id = ? AND voucher_held = ? AND paid_at IS NULL AND payment_status <> 'settlement'",
			false, t.ID, true)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		_, err = tx.Exec(ctx, "UPDATE vouchers SET used_count = used_count - 1 WHERE code = ? AND used_count > 0", deref(t.VoucherCode))
		return err
	})
}

// hitungLagiKuota memakai lagi kuota pesanan yang dibayar setelah kuotanya
// dikembalikan. Pesanannya tetap diproses dengan potongan, karena uangnya
// sudah dibayar; angka pemakaian tidak pernah melewati kuota.
func (s *Service) hitungLagiKuota(ctx context.Context, t models.Transaction) error {
	return s.DB.Transaction(ctx, func(tx *database.DB) error {
		res, err := tx.Exec(ctx, "UPDATE transactions SET voucher_held = ? WHERE id = ? AND voucher_held = ?", true, t.ID, false)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		res, err = tx.Exec(ctx, "UPDATE vouchers SET used_count = used_count + 1 WHERE code = ? AND (max_uses <= 0 OR used_count < max_uses)", deref(t.VoucherCode))
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			s.Log.Warn("voucher: pesanan dibayar terlambat, kuotanya sudah habis dipakai pesanan lain",
				"order", t.OrderID, "voucher", deref(t.VoucherCode))
		}
		return nil
	})
}
