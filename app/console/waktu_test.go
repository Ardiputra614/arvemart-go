package console

import (
	"strings"
	"testing"
	"time"
)

func TestParseOffset(t *testing.T) {
	d, err := parseOffset("+07:00")
	if err != nil || d != 7*time.Hour {
		t.Fatalf("got %v %v", d, err)
	}
	if _, err := parseOffset("7"); err == nil {
		t.Fatal("format salah harus ditolak")
	}
}

func TestShiftSQL(t *testing.T) {
	q, _ := shiftSQL("mysql", "transactions", []string{"paid_at", "updated_at"}, 7*time.Hour)
	// satu UPDATE untuk semua kolom: updated_at ikut di-SET sehingga ON
	// UPDATE CURRENT_TIMESTAMP MySQL tidak menimpanya
	if q != "UPDATE `transactions` SET `paid_at` = `paid_at` - INTERVAL 25200 SECOND, `updated_at` = `updated_at` - INTERVAL 25200 SECOND" {
		t.Fatal(q)
	}
	q, _ = shiftSQL("postgres", "users", []string{"created_at"}, 7*time.Hour)
	if !strings.Contains(q, "INTERVAL '25200 seconds'") {
		t.Fatal(q)
	}
	if _, err := shiftSQL("sqlite", "users", []string{"created_at"}, time.Hour); err == nil {
		t.Fatal("sqlite harus ditolak")
	}
	if len(timeColumns["transactions"]) < 5 {
		t.Fatal("kolom waktu transaksi kurang")
	}
}
