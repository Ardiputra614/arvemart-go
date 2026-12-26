package migrations

import (
	"github.com/Ardiputra614/arves-go/database/migrate"
)

// Kolom transactions.refunded_at: admin sudah mengembalikan uang pesanan
// gagal. Hanya menambah kolom bila belum ada.

func init() {
	migrate.Register("2026_12_27_000002_sudah_direfund", sudahDirefundUp, sudahDirefundDown)
}

func sudahDirefundUp(s *migrate.Schema) error {
	ok, err := s.HasColumn("transactions", "refunded_at")
	if err != nil || ok {
		return err
	}
	q := s.DB.Dialect.Quote
	kind := "DATETIME NULL"
	switch dialect(s) {
	case "postgres":
		kind = "TIMESTAMP NULL"
	case "sqlite":
		kind = "DATETIME"
	}
	return s.Exec("ALTER TABLE " + q("transactions") + " ADD COLUMN " + q("refunded_at") + " " + kind)
}

func sudahDirefundDown(s *migrate.Schema) error {
	ok, err := s.HasColumn("transactions", "refunded_at")
	if err != nil || !ok {
		return err
	}
	q := s.DB.Dialect.Quote
	return s.Exec("ALTER TABLE " + q("transactions") + " DROP COLUMN " + q("refunded_at"))
}
