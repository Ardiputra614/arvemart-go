package controllers

import (
	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Yang dikirim API toko ke pembeli ditulis di sini sebagai daftar yang boleh
// (bukan daftar yang dilarang), supaya kolom baru di tabel tidak ikut terkirim
// tanpa disengaja. Harga modal, keuntungan, provider, penjual, kode SKU dan
// jawaban mentah provider tidak pernah dikirim.
var (
	kolomProduk = []string{"id", "created_at", "updated_at", "product_name", "slug", "category", "brand", "type",
		"product_type", "selling_price", "min_quantity", "max_quantity", "unlimited_stock", "multi",
		"start_cut_off", "end_cut_off", "cut_off_manual", "description", "is_active", "gangguan"}
	kolomPasca = []string{"id", "created_at", "updated_at", "product_name", "slug", "category", "brand", "type",
		"product_type", "selling_price", "admin", "start_cut_off", "end_cut_off", "desc"}
	// kolomPesanan boleh dilihat siapa saja yang tahu order id.
	kolomPesanan = []string{"id", "order_id", "product_id", "product_name", "product_type", "category_id", "category_name",
		"customer_no", "quantity", "partial_count", "partial_remain", "gross_amount", "selling_price", "fee",
		"application_fee", "voucher_code", "voucher_discount", "payment_type", "payment_method_name",
		"payment_method_code", "payment_status", "digiflazz_status", "next_retry_at", "paid_at", "refunded_at",
		"created_at", "updated_at",
		"ipaymu_payment_url", "ipaymu_reference", "ipaymu_va", "ipaymu_qr_string", "ipaymu_expiry",
		"tripay_method", "tripay_payment_url", "tripay_pay_code", "tripay_qr_string", "tripay_expiry",
		"aidipay_payment_url", "aidipay_pay_code", "aidipay_qr_string", "aidipay_expiry"}
	// kolomPemilik ditambahkan hanya untuk pemilik pesanan.
	kolomPemilik = []string{"user_id", "customer_name", "wa_pembeli", "email", "serial_number",
		"midtrans_payment_url", "midtrans_va", "midtrans_qr_string", "midtrans_expiry"}
)

// hanya menyalin kolom yang ada di daftar.
func hanya(m map[string]any, daftar ...[]string) map[string]any {
	out := map[string]any{}
	for _, kolom := range daftar {
		for _, k := range kolom {
			if v, ok := m[k]; ok {
				out[k] = v
			}
		}
	}
	return out
}

// pesananPemilik adalah transaksi untuk pembelinya sendiri.
func pesananPemilik(t models.Transaction) map[string]any {
	return hanya(txMap(t), kolomPesanan, kolomPemilik)
}

// pesananUntuk: admin melihat semua kolom, pembeli hanya kolomnya.
func pesananUntuk(u *models.User, t models.Transaction) map[string]any {
	if u != nil && u.IsAdmin() {
		return txMap(t)
	}
	return pesananPemilik(t)
}

// publicTx adalah transaksi untuk pengunjung yang hanya tahu order id:
// status, nominal dan cara bayar, tanpa data pribadi; nomor tujuan disamarkan.
func publicTx(t models.Transaction) map[string]any {
	m := hanya(txMap(t), kolomPesanan)
	m["customer_no"] = toko.MaskCustomerNo(t.CustomerNo)
	return m
}

// layananPublik adalah layanan tanpa nama provider (aidipay_zona).
func layananPublik(s models.Service) map[string]any {
	m := toMap(s)
	delete(m, "aidipay_zona")
	return m
}
