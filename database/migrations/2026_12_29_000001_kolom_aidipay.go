package migrations

import (
	"github.com/Ardiputra614/arves-go/database/migrate"
)

// Kolom pembayaran AidiPay di tabel transactions (PAYMENT_GATEWAY=aidipay).
// Hanya menambah kolom yang belum ada; data lain tidak berubah. Pesanan
// AidiPay dikenali dari aidipay_reference.

func init() {
	migrate.Register("2026_12_29_000001_kolom_aidipay", aidipayUp, aidipayDown)
}

var aidipayColumns = []struct{ column, pg, mysql string }{
	{"aidipay_reference", "VARCHAR(255) NULL", "VARCHAR(255) NULL"},
	{"aidipay_payment_url", "TEXT NULL", "TEXT NULL"},
	{"aidipay_pay_code", "VARCHAR(255) NULL", "VARCHAR(255) NULL"},
	{"aidipay_qr_string", "TEXT NULL", "TEXT NULL"},
	{"aidipay_expiry", "TIMESTAMP NULL", "DATETIME NULL"},
	{"aidipay_response", "TEXT NULL", "TEXT NULL"},
}

func aidipayUp(s *migrate.Schema) error {
	d := dialect(s)
	q := s.DB.Dialect.Quote
	for _, c := range aidipayColumns {
		ok, err := s.HasColumn("transactions", c.column)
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
	ok, err := s.HasIndex("transactions", "idx_transactions_aidipay_reference")
	if err != nil || ok {
		return err
	}
	return s.Exec("CREATE INDEX " + q("idx_transactions_aidipay_reference") + " ON " + q("transactions") + " (" + q("aidipay_reference") + ")")
}

func aidipayDown(s *migrate.Schema) error {
	d := dialect(s)
	q := s.DB.Dialect.Quote
	if ok, err := s.HasIndex("transactions", "idx_transactions_aidipay_reference"); err != nil {
		return err
	} else if ok {
		drop := "DROP INDEX " + q("idx_transactions_aidipay_reference")
		if d == "mysql" {
			drop += " ON " + q("transactions")
		}
		if err := s.Exec(drop); err != nil {
			return err
		}
	}
	for i := len(aidipayColumns) - 1; i >= 0; i-- {
		c := aidipayColumns[i]
		ok, err := s.HasColumn("transactions", c.column)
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
