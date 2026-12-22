package migrations

import (
	"time"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/database/migrate"
)

// auth.RegisterMigrations membuat tabel user_sessions (perangkat yang
// sedang masuk), dipakai auth.Track. auth.RegisterTwoFactorMigrations membuat
// user_two_factors (verifikasi dua langkah admin).
//
// Perintah lama waktu:utc sudah diganti `arves time:utc`. Bila waktu:utc
// pernah dijalankan (tanda di app_flags), tandanya dipindah ke arves_flags
// supaya time:utc menolak menggeser waktu yang sama dua kali.
func init() {
	auth.RegisterMigrations()
	auth.RegisterTwoFactorMigrations()
	migrate.Register("2026_12_23_000001_tanda_waktu_utc", moveUTCFlag, func(*migrate.Schema) error { return nil })
}

// oldFlag adalah tanda yang ditulis perintah lama waktu:utc.
type oldFlag struct {
	Name string `db:"name"`
}

func (oldFlag) TableName() string { return "app_flags" }

func moveUTCFlag(s *migrate.Schema) error {
	ok, err := s.HasTable("app_flags")
	if err != nil || !ok {
		return err
	}
	n, err := database.For[oldFlag](s.DB).Where("name", "waktu_utc").Count(s.Ctx)
	if err != nil || n == 0 {
		return err
	}
	ok, err = s.HasTable("arves_flags")
	if err != nil {
		return err
	}
	if !ok {
		if err := s.Create("arves_flags", func(t *migrate.Table) {
			t.String("name", 100)
			t.String("done_at", 40)
			t.Unique("name")
		}); err != nil {
			return err
		}
	}
	q := s.DB.Dialect.Quote
	return s.Exec("INSERT INTO " + q("arves_flags") + " (" + q("name") + ", " + q("done_at") + ") VALUES ('utc_times', '" + time.Now().UTC().Format(time.RFC3339) + "')")
}
