package main

import (
	"context"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Sinkron otomatis menyamakan saldo_vip dengan VIP tanpa menghapus potongan
// pesanan yang belum diterima VIP.
func TestSyncSaldoOtomatis(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	tr := e.paidTx(t, s, "08123")
	ctx := context.Background()
	set := func(vals map[string]any) {
		t.Helper()
		if _, err := database.For[models.Transaction](e.app.DB).Where("id", tr.ID).Update(ctx, vals); err != nil {
			t.Fatal(err)
		}
	}
	sync := func() float64 {
		t.Helper()
		if err := e.svc.SyncSaldoOtomatis(ctx); err != nil {
			t.Fatal(err)
		}
		return e.saldo(t)
	}
	harga := e.tx(t, tr.OrderID).PurchasePrice
	set(map[string]any{"digiflazz_sent_at": time.Now().UTC().Add(-time.Hour)})

	// Sudah diterima VIP: saldo VIP sudah berkurang, tidak dipotong lagi.
	if got := sync(); got != 250000 {
		t.Fatalf("diterima VIP: saldo %v", got)
	}
	// Belum sampai ke VIP, menunggu coba ulang: potongannya dipertahankan.
	set(map[string]any{"last_error_code": "VIP_ERROR"})
	if got := sync(); got != 250000-harga {
		t.Fatalf("belum terkirim: saldo %v", got)
	}
	// Sedang dikirim: dilewati.
	set(map[string]any{"last_error_code": toko.CodeVIPCheck, "status_message": "Mengirim pesanan ke provider...",
		"digiflazz_sent_at": time.Now().UTC().Add(-time.Second)})
	if _, err := database.For[models.ProfilAplikasi](e.app.DB).Where("id", ">", 0).Update(ctx, map[string]any{"saldo_vip": 5}); err != nil {
		t.Fatal(err)
	}
	if got := sync(); got != 5 {
		t.Fatalf("sedang dikirim: saldo %v", got)
	}
}
