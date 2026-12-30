package migrations

import "github.com/Ardiputra614/arves-go/database/migrate"

// Produk game AidiPay dulu masuk nonaktif. Sekali jalan: aktifkan baris itu,
// kecuali yang pernah diubah admin lewat saklar aplikasi (tercatat di
// audit_logs). Status dari AidiPay (kosong atau gangguan) tidak disentuh.
func init() {
	migrate.Register("2026_12_30_000001_aktifkan_game_aidipay",
		func(s *migrate.Schema) error {
			// MySQL menolak CAST ke CHAR (beda collation), jadi di sana
			// dibandingkan sebagai angka.
			sama := "a.target_id = CAST(products.id AS TEXT)"
			if dialect(s) == "mysql" {
				sama = "CAST(a.target_id AS UNSIGNED) = products.id"
			}
			return s.Exec("UPDATE products SET is_active = TRUE " +
				"WHERE provider = 'aidipay' AND product_type = 'gamefeature' AND is_active = FALSE " +
				"AND NOT EXISTS (SELECT 1 FROM audit_logs a WHERE a.action = 'product.toggle' " +
				"AND a.target_type = 'product' AND " + sama + ")")
		},
		// Tidak bisa dibedakan lagi mana yang tadinya nonaktif.
		func(*migrate.Schema) error { return nil })
}
