package migrations

import (
	"github.com/Ardiputra614/arves-go/database/migrate"
)

// Kolom blog_articles.writer_id: artikel yang ditulis akun penulis (lewat
// token). Penulis hanya bisa membaca dan mengubah miliknya sendiri. Hanya
// menambah kolom bila belum ada.

func init() {
	migrate.Register("2026_12_28_000001_penulis_blog", penulisBlogUp, penulisBlogDown)
}

func penulisBlogUp(s *migrate.Schema) error {
	ok, err := s.HasColumn("blog_articles", "writer_id")
	if err != nil || ok {
		return err
	}
	q := s.DB.Dialect.Quote
	return s.Exec("ALTER TABLE " + q("blog_articles") + " ADD COLUMN " + q("writer_id") + " BIGINT NULL")
}

func penulisBlogDown(s *migrate.Schema) error {
	ok, err := s.HasColumn("blog_articles", "writer_id")
	if err != nil || !ok {
		return err
	}
	q := s.DB.Dialect.Quote
	return s.Exec("ALTER TABLE " + q("blog_articles") + " DROP COLUMN " + q("writer_id"))
}
