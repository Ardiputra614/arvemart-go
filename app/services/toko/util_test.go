package toko

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"arvemart-go/app/models"
)

func TestMasks(t *testing.T) {
	if MaskCustomerNo("08123456789") != "********789" || MaskCustomerNo("12") != "12" {
		t.Fatal("MaskCustomerNo salah")
	}
	if got := MaskOrderID("ORD-17978044849258"); !strings.HasPrefix(got, "OR") || !strings.HasSuffix(got, "258") || strings.Contains(got, "1797804484") {
		t.Fatalf("MaskOrderID = %q", got)
	}
	if MaskAmount(21140) != "IDR 21xxx" || MaskAmount(9) != "IDR 9" {
		t.Fatal("MaskAmount salah")
	}
}

func TestIDsAndText(t *testing.T) {
	id := NewOrderID(time.Unix(1700000000, 0))
	if !regexp.MustCompile(`^ORD-1700000000\d{4}$`).MatchString(id) {
		t.Fatalf("NewOrderID = %q", id)
	}
	if !regexp.MustCompile(`^ORD-1-[A-Z0-9]{6}$`).MatchString(ProviderTrxID("ORD-1")) {
		t.Fatal("ProviderTrxID salah")
	}
	if *TruncateErrorCode("VIP_PENDING_X") != "VIP_PENDIN" || TruncateErrorCode("") != nil {
		t.Fatal("TruncateErrorCode salah")
	}
	if len([]rune(TruncateStatusMessage(strings.Repeat("é", 300)))) != 255 {
		t.Fatal("TruncateStatusMessage salah")
	}
	if Slug("  Mobile Legends: 86 Diamonds! ") != "mobile-legends-86-diamonds" {
		t.Fatal("Slug salah")
	}
	if ErrorDescription("CUTOFF") == "Kesalahan tidak diketahui" || ErrorDescription("??") != "Kesalahan tidak diketahui" {
		t.Fatal("ErrorDescription salah")
	}
	if FormatIndoDateTime(time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC), Jakarta) != "20-12-2026 17:00:00" {
		t.Fatal("waktu harus tampil dalam WIB")
	}
}

func TestPaymentFee(t *testing.T) {
	cases := []struct {
		m    models.PaymentMethod
		want float64
	}{
		{models.PaymentMethod{FeeType: "flat", NominalFee: 4000}, 4000},
		{models.PaymentMethod{FeeType: "percentage", PercentageFee: 0.7}, 140},
		{models.PaymentMethod{FeeType: "mixed", NominalFee: 500, PercentageFee: 1.5}, 800},
	}
	for _, c := range cases {
		if got := PaymentFee(c.m, 20000); got != c.want {
			t.Errorf("PaymentFee(%s) = %v, ingin %v", c.m.FeeType, got, c.want)
		}
	}
}

func TestStoredCodesFitColumn(t *testing.T) {
	// last_error_code VARCHAR(10): PostgreSQL menolak nilai yang lebih panjang.
	if len(CodeVIPPending) > 10 {
		t.Fatal("CodeVIPPending melebihi 10 karakter")
	}
	if ErrorDescription(CodeVIPPending) != "Pesanan sedang diproses VipReseller" || PageErrorDescription(CodeVIPPending) != "Transaksi sedang diproses VIP-Reseller" {
		t.Fatal("kode terpotong tidak dikenali")
	}
}
