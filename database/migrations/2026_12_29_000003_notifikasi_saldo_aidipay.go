package migrations

import "github.com/Ardiputra614/arves-go/database/migrate"

// Notifikasi saldo AidiPay: saldo yang terakhir dilihat (NULL = belum pernah)
// dan tanda "menipis" sudah dikirim. Hanya menambah kolom yang belum ada.

func init() {
	migrate.Register("2026_12_29_000003_notifikasi_saldo_aidipay", saldoAidiPayUp, saldoAidiPayDown)
}

var saldoAidiPayColumns = []struct{ name, pg, mysql string }{
	{"last_saldo_aidipay", "DOUBLE PRECISION NULL", "DOUBLE NULL"},
	{"low_sent_aidipay", "BOOLEAN NOT NULL DEFAULT FALSE", "BOOLEAN NOT NULL DEFAULT FALSE"},
}

func saldoAidiPayUp(s *migrate.Schema) error {
	q := s.DB.Dialect.Quote
	for _, c := range saldoAidiPayColumns {
		ok, err := s.HasColumn("push_settings", c.name)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		ddl := c.pg
		if dialect(s) == "mysql" {
			ddl = c.mysql
		}
		if err := s.Exec("ALTER TABLE " + q("push_settings") + " ADD COLUMN " + q(c.name) + " " + ddl); err != nil {
			return err
		}
	}
	return nil
}

func saldoAidiPayDown(s *migrate.Schema) error {
	q := s.DB.Dialect.Quote
	for _, c := range saldoAidiPayColumns {
		ok, err := s.HasColumn("push_settings", c.name)
		if err != nil {
			return err
		}
		if ok {
			if err := s.Exec("ALTER TABLE " + q("push_settings") + " DROP COLUMN " + q(c.name)); err != nil {
				return err
			}
		}
	}
	return nil
}
