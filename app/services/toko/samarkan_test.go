package toko

import (
	"strings"
	"testing"

	"arvemart-go/app/models"
)

func TestSamarkan(t *testing.T) {
	nama := "Budi Santoso"
	tx := models.Transaction{CustomerNo: "81234567 (2001)", WaPembeli: "6281234567890", CustomerName: &nama}
	got := samarkan(tx, "tujuan 81234567 zona 2001, WA 6281234567890 (Budi Santoso) ditolak")
	for _, bocor := range []string{"81234567", "2001", "6281234567890", "Budi"} {
		if strings.Contains(got, bocor) {
			t.Fatalf("masih ada %q di %q", bocor, got)
		}
	}
	if !strings.Contains(got, "ditolak") {
		t.Fatalf("pesan provider hilang: %q", got)
	}
}
