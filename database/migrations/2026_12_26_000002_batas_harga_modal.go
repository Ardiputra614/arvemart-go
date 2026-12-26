package migrations

import (
	"github.com/Ardiputra614/arves-go/database/migrate"
)

// Kolom profil_aplikasis.batas_harga_modal: produk dengan harga modal di atas
// angka ini tidak dijual (tidak berlaku untuk pascabayar). 0 berarti tanpa
// batas, jadi toko yang sudah jalan tidak berubah. Hanya menambah kolom bila
// belum ada; data lain tidak berubah.

func init() {
	migrate.Register("2026_12_26_000002_batas_harga_modal", batasModalUp, batasModalDown)
}

func batasModalUp(s *migrate.Schema) error {
	ok, err := s.HasColumn("profil_aplikasis", "batas_harga_modal")
	if err != nil || ok {
		return err
	}
	q := s.DB.Dialect.Quote
	return s.Exec("ALTER TABLE " + q("profil_aplikasis") + " ADD COLUMN " + q("batas_harga_modal") + " BIGINT NOT NULL DEFAULT 0")
}

func batasModalDown(s *migrate.Schema) error {
	ok, err := s.HasColumn("profil_aplikasis", "batas_harga_modal")
	if err != nil || !ok {
		return err
	}
	q := s.DB.Dialect.Quote
	return s.Exec("ALTER TABLE " + q("profil_aplikasis") + " DROP COLUMN " + q("batas_harga_modal"))
}
