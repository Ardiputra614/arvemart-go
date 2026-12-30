package migrations

import (
	"github.com/Ardiputra614/arves-go/database/migrate"
)

// Kolom services.aidipay_zona: admin sudah menguji format server/zona AidiPay
// untuk game ini, jadi nominal AidiPay-nya boleh dijual. Bawaan: ditahan.
func init() {
	migrate.Register("2026_12_31_000001_aidipay_zona",
		func(s *migrate.Schema) error {
			ok, err := s.HasColumn("services", "aidipay_zona")
			if err != nil || ok {
				return err
			}
			q := s.DB.Dialect.Quote
			return s.Exec("ALTER TABLE " + q("services") + " ADD COLUMN " + q("aidipay_zona") + " BOOLEAN NOT NULL DEFAULT FALSE")
		},
		func(s *migrate.Schema) error {
			ok, err := s.HasColumn("services", "aidipay_zona")
			if err != nil || !ok {
				return err
			}
			q := s.DB.Dialect.Quote
			return s.Exec("ALTER TABLE " + q("services") + " DROP COLUMN " + q("aidipay_zona"))
		})
}
