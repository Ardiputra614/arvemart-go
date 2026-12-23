package migrations

import "github.com/Ardiputra614/arves-go/database/migrate"

// Tabel api_tokens ARVES GO, dipakai aplikasi Android admin (login dengan
// token yang bisa dicabut). Bentuknya sama dengan migrasi `arves make:auth`,
// tanpa foreign key karena tipe users.id di database lama bisa berbeda.
func init() {
	migrate.Register("2026_12_23_000002_token_aplikasi",
		func(s *migrate.Schema) error {
			if ok, err := s.HasTable("api_tokens"); err != nil || ok {
				return err
			}
			return s.Create("api_tokens", func(t *migrate.Table) {
				t.ID()
				t.BigInteger("user_id").Index()
				t.String("name", 120)
				t.String("token_hash", 64).Unique()
				t.Text("scopes").Nullable()
				t.String("tenant", 64).Nullable()
				t.DateTime("last_used_at").Nullable()
				t.DateTime("expires_at").Nullable()
				t.Timestamps()
			})
		},
		func(s *migrate.Schema) error { return s.Drop("api_tokens") })
}
