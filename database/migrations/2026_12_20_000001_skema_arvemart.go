package migrations

import (
	"context"
	"embed"
	"fmt"
	"os"
	"strings"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/database/migrate"
)

// Skema dasar ARVEMART dipakai apa adanya dari arvemart-nextjs, supaya
// database lama (MySQL atau PostgreSQL) langsung terbaca tanpa pindah data.
// Semua perintah memakai IF NOT EXISTS: di database lama tidak ada yang
// berubah, di database baru semua tabel dibuat.

//go:embed sql/*.sql
var sqlFiles embed.FS

func init() {
	migrate.Register("2026_12_20_000001_skema_arvemart", skemaUp, skemaDown)
}

// tables berurutan sesuai pembuatan; dipakai juga saat rollback (dibalik).
var tables = []string{
	"users", "whatsapps", "categories", "services", "products", "product_pascas",
	"payment_methods", "product_margins", "provider_categories", "profil_aplikasis",
	"cut_off_schedules", "email_verifieds", "password_resets", "audit_logs", "banners",
	"faqs", "vouchers", "blog_categories", "blog_articles", "blog_stories",
	"blog_story_pages", "blog_comments", "blog_ratings", "blog_views", "providers",
	"transactions",
}

// addColumns menyamakan database lama yang belum punya kolom baru
// (dari arvemart-nextjs lib/migrate.ts). Kolom yang sudah ada dilewati.
var addColumns = []struct{ table, column, pg, mysql string }{
	{"products", "category", "VARCHAR(255)", "VARCHAR(255) NOT NULL DEFAULT ''"},
	{"products", "price", "BIGINT NOT NULL DEFAULT 0", "BIGINT NOT NULL DEFAULT 0"},
	{"products", "selling_price", "BIGINT NOT NULL DEFAULT 0", "BIGINT NOT NULL DEFAULT 0"},
	{"products", "buyer_sku_code", "VARCHAR(255)", "VARCHAR(255)"},
	{"products", "product_type", "VARCHAR(50) NOT NULL DEFAULT 'prepaid'", "VARCHAR(50) NOT NULL DEFAULT 'prepaid'"},
	{"products", "slug", "VARCHAR(255)", "VARCHAR(255)"},
	{"products", "type", "VARCHAR(255) NOT NULL DEFAULT 'Umum'", "VARCHAR(255) NOT NULL DEFAULT 'Umum'"},
	{"products", "brand", "VARCHAR(255) NOT NULL DEFAULT '-'", "VARCHAR(255) NOT NULL DEFAULT '-'"},
	{"products", "seller_name", "VARCHAR(255) NOT NULL DEFAULT 'VIPayment'", "VARCHAR(255) NOT NULL DEFAULT 'VIPayment'"},
	{"products", "provider", "VARCHAR(50) NOT NULL DEFAULT 'vipreseller'", "VARCHAR(50) NOT NULL DEFAULT 'vipreseller'"},
	{"products", "last_sync_at", "TIMESTAMP NULL", "DATETIME NULL"},
	{"products", "is_active", "BOOLEAN NOT NULL DEFAULT TRUE", "TINYINT(1) NOT NULL DEFAULT 1"},
	{"products", "multi", "BOOLEAN NOT NULL DEFAULT FALSE", "TINYINT(1) NOT NULL DEFAULT 0"},
	{"products", "unlimited_stock", "BOOLEAN NOT NULL DEFAULT TRUE", "TINYINT(1) NOT NULL DEFAULT 1"},
	{"products", "description", "TEXT NULL", "TEXT NULL"},
	{"products", "min_quantity", "INTEGER NOT NULL DEFAULT 1", "INT NOT NULL DEFAULT 1"},
	{"products", "max_quantity", "INTEGER NOT NULL DEFAULT 1", "INT NOT NULL DEFAULT 1"},
	{"product_pascas", "desc", "VARCHAR(255) NOT NULL DEFAULT '-'", "VARCHAR(255) NOT NULL DEFAULT '-'"},
	{"product_pascas", "product_type", "VARCHAR(50) NOT NULL DEFAULT 'postpaid'", "VARCHAR(50) NOT NULL DEFAULT 'postpaid'"},
	{"product_pascas", "category", "VARCHAR(255) NOT NULL DEFAULT 'Umum'", "VARCHAR(255) NOT NULL DEFAULT 'Umum'"},
	{"product_pascas", "brand", "VARCHAR(255) NOT NULL DEFAULT '-'", "VARCHAR(255) NOT NULL DEFAULT '-'"},
	{"product_pascas", "type", "VARCHAR(255) NOT NULL DEFAULT 'Umum'", "VARCHAR(255) NOT NULL DEFAULT 'Umum'"},
	{"product_pascas", "seller_name", "VARCHAR(255) NOT NULL DEFAULT 'VIPayment'", "VARCHAR(255) NOT NULL DEFAULT 'VIPayment'"},
	{"providers", "is_active", "BOOLEAN NOT NULL DEFAULT TRUE", "TINYINT(1) NOT NULL DEFAULT 1"},
	{"providers", "display_name", "VARCHAR(100) NOT NULL DEFAULT ''", "VARCHAR(100) NOT NULL DEFAULT ''"},
	{"transactions", "quantity", "INTEGER NOT NULL DEFAULT 1", "INT NOT NULL DEFAULT 1"},
	{"transactions", "partial_count", "INTEGER NULL", "INT NULL"},
	{"transactions", "partial_remain", "INTEGER NULL", "INT NULL"},
	{"transactions", "partial_notified_at", "TIMESTAMP NULL", "DATETIME NULL"},
}

func dialect(s *migrate.Schema) string {
	switch n := s.DB.Dialect.Name(); n {
	case "mariadb":
		return "mysql"
	default:
		return n
	}
}

func skemaUp(s *migrate.Schema) error {
	d := dialect(s)
	stmts, err := statements(d)
	if err != nil {
		return err
	}
	for _, st := range stmts {
		if err := s.Exec(st); err != nil {
			return err
		}
	}
	for _, c := range addColumns {
		ok, err := hasColumn(s, d, c.table, c.column)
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
		if err := s.Exec("ALTER TABLE " + s.DB.Dialect.Quote(c.table) + " ADD COLUMN " + s.DB.Dialect.Quote(c.column) + " " + ddl); err != nil {
			return err
		}
	}
	if d == "postgres" {
		if err := pgTriggers(s); err != nil {
			return err
		}
	}
	return seedDefaults(s)
}

// skemaDown menghapus semua tabel. Ditolak di production supaya
// "arves migrate:rollback" tidak pernah menghapus data toko.
func skemaDown(s *migrate.Schema) error {
	if os.Getenv("APP_ENV") == "production" {
		return fmt.Errorf("rollback skema dasar ditolak di production karena menghapus semua data")
	}
	for i := len(tables) - 1; i >= 0; i-- {
		if err := s.DropIfExists(tables[i]); err != nil {
			return err
		}
	}
	return nil
}

// statements membaca file SQL sesuai database. SQLite (untuk tes dan coba
// lokal) memakai versi PostgreSQL dengan sedikit penyesuaian.
func statements(d string) ([]string, error) {
	file := "sql/postgres.sql"
	switch d {
	case "mysql":
		file = "sql/mysql.sql"
	case "postgres", "sqlite":
	default:
		return nil, fmt.Errorf("database %q belum didukung ARVEMART; pakai mysql, mariadb, postgres atau sqlite", d)
	}
	raw, err := sqlFiles.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, part := range strings.Split(string(raw), "\n-- ;;\n") {
		st := stripComments(part)
		if st == "" {
			continue
		}
		if d == "sqlite" {
			if strings.HasPrefix(st, "CREATE OR REPLACE FUNCTION") {
				continue
			}
			st = strings.ReplaceAll(st, "BIGSERIAL PRIMARY KEY", "INTEGER PRIMARY KEY AUTOINCREMENT")
			st = strings.ReplaceAll(st, "JSONB", "TEXT")
		}
		out = append(out, st)
	}
	return out, nil
}

func stripComments(s string) string {
	var lines []string
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "-- ") {
			continue
		}
		lines = append(lines, l)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func hasColumn(s *migrate.Schema, d, table, column string) (bool, error) {
	var q string
	switch d {
	case "mysql":
		q = "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?"
	case "postgres":
		q = "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2"
	default:
		q = "SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?"
	}
	return count(s.Ctx, s.DB, q, table, column)
}

func count(ctx context.Context, db *database.DB, q string, args ...any) (bool, error) {
	rows, err := db.Query(ctx, q, args...)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	var n int
	if rows.Next() {
		if err := rows.Scan(&n); err != nil {
			return false, err
		}
	}
	return n > 0, rows.Err()
}

// pgTriggers mengisi updated_at otomatis di PostgreSQL, sama seperti
// ON UPDATE CURRENT_TIMESTAMP di MySQL.
func pgTriggers(s *migrate.Schema) error {
	for _, t := range tables {
		switch t {
		case "email_verifieds", "password_resets", "audit_logs", "blog_ratings", "blog_views":
			continue // tidak punya kolom updated_at
		}
		if err := s.Exec("DROP TRIGGER IF EXISTS " + t + "_set_updated_at ON " + t); err != nil {
			return err
		}
		if err := s.Exec("CREATE TRIGGER " + t + "_set_updated_at BEFORE UPDATE ON " + t + " FOR EACH ROW EXECUTE FUNCTION set_updated_at()"); err != nil {
			return err
		}
	}
	return nil
}

// seedDefaults mengisi provider VIP Reseller dan profil aplikasi jika masih
// kosong, sama seperti arvemart-nextjs saat pertama jalan.
func seedDefaults(s *migrate.Schema) error {
	d := dialect(s)
	ph := func(n int) string {
		if d == "postgres" {
			return fmt.Sprintf("$%d", n)
		}
		return "?"
	}
	if has, err := count(s.Ctx, s.DB, "SELECT COUNT(*) FROM providers"); err != nil {
		return err
	} else if !has {
		q := "INSERT INTO providers (name, display_name, is_active, api_url, config) VALUES (" + ph(1) + ", " + ph(2) + ", TRUE, '', '{}')"
		if _, err := s.DB.Exec(s.Ctx, q, "vipreseller", "VipReseller"); err != nil {
			return err
		}
	}
	if has, err := count(s.Ctx, s.DB, "SELECT COUNT(*) FROM profil_aplikasis"); err != nil {
		return err
	} else if !has {
		name := os.Getenv("APP_NAME")
		if name == "" {
			name = "ARVEMART"
		}
		cols := []string{"application_name", "application_fee", "saldo", "saldo_vip", "terms_condition", "privacy_policy",
			"refund_policy", "logo", "no_wa", "instagram", "facebook", "twitter", "business_email", "business_phone", "business_address"}
		vals := []any{name, "0", 0, 0, "Syarat & Ketentuan belum diatur.", "Kebijakan Privasi belum diatur.",
			"Kebijakan Pengembalian belum diatur.", "", "", "", "", "", os.Getenv("SYSTEM_EMAIL"), "", ""}
		marks := make([]string, len(cols))
		for i := range cols {
			marks[i] = ph(i + 1)
		}
		q := "INSERT INTO profil_aplikasis (" + strings.Join(cols, ", ") + ") VALUES (" + strings.Join(marks, ", ") + ")"
		if _, err := s.DB.Exec(s.Ctx, q, vals...); err != nil {
			return err
		}
	}
	return nil
}
