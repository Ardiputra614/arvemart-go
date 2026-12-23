package migrations

import (
	"github.com/Ardiputra614/arves-go/database/migrate"
)

// Kolom services.display_priority: prioritas tampil layanan yang diatur admin.
// Angka lebih besar tampil lebih dulu; 0 (bawaan) memakai urutan lama.
// Hanya menambah kolom bila belum ada; data lain tidak berubah.

func init() {
	migrate.Register("2026_12_24_000001_prioritas_layanan", prioritasUp, prioritasDown)
}

func prioritasUp(s *migrate.Schema) error {
	ok, err := s.HasColumn("services", "display_priority")
	if err != nil || ok {
		return err
	}
	ddl := "INTEGER NOT NULL DEFAULT 0"
	if dialect(s) == "mysql" {
		ddl = "INT NOT NULL DEFAULT 0"
	}
	q := s.DB.Dialect.Quote
	return s.Exec("ALTER TABLE " + q("services") + " ADD COLUMN " + q("display_priority") + " " + ddl)
}

func prioritasDown(s *migrate.Schema) error {
	ok, err := s.HasColumn("services", "display_priority")
	if err != nil || !ok {
		return err
	}
	q := s.DB.Dialect.Quote
	return s.Exec("ALTER TABLE " + q("services") + " DROP COLUMN " + q("display_priority"))
}
