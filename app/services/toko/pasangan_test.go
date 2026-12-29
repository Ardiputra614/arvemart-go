package toko

import (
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
