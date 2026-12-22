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
	q, _ := shiftSQL("mysql", "transactions", "paid_at", 7*time.Hour)
	if !strings.Contains(q, "INTERVAL 25200 SECOND") {
		t.Fatal(q)
	}
	q, _ = shiftSQL("postgres", "users", "created_at", 7*time.Hour)
	if !strings.Contains(q, "INTERVAL '25200 seconds'") {
		t.Fatal(q)
	}
	if _, err := shiftSQL("sqlite", "users", "created_at", time.Hour); err == nil {
		t.Fatal("sqlite harus ditolak")
	}
	if len(timeColumns["transactions"]) < 5 {
		t.Fatal("kolom waktu transaksi kurang")
	}
}
