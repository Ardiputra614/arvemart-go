package migrations

import (
	"github.com/Ardiputra614/arves-go/database/migrate"
)

// Index untuk kueri yang paling sering jalan dan belum punya index di skema
// arvemart-nextjs: produk per halaman layanan (products.slug), callback VIP
// (transactions.provider_trx_id), jadwal retry tiap menit
// (transactions.next_retry_at) dan transaksi terbaru di /cek-transaksi
// (transactions.created_at). Hanya menambah index; kolom dan data tidak
// berubah. Index yang sudah ada dilewati.

func init() {
	migrate.Register("2026_12_21_000001_index_kueri_utama", indexUp, indexDown)
}

var auditIndexes = []struct{ name, table, column string }{
	{"idx_products_slug", "products", "slug"},
	{"idx_transactions_provider_trx_id", "transactions", "provider_trx_id"},
	{"idx_transactions_next_retry_at", "transactions", "next_retry_at"},
	{"idx_transactions_created_at", "transactions", "created_at"},
}

func hasIndex(s *migrate.Schema, table, name string) (bool, error) {
	switch dialect(s) {
	case "mysql":
		return count(s.Ctx, s.DB, "SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? AND index_name = ?", table, name)
	case "postgres":
		return count(s.Ctx, s.DB, "SELECT COUNT(*) FROM pg_indexes WHERE schemaname = current_schema() AND tablename = $1 AND indexname = $2", table, name)
	default:
		return count(s.Ctx, s.DB, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND tbl_name = ? AND name = ?", table, name)
	}
}

func indexUp(s *migrate.Schema) error {
	q := s.DB.Dialect.Quote
	for _, ix := range auditIndexes {
		ok, err := hasIndex(s, ix.table, ix.name)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		if err := s.Exec("CREATE INDEX " + q(ix.name) + " ON " + q(ix.table) + " (" + q(ix.column) + ")"); err != nil {
			return err
		}
	}
	return nil
}

func indexDown(s *migrate.Schema) error {
	q := s.DB.Dialect.Quote
	for _, ix := range auditIndexes {
		ok, err := hasIndex(s, ix.table, ix.name)
		if err != nil || !ok {
			if err != nil {
				return err
			}
			continue
		}
		stmt := "DROP INDEX " + q(ix.name)
		if dialect(s) == "mysql" {
			stmt += " ON " + q(ix.table)
		}
		if err := s.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}
