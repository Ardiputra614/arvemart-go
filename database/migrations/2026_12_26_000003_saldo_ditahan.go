package migrations

import (
	"github.com/Ardiputra614/arves-go/database/migrate"
)

// Kolom transactions.saldo_hold_until: harga modal pesanan ini ditahan dari
// saldo VIP sampai dipotong atau pesanannya batal. Hanya menambah kolom bila
// belum ada; pesanan lama tidak menahan apa pun.

func init() {
	migrate.Register("2026_12_26_000003_saldo_ditahan", tahanUp, tahanDown)
}

func tahanUp(s *migrate.Schema) error {
	ok, err := s.HasColumn("transactions", "saldo_hold_until")
	if err != nil || ok {
		return err
	}
	q := s.DB.Dialect.Quote
	ddl := "DATETIME NULL"
	switch dialect(s) {
	case "postgres":
		ddl = "TIMESTAMP NULL"
	case "sqlite":
		ddl = "DATETIME"
	}
	return s.Exec("ALTER TABLE " + q("transactions") + " ADD COLUMN " + q("saldo_hold_until") + " " + ddl)
}

func tahanDown(s *migrate.Schema) error {
	ok, err := s.HasColumn("transactions", "saldo_hold_until")
	if err != nil || !ok {
		return err
	}
	q := s.DB.Dialect.Quote
	return s.Exec("ALTER TABLE " + q("transactions") + " DROP COLUMN " + q("saldo_hold_until"))
}
