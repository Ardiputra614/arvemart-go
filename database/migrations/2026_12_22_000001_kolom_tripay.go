package migrations

import (
	"github.com/Ardiputra614/arves-go/database/migrate"
)

// Kolom pembayaran Tripay di tabel transactions (PAYMENT_GATEWAY=tripay).
// Hanya menambah kolom yang belum ada; data lain tidak berubah. Pesanan
// Tripay dikenali dari tripay_reference.

func init() {
	migrate.Register("2026_12_22_000001_kolom_tripay", tripayUp, tripayDown)
}

var tripayColumns = []struct{ column, pg, mysql string }{
	{"tripay_reference", "VARCHAR(255) NULL", "VARCHAR(255) NULL"},
	{"tripay_method", "VARCHAR(50) NULL", "VARCHAR(50) NULL"},
	{"tripay_payment_url", "TEXT NULL", "TEXT NULL"},
	{"tripay_pay_code", "VARCHAR(255) NULL", "VARCHAR(255) NULL"},
	{"tripay_qr_string", "TEXT NULL", "TEXT NULL"},
	{"tripay_expiry", "TIMESTAMP NULL", "DATETIME NULL"},
	{"tripay_response", "TEXT NULL", "TEXT NULL"},
}

func tripayUp(s *migrate.Schema) error {
	d := dialect(s)
	q := s.DB.Dialect.Quote
	for _, c := range tripayColumns {
		ok, err := hasColumn(s, d, "transactions", c.column)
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
		if err := s.Exec("ALTER TABLE " + q("transactions") + " ADD COLUMN " + q(c.column) + " " + ddl); err != nil {
			return err
		}
	}
	ok, err := hasIndex(s, "transactions", "idx_transactions_tripay_reference")
	if err != nil || ok {
		return err
	}
	return s.Exec("CREATE INDEX " + q("idx_transactions_tripay_reference") + " ON " + q("transactions") + " (" + q("tripay_reference") + ")")
}

func tripayDown(s *migrate.Schema) error {
	d := dialect(s)
	q := s.DB.Dialect.Quote
	if ok, err := hasIndex(s, "transactions", "idx_transactions_tripay_reference"); err != nil {
		return err
	} else if ok {
		drop := "DROP INDEX " + q("idx_transactions_tripay_reference")
		if d == "mysql" {
			drop += " ON " + q("transactions")
		}
		if err := s.Exec(drop); err != nil {
			return err
		}
	}
	for i := len(tripayColumns) - 1; i >= 0; i-- {
		c := tripayColumns[i]
		ok, err := hasColumn(s, d, "transactions", c.column)
		if err != nil {
			return err
		}
		if ok {
			if err := s.Exec("ALTER TABLE " + q("transactions") + " DROP COLUMN " + q(c.column)); err != nil {
				return err
			}
		}
	}
	return nil
}
