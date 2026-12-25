package migrations

import "github.com/Ardiputra614/arves-go/database/migrate"

// Ulasan bintang per layanan. Satu transaksi sukses paling banyak satu
// ulasan; admin hanya bisa menyembunyikan.
func init() {
	migrate.Register("2026_12_25_000001_ulasan_layanan",
		func(s *migrate.Schema) error {
			if ok, err := s.HasTable("service_reviews"); err != nil || ok {
				return err
			}
			return s.Create("service_reviews", func(t *migrate.Table) {
				t.ID()
				t.BigInteger("service_id")
				t.BigInteger("transaction_id").Unique()
				t.String("name", 100)
				t.Integer("rating")
				t.Text("comment")
				t.Boolean("is_hidden")
				t.Timestamps()
				t.Index("service_id", "is_hidden")
			})
		},
		func(s *migrate.Schema) error { return s.Drop("service_reviews") })
}
