package migrations

import (
	"github.com/Ardiputra614/arves-go/database/migrate"
)

// Kolom transactions.voucher_held: TRUE selama pesanan ini memakai satu kuota
// voucher, FALSE setelah kuotanya dikembalikan karena tidak dibayar. Pesanan
// lama dibiarkan kosong, jadi angka voucher yang sudah ada tidak berubah.

func init() {
	migrate.Register("2027_01_01_000001_kuota_voucher", kuotaVoucherUp, kuotaVoucherDown)
}

func kuotaVoucherUp(s *migrate.Schema) error {
	ok, err := s.HasColumn("transactions", "voucher_held")
	if err != nil || ok {
		return err
	}
	q := s.DB.Dialect.Quote
	return s.Exec("ALTER TABLE " + q("transactions") + " ADD COLUMN " + q("voucher_held") + " BOOLEAN NULL")
}

func kuotaVoucherDown(s *migrate.Schema) error {
	ok, err := s.HasColumn("transactions", "voucher_held")
	if err != nil || !ok {
		return err
	}
	q := s.DB.Dialect.Quote
	return s.Exec("ALTER TABLE " + q("transactions") + " DROP COLUMN " + q("voucher_held"))
}
