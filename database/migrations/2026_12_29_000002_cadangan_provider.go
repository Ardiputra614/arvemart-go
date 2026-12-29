package migrations

import (
	"github.com/Ardiputra614/arves-go/database/migrate"
)

// Provider utama dan cadangan: urutan di menu Provider, catatan pengalihan di
// transaksi, dan saldo AidiPay di profil aplikasi. Hanya menambah kolom yang
// belum ada.

func init() {
	migrate.Register("2026_12_29_000002_cadangan_provider", cadanganUp, cadanganDown)
}

var cadanganColumns = []struct{ table, column, pg, mysql string }{
	{"providers", "priority", "INTEGER NOT NULL DEFAULT 0", "INT NOT NULL DEFAULT 0"},
	{"transactions", "provider_fallback", "VARCHAR(20) NULL", "VARCHAR(20) NULL"},
	{"profil_aplikasis", "saldo_aidipay", "DOUBLE PRECISION NOT NULL DEFAULT 0", "DOUBLE NOT NULL DEFAULT 0"},
}

func cadanganUp(s *migrate.Schema) error {
	d := dialect(s)
	q := s.DB.Dialect.Quote
	for _, c := range cadanganColumns {
		ok, err := s.HasColumn(c.table, c.column)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		ddl := c.pg
		if d == "mysql" {
			ddl = c.mysql
		}
		if err := s.Exec("ALTER TABLE " + q(c.table) + " ADD COLUMN " + q(c.column) + " " + ddl); err != nil {
			return err
		}
	}
	return nil
}

func cadanganDown(s *migrate.Schema) error {
	q := s.DB.Dialect.Quote
	for i := len(cadanganColumns) - 1; i >= 0; i-- {
		c := cadanganColumns[i]
		ok, err := s.HasColumn(c.table, c.column)
		if err != nil {
			return err
		}
		if ok {
			if err := s.Exec("ALTER TABLE " + q(c.table) + " DROP COLUMN " + q(c.column)); err != nil {
				return err
			}
		}
	}
	return nil
}
