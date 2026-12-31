package migrations

import "github.com/Ardiputra614/arves-go/database/migrate"

// Provider utama dan cadangan per kategori (Admin > Provider per kategori).
// Tabel kosong berarti bawaan: game, sosmed dan aplikasi VIP; pulsa, data,
// token PLN dan e-wallet AidiPay dengan cadangan VIP.
func init() {
	migrate.Register("2026_12_31_000002_provider_kategori",
		func(s *migrate.Schema) error {
			if ok, err := s.HasTable("provider_kategori"); err != nil || ok {
				return err
			}
			return s.Create("provider_kategori", func(t *migrate.Table) {
				t.ID()
				t.String("jenis", 20).Unique()
				t.String("utama", 30)
				t.String("cadangan", 30)
				t.Timestamps()
			})
		},
		func(s *migrate.Schema) error { return s.Drop("provider_kategori") })
}
