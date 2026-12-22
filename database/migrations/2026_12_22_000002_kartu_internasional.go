package migrations

import (
	"fmt"

	"github.com/Ardiputra614/arves-go/database/migrate"
)

// Metode bayar untuk pembeli luar negeri: kartu kredit/debit internasional
// lewat Midtrans (jenis "kartu_internasional"). Baris hanya ditambah bila
// belum ada metode berjenis itu; metode ini otomatis disembunyikan selama
// MIDTRANS_SERVER_KEY kosong. Biaya bisa diubah di admin > Payment Method.

func init() {
	migrate.Register("2026_12_22_000002_kartu_internasional", kartuUp, kartuDown)
}

func kartuUp(s *migrate.Schema) error {
	if has, err := count(s.Ctx, s.DB, "SELECT COUNT(*) FROM payment_methods WHERE type = 'kartu_internasional' OR code = 'card_intl'"); err != nil || has {
		return err
	}
	ph := func(n int) string {
		if dialect(s) == "postgres" {
			return fmt.Sprintf("$%d", n)
		}
		return "?"
	}
	q := "INSERT INTO payment_methods (name, code, type, nominal_fee, percentage_fee, fee_type, sort_order, is_active) VALUES (" +
		ph(1) + ", " + ph(2) + ", " + ph(3) + ", " + ph(4) + ", " + ph(5) + ", " + ph(6) + ", " + ph(7) + ", " + ph(8) + ")"
	_, err := s.DB.Exec(s.Ctx, q, "Kartu Kredit/Debit Internasional (Visa, Mastercard, JCB, Amex)", "card_intl", "kartu_internasional", 2000, 2.9, "mixed", 900, true)
	return err
}

func kartuDown(s *migrate.Schema) error {
	return s.Exec("DELETE FROM payment_methods WHERE code = 'card_intl' AND type = 'kartu_internasional'")
}
