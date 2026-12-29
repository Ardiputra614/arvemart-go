package toko

import (
	"strings"
	"testing"

	"arvemart-go/app/models"
)

// Nama nyata dari katalog: AidiPay "SALDO SHOPEE PAY 100K", VIP "SHOPEE PAY 100.000".
func TestKunciBarangBedaTulisNominal(t *testing.T) {
	kunci := func(brand, name string) (string, bool) {
		return KunciBarang(models.Product{ProductType: SyncPrepaid, Category: "E-Money", Type: "Umum", Brand: brand, ProductName: name})
	}
	vip, ok := kunci("SHOPEE PAY", "SHOPEE PAY 100.000")
	if !ok {
		t.Fatal("VIP tidak berkunci")
	}
	for _, brand := range []string{"SHOPEEPAY", "SHOPEE PAY"} {
		for _, name := range []string{"SALDO SHOPEE PAY 100K", "Saldo ShopeePay 100.000", "SALDO SHOPEE PAY 100 K", "SHOPEE PAY 100RB"} {
			if k, ok := kunci(brand, name); !ok || k != vip {
				t.Errorf("%s / %s = %q %v, mau %q", brand, name, k, ok, vip)
			}
		}
	}
	// Nominal atau barang lain tidak boleh dipasangkan.
	for _, name := range []string{"SALDO SHOPEE PAY 10K", "SALDO SHOPEE PAY 1.000.000", "SALDO SHOPEE PAY DRIVER 100K", "SALDO SHOPEE PAY ADMIN 100K"} {
		if k, ok := kunci("SHOPEEPAY", name); ok && k == vip {
			t.Errorf("%s tidak boleh sama dengan %s", name, vip)
		}
	}
	if k, ok := kunci("DANA", "SALDO DANA 100K"); !ok || k == vip {
		t.Errorf("DANA = %q %v", k, ok)
	}
}

func TestPesanTagihan(t *testing.T) {
	for in, want := range map[string]string{
		"penyedia layanan inquiry failed rc=03: ID Pelanggan tidak terdaftar": "Nomor pelanggan tidak ditemukan. Periksa nomornya, dan pastikan wilayah atau produknya benar.",
		"penyedia layanan inquiry failed rc=68: timeout":                      "Tagihan belum bisa dicek, coba lagi nanti",
		"Product code tidak ditemukan":                                        "Tagihan belum bisa dicek, coba lagi nanti",
		"Tagihan sudah terbayar":                                              "Tagihan sudah terbayar",
	} {
		if got := pesanTagihan(in); got != want {
			t.Errorf("%q = %q", in, got)
		}
	}
}

func TestVisibleMethodsAidiPay(t *testing.T) {
	rows := []models.PaymentMethod{{Code: "qris"}, {Code: "gopay"}, {Code: "BANK_BRI"}, {Code: "dana"}, {Code: "alfamart"}}
	codes := func() string {
		var out []string
		for _, m := range VisibleMethods(rows) {
			out = append(out, m.Code)
		}
		return strings.Join(out, ",")
	}
	t.Setenv("PAYMENT_GATEWAY", "aidipay")
	if got := codes(); got != "qris,BANK_BRI,dana" {
		t.Errorf("aidipay: %s", got)
	}
	t.Setenv("PAYMENT_GATEWAY", "tripay")
	if got := codes(); got != "qris,gopay,BANK_BRI,dana,alfamart" {
		t.Errorf("tripay: %s", got)
	}
}
