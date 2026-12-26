package migrations

import (
	"github.com/Ardiputra614/arves-go/database/migrate"
)

// Kolom services.banner: gambar lebar di atas halaman pesan, diupload admin.
// Kosong berarti halaman pesan tanpa gambar latar. Hanya menambah kolom bila
// belum ada; data lain tidak berubah.

func init() {
	migrate.Register("2026_12_26_000001_banner_layanan", bannerUp, bannerDown)
}

var bannerKolom = []string{"banner", "banner_public_id"}

func bannerUp(s *migrate.Schema) error {
	q := s.DB.Dialect.Quote
	for _, col := range bannerKolom {
		ok, err := s.HasColumn("services", col)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		ddl := "VARCHAR(500) NULL"
		if dialect(s) == "sqlite" {
			ddl = "TEXT"
		}
		if err := s.Exec("ALTER TABLE " + q("services") + " ADD COLUMN " + q(col) + " " + ddl); err != nil {
			return err
		}
	}
	return nil
}

func bannerDown(s *migrate.Schema) error {
	q := s.DB.Dialect.Quote
	for _, col := range bannerKolom {
		ok, err := s.HasColumn("services", col)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if err := s.Exec("ALTER TABLE " + q("services") + " DROP COLUMN " + q(col)); err != nil {
			return err
		}
	}
	return nil
}
