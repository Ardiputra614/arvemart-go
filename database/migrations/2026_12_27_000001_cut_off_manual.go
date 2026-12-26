package migrations

import (
	"github.com/Ardiputra614/arves-go/database/migrate"
)

// Kolom products.cut_off_manual: jam cut off diisi admin, jadi sinkron dari
// VIP tidak menimpanya. Hanya menambah kolom bila belum ada.

func init() {
	migrate.Register("2026_12_27_000001_cut_off_manual", cutOffManualUp, cutOffManualDown)
}

func cutOffManualUp(s *migrate.Schema) error {
	ok, err := s.HasColumn("products", "cut_off_manual")
	if err != nil || ok {
		return err
	}
	q := s.DB.Dialect.Quote
	return s.Exec("ALTER TABLE " + q("products") + " ADD COLUMN " + q("cut_off_manual") + " BOOLEAN NOT NULL DEFAULT FALSE")
}

func cutOffManualDown(s *migrate.Schema) error {
	ok, err := s.HasColumn("products", "cut_off_manual")
	if err != nil || !ok {
		return err
	}
	q := s.DB.Dialect.Quote
	return s.Exec("ALTER TABLE " + q("products") + " DROP COLUMN " + q("cut_off_manual"))
}
