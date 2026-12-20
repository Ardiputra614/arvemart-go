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
	profile, err := s.VIP().Profile(ctx)
	if err != nil {
		return Saldo{}, err
	}
	out := Saldo{Balance: number(profile["balance"])}
	if _, ok := profile["balance"]; !ok {
		out.Balance = number(profile["saldo"])
	}
	out.FullName = first(profile["full_name"], profile["name"])
	out.Level = first(profile["level"])
	p, err := database.For[models.ProfilAplikasi](s.DB).OrderBy("id").First(ctx)
	if database.IsNotFound(err) {
		return out, ErrNoProfil
	}
	if err != nil {
		return out, err
	}
	col := "saldo"
	if vipOnly {
		col = "saldo_vip"
	}
	_, err = database.For[models.ProfilAplikasi](s.DB).Where("id", p.ID).Update(ctx, map[string]any{col: out.Balance})
	return out, err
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
