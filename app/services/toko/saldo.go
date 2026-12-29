package toko

import (
	"context"
	"errors"
	"strconv"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/vip"
)

// ErrNoProfil berarti tabel profil_aplikasis masih kosong.
var ErrNoProfil = errors.New("profil_aplikasis kosong. Buat profil aplikasi dulu.")

// Saldo adalah hasil sinkron saldo dari akun VIP Reseller.
type Saldo struct {
	Balance  float64 `json:"balance"`
	FullName any     `json:"full_name"`
	Level    any     `json:"level"`
}

// SyncSaldo mengambil saldo akun VIP lalu menyimpannya ke kolom
// profil_aplikasis.saldo_vip (vipOnly) atau saldo. Dipakai admin di
// /api/admin/saldo/sync-vip dan /api/admin/saldo/sync.
func (s *Service) SyncSaldo(ctx context.Context, vipOnly bool) (Saldo, error) {
	out, err := s.ambilSaldo(ctx)
	if err != nil {
		return Saldo{}, err
	}
	p, err := database.For[models.ProfilAplikasi](s.DB).OrderBy("id").First(ctx)
	if database.IsNotFound(err) {
		return out, ErrNoProfil
	}
	if err != nil {
		return out, err
	}
	if vipOnly {
		return out, s.tulisSaldoVIP(ctx, p.ID, out.Balance)
	}
	_, err = database.For[models.ProfilAplikasi](s.DB).Where("id", p.ID).Update(ctx, map[string]any{"saldo": out.Balance})
	return out, err
}

// ambilSaldo menanyakan saldo akun ke VIP. Jawaban tanpa angka saldo dianggap
// gagal, supaya angka lama tidak tertimpa nol.
func (s *Service) ambilSaldo(ctx context.Context) (Saldo, error) {
	profile, err := s.VIP().Profile(ctx)
	if err != nil {
		return Saldo{}, err
	}
	nilai, ok := profile["balance"]
	if !ok {
		nilai, ok = profile["saldo"]
	}
	if !ok {
		return Saldo{}, errors.New("jawaban VIP-Reseller tidak berisi saldo")
	}
	return Saldo{Balance: number(nilai), FullName: first(profile["full_name"], profile["name"]), Level: first(profile["level"])}, nil
}

// tulisSaldoVIP menyimpan saldo dari VIP ke saldo_vip, dikurangi pesanan yang
// sudah dipotong di catatan tetapi belum diterima VIP (misalnya menunggu coba
// ulang karena koneksi gagal), supaya potongannya tidak hilang. Pesanan yang
// sudah diterima VIP tidak dikurangi lagi karena saldo VIP sudah berkurang.
// Yang jawabannya belum diketahui (VIP_CHECK) juga tidak, ikut angka VIP.
func (s *Service) tulisSaldoVIP(ctx context.Context, profilID int64, saldo float64) error {
	return s.DB.Transaction(ctx, func(tx *database.DB) error {
		// kunci baris profil: potongan baru menunggu sampai selesai
		if _, err := tx.Exec(ctx, "UPDATE profil_aplikasis SET saldo_vip = saldo_vip"); err != nil {
			return err
		}
		belum, err := database.For[models.Transaction](tx).WhereNotNull("saldo_debited_at").
			WhereIn("digiflazz_status", "pending", "processing").
			Where("created_at", ">", s.Now().UTC().Add(-holdPaid)).
			WhereRaw("last_error_code IS NULL OR last_error_code NOT IN (?, ?)", CodeVIPPending, CodeVIPCheck).
			Where("provider", "!=", ProviderAidiPay).
			Sum(ctx, "purchase_price")
		if err != nil {
			return err
		}
		_, err = database.For[models.ProfilAplikasi](tx).Where("id", profilID).Update(ctx, map[string]any{"saldo_vip": saldo - belum})
		return err
	})
}

// SyncSaldoAidiPay menyimpan saldo merchant AidiPay ke kolom saldo_aidipay.
// Hanya untuk ditampilkan: AidiPay sendiri yang menolak bila saldonya kurang.
func (s *Service) SyncSaldoAidiPay(ctx context.Context) (float64, error) {
	saldo, err := s.AidiPayPPOB().Balance(ctx)
	if err != nil {
		return 0, err
	}
	_, err = database.For[models.ProfilAplikasi](s.DB).Where("id", ">", 0).Update(ctx, map[string]any{"saldo_aidipay": saldo})
	return saldo, err
}

// SyncSaldoOtomatis dijalankan jadwal. Gagal menghubungi VIP: angka lama
// dipertahankan. Bila ada pesanan yang sedang dikirim, dilewati dulu karena
// belum pasti apakah saldo VIP sudah terpotong.
func (s *Service) SyncSaldoOtomatis(ctx context.Context) error {
	if ProviderActive(ctx, s.DB, ProviderAidiPay) && s.AidiPayPPOB().Configured() {
		if _, err := s.SyncSaldoAidiPay(ctx); err != nil {
			s.Log.Warn("[SALDO] sinkron saldo AidiPay gagal, angka lama dipakai", "error", err)
		}
	}
	if !ProviderActive(ctx, s.DB, "vipreseller") || !s.VIP().Configured() {
		return nil
	}
	mulai := s.Now().UTC()
	out, err := s.ambilSaldo(ctx)
	if err != nil {
		s.Log.Warn("[SALDO] sinkron saldo VIP gagal, angka lama dipakai", "error", err)
		return nil
	}
	dikirim, err := s.Transactions().Where("digiflazz_sent_at", ">=", mulai).Count(ctx)
	if err != nil {
		return err
	}
	menggantung, err := s.Transactions().Where("last_error_code", CodeVIPCheck).Where("status_message", msgSending).
		Where("digiflazz_sent_at", ">", mulai.Add(-checkAfter)).Count(ctx)
	if err != nil || dikirim+menggantung > 0 {
		return err // dicoba lagi pada jadwal berikutnya
	}
	p, err := database.For[models.ProfilAplikasi](s.DB).OrderBy("id").First(ctx)
	if database.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.tulisSaldoVIP(ctx, p.ID, out.Balance)
}

func number(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		f, _ := strconv.ParseFloat(x, 64)
		return f
	}
	f, _ := strconv.ParseFloat(vip.Str(v), 64)
	return f
}

func first(vals ...any) any {
	for _, v := range vals {
		if v != nil && v != "" {
			return v
		}
	}
	return nil
}
