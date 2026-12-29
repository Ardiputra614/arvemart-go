package toko

import (
	"context"
	"time"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// Saldo VIP ditahan sejak pesanan dibuat, supaya dua pembeli tidak membayar
// untuk saldo yang hanya cukup buat satu. Tahanan tidak disimpan sebagai
// angka tersendiri: dihitung dari transaksi yang saldo_hold_until-nya terisi,
// jadi lepas sendiri saat pembayaran kedaluwarsa, batal atau gagal, dan
// berubah menjadi potongan sungguhan saat diproses (lihat debitSaldo).

const (
	// holdGrace memberi waktu notifikasi pembayaran yang sedikit terlambat.
	holdGrace = 15 * time.Minute
	// holdDefault dipakai bila gateway tidak memberi batas bayar.
	holdDefault = 24 * time.Hour
	// holdPaid: pesanan lunas yang belum bisa diproses (misalnya saldo
	// kurang) ditahan paling lama selama ini sejak dibuat.
	holdPaid = 72 * time.Hour
)

// pesanSaldoKurang sengaja tidak menyebut saldo toko ke pembeli.
const pesanSaldoKurang = "Stok nominal ini sedang habis. Pilih nominal yang lebih kecil atau coba lagi nanti."

// SaldoDitahan adalah jumlah harga modal pesanan yang belum dipotong dari
// saldo VIP: menunggu pembayaran, atau sudah lunas tapi belum dikirim.
func (s *Service) SaldoDitahan(ctx context.Context, db *database.DB) (float64, error) {
	now := s.Now().UTC()
	base := func() *database.Query[models.Transaction] {
		return database.For[models.Transaction](db).WhereNull("saldo_debited_at").WhereNotNull("saldo_hold_until")
	}
	menunggu, err := base().Where("payment_status", "pending").Where("saldo_hold_until", ">", now).Sum(ctx, "purchase_price")
	if err != nil {
		return 0, err
	}
	lunas, err := base().Where("payment_status", "settlement").WhereIn("digiflazz_status", "pending", "processing").
		Where("created_at", ">", now.Add(-holdPaid)).Sum(ctx, "purchase_price")
	return menunggu + lunas, err
}

// cekSaldo menolak pesanan yang harga modalnya melebihi saldo VIP dikurangi
// yang sudah ditahan. Toko tanpa profil aplikasi dibiarkan (debitSaldo yang
// melaporkannya).
func (s *Service) cekSaldo(ctx context.Context, db *database.DB, butuh float64) error {
	p, err := database.For[models.ProfilAplikasi](db).OrderBy("id").First(ctx)
	if database.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	ditahan, err := s.SaldoDitahan(ctx, db)
	if err != nil {
		return err
	}
	if p.SaldoVip-ditahan >= butuh {
		return nil
	}
	s.Log.Warn("[CHECKOUT] pesanan ditolak: saldo VIP tidak cukup", "saldo_vip", p.SaldoVip, "ditahan", ditahan, "dibutuhkan", butuh)
	return bad(pesanSaldoKurang)
}

// simpanDenganTahanan menyimpan transaksi baru sambil menahan harga modalnya.
// Baris profil dikunci dulu (update tanpa perubahan), jadi pesanan yang datang
// bersamaan antre dan melihat tahanan satu sama lain.
func (s *Service) simpanDenganTahanan(ctx context.Context, t *models.Transaction, until time.Time) error {
	// Pesanan AidiPay memakai saldo di AidiPay, bukan saldo VIP.
	if t.Provider == ProviderAidiPay {
		return database.For[models.Transaction](s.DB).Create(ctx, t)
	}
	u := until.UTC()
	t.SaldoHoldUntil = &u
	return s.DB.Transaction(ctx, func(tx *database.DB) error {
		if _, err := tx.Exec(ctx, "UPDATE profil_aplikasis SET saldo_vip = saldo_vip"); err != nil {
			return err
		}
		if err := s.cekSaldo(ctx, tx, t.PurchasePrice); err != nil {
			return err
		}
		return database.For[models.Transaction](tx).Create(ctx, t)
	})
}

// batasTahan adalah akhir tahanan pesanan yang menunggu pembayaran.
func (s *Service) batasTahan(t models.Transaction) time.Time {
	for _, e := range []*time.Time{t.AidiPayExpiry, t.TripayExpiry, t.MidtransExpiry, t.IpaymuExpiry} {
		if e != nil {
			return e.Add(holdGrace)
		}
	}
	return s.Now().Add(holdDefault)
}
