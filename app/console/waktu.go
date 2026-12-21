// Package console berisi perintah tambahan: go run . <nama>.
package console

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"
)

// Register mendaftarkan semua perintah aplikasi.
func Register(app *foundation.App) {
	app.Command("waktu:utc", waktuUTC)
}

// timeColumns adalah semua kolom waktu di tabel lama.
var timeColumns = map[string][]string{
	"users":               {"created_at", "updated_at", "deleted_at"},
	"whatsapps":           {"created_at", "updated_at"},
	"categories":          {"created_at", "updated_at", "deleted_at"},
	"services":            {"created_at", "updated_at", "deleted_at"},
	"products":            {"last_sync_at", "created_at", "updated_at"},
	"product_pascas":      {"created_at", "updated_at"},
	"payment_methods":     {"created_at", "updated_at"},
	"product_margins":     {"created_at", "updated_at"},
	"provider_categories": {"last_sync_at", "created_at", "updated_at"},
	"profil_aplikasis":    {"created_at", "updated_at"},
	"cut_off_schedules":   {"created_at", "updated_at"},
	"email_verifieds":     {"expired_at", "created_at"},
	"password_resets":     {"expired_at", "created_at"},
	"audit_logs":          {"created_at"},
	"banners":             {"created_at", "updated_at", "deleted_at"},
	"faqs":                {"created_at", "updated_at"},
	"vouchers":            {"valid_from", "valid_until", "created_at", "updated_at", "deleted_at"},
	"blog_categories":     {"created_at", "updated_at", "deleted_at"},
	"blog_articles":       {"published_at", "created_at", "updated_at", "deleted_at"},
	"blog_stories":        {"published_at", "created_at", "updated_at", "deleted_at"},
	"blog_story_pages":    {"created_at", "updated_at", "deleted_at"},
	"blog_comments":       {"created_at", "updated_at", "deleted_at"},
	"blog_ratings":        {"created_at", "deleted_at"},
	"blog_views":          {"created_at"},
	"providers":           {"created_at", "updated_at"},
	"transactions":        {"partial_notified_at", "retry_at", "saldo_debited_at", "digiflazz_sent_at", "next_retry_at", "midtrans_expiry", "ipaymu_expiry", "paid_at", "created_at", "updated_at", "deleted_at"},
}

// waktuUTC memindahkan waktu di data lama dari WIB (atau zona lain) ke UTC,
// karena ARVES GO menyimpan semua waktu dalam UTC. Jalankan SEKALI saat
// pindah dari arvemart-nextjs, setelah backup:
//
//	go run . waktu:utc --dari=+07:00 --yakin
func waktuUTC(a *foundation.App, args []string) error {
	offset, yakin := "+07:00", false
	for _, arg := range args {
		switch {
		case strings.HasPrefix(arg, "--dari="):
			offset = strings.TrimPrefix(arg, "--dari=")
		case arg == "--yakin":
			yakin = true
		}
	}
	d, err := parseOffset(offset)
	if err != nil {
		return err
	}
	if !yakin {
		fmt.Println("Perintah ini mengubah semua kolom waktu di data lama. Backup dulu, lalu jalankan lagi dengan --yakin.")
		return nil
	}
	ctx := context.Background()
	dialect := a.DB.Dialect.Name()
	if _, err := a.DB.Exec(ctx, "CREATE TABLE IF NOT EXISTS app_flags (name VARCHAR(100) PRIMARY KEY, done_at VARCHAR(40) NOT NULL)"); err != nil {
		return err
	}
	if done, err := flagDone(ctx, a, "waktu_utc"); err != nil {
		return err
	} else if done {
		return fmt.Errorf("waktu:utc sudah pernah dijalankan; menjalankannya lagi akan menggeser waktu dua kali")
	}
	for table, cols := range timeColumns {
		if err := shiftTable(ctx, a, dialect, table, cols, d); err != nil {
			return fmt.Errorf("%s: %w", table, err)
		}
	}
	if _, err := a.DB.Exec(ctx, "INSERT INTO app_flags (name, done_at) VALUES ('waktu_utc', '"+time.Now().UTC().Format(time.RFC3339)+"')"); err != nil {
		return err
	}
	fmt.Println("Selesai: semua waktu lama sekarang dalam UTC.")
	return nil
}

func flagDone(ctx context.Context, a *foundation.App, name string) (bool, error) {
	rows, err := a.DB.Query(ctx, "SELECT COUNT(*) FROM app_flags WHERE name = '"+name+"'")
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

// parseOffset membaca "+07:00" menjadi durasi 7 jam.
func parseOffset(s string) (time.Duration, error) {
	t, err := time.Parse("-07:00", s)
	if err != nil {
		return 0, fmt.Errorf("--dari harus seperti +07:00, bukan %q", s)
	}
	_, sec := t.Zone()
	return time.Duration(sec) * time.Second, nil
}

// shiftTable menggeser semua kolom waktu satu tabel dalam SATU UPDATE.
// Satu perintah penting: di MySQL kolom updated_at punya ON UPDATE
// CURRENT_TIMESTAMP dan di PostgreSQL ada trigger set_updated_at; bila
// kolom digeser satu per satu, updated_at ikut berubah menjadi waktu
// sekarang. Di MySQL updated_at yang ikut di-SET tidak diubah otomatis; di
// PostgreSQL trigger tabel dimatikan selama UPDATE (dalam transaksi).
func shiftTable(ctx context.Context, a *foundation.App, dialect, table string, cols []string, d time.Duration) error {
	q, err := shiftSQL(dialect, table, cols, d)
	if err != nil {
		return err
	}
	if dialect != "postgres" {
		_, err := a.DB.Exec(ctx, q)
		return err
	}
	return a.DB.Transaction(ctx, func(tx *database.DB) error {
		if _, err := tx.Exec(ctx, `ALTER TABLE "`+table+`" DISABLE TRIGGER USER`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, q); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `ALTER TABLE "`+table+`" ENABLE TRIGGER USER`)
		return err
	})
}

// shiftSQL membuat UPDATE yang mengurangi offset dari semua kolom (NULL
// tetap NULL). Nama tabel dan kolom berasal dari daftar tetap di atas,
// bukan dari input.
func shiftSQL(dialect, table string, cols []string, d time.Duration) (string, error) {
	sec := int64(d / time.Second)
	sets := make([]string, 0, len(cols))
	switch dialect {
	case "mysql", "mariadb":
		for _, c := range cols {
			sets = append(sets, fmt.Sprintf("`%s` = `%s` - INTERVAL %d SECOND", c, c, sec))
		}
		return fmt.Sprintf("UPDATE `%s` SET %s", table, strings.Join(sets, ", ")), nil
	case "postgres":
		for _, c := range cols {
			sets = append(sets, fmt.Sprintf("\"%s\" = \"%s\" - INTERVAL '%d seconds'", c, c, sec))
		}
		return fmt.Sprintf("UPDATE \"%s\" SET %s", table, strings.Join(sets, ", ")), nil
	}
	return "", fmt.Errorf("waktu:utc hanya untuk MySQL, MariaDB dan PostgreSQL, bukan %s", dialect)
}
