package migrations

import "github.com/Ardiputra614/arves-go/database/migrate"

// Catatan penggabungan layanan, untuk link lama, ulasan dan pembatalan.
func init() {
	migrate.Register("2026_12_25_000002_gabung_layanan",
		func(s *migrate.Schema) error {
			if ok, err := s.HasTable("service_merges"); err != nil || ok {
				return err
			}
			return s.Create("service_merges", func(t *migrate.Table) {
				t.ID()
				t.BigInteger("source_id").Unique()
				t.BigInteger("target_id")
				t.String("old_name", 255)
				t.String("new_name", 255)
				t.Text("moved")
				t.Timestamps()
				t.Index("target_id")
			})
		},
		func(s *migrate.Schema) error { return s.Drop("service_merges") })
}
