package migrations

import "github.com/Ardiputra614/arves-go/database/migrate"

// Notifikasi push ke aplikasi admin (Firebase): pengaturan yang diunggah
// admin, HP yang terdaftar dan kejadian yang sudah dikirim.
func init() {
	migrate.Register("2026_12_23_000003_notifikasi_hp",
		func(s *migrate.Schema) error {
			if ok, err := s.HasTable("push_settings"); err != nil || ok {
				return err
			}
			if err := s.Create("push_settings", func(t *migrate.Table) {
				t.ID()
				t.String("project_id", 64)
				t.Text("client_config")
				t.Text("credentials") // terenkripsi dengan APP_KEY
				t.BigInteger("saldo_min")
				t.Float("last_saldo")
				t.Boolean("low_sent")
				t.DateTime("enabled_at")
				t.Timestamps()
			}); err != nil {
				return err
			}
			if err := s.Create("push_devices", func(t *migrate.Table) {
				t.ID()
				t.BigInteger("user_id")
				t.BigInteger("api_token_id").Unique()
				t.Text("fcm_token")
				t.Boolean("pesanan")
				t.Boolean("gagal")
				t.Boolean("saldo")
				t.Timestamps()
			}); err != nil {
				return err
			}
			return s.Create("push_sent", func(t *migrate.Table) {
				t.ID()
				t.String("event_key", 100).Unique()
				t.DateTime("created_at")
			})
		},
		func(s *migrate.Schema) error {
			for _, name := range []string{"push_sent", "push_devices", "push_settings"} {
				if err := s.Drop(name); err != nil {
					return err
				}
			}
			return nil
		})
}
