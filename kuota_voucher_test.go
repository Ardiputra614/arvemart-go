package main

import (
	"context"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Kuota voucher kembali bila pesanannya tidak dibayar sampai batas bayar
// lewat, tanpa bisa dipakai berlipat atau melewati kuota.
func TestVoucherQuotaReturnsWhenUnpaid(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	now := time.Now().UTC()
	v := models.Voucher{Code: "SEKALI", DiscountType: "flat", DiscountValue: 1000, MaxUses: 1,
		ValidFrom: now.Add(-time.Hour), ValidUntil: now.Add(time.Hour), IsActive: true}
	if err := database.For[models.Voucher](e.app.DB).Create(ctx, &v); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"product_id": s.diamond.ID, "product_name": "86", "customer_no": "1",
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID, "voucher_code": "SEKALI", "voucher_discount": 1}
	order := func() string {
		t.Helper()
		var out map[string]any
		e.c.JSON("POST", "/api/create-transaction", body).AssertOK().AssertJSON(&out)
		return out["order_id"].(string)
	}
	used := func(want int, when string) {
		t.Helper()
		if err := e.svc.RapikanKuotaVoucher(ctx); err != nil {
			t.Fatal(err)
		}
		got, err := toko.FindVoucher(ctx, e.app.DB, "SEKALI")
		if err != nil || got.UsedCount != want {
			t.Fatalf("%s: used_count %d, mau %d (%v)", when, got.UsedCount, want, err)
		}
	}
	set := func(id string, vals map[string]any) {
		t.Helper()
		if _, err := e.svc.Transactions().Where("order_id", id).Update(ctx, vals); err != nil {
			t.Fatal(err)
		}
	}
	pay := func(id string) {
		t.Helper()
		if err := e.svc.Settle(ctx, e.tx(t, id), map[string]any{"payment_status": "settlement"}, ""); err != nil {
			t.Fatal(err)
		}
	}

	e.c.Get("/")
	first := order()
	used(1, "pesanan menunggu pembayaran")

	// Ditutup lebih awal: tagihannya masih bisa dibayar, jadi kuota tetap
	// tertahan dan tidak bisa dipakai pesanan kedua.
	e.c.JSON("POST", "/transaction/"+first+"/expire", nil).AssertOK()
	used(1, "expired sebelum batas bayar")
	e.c.JSON("POST", "/api/create-transaction", body).AssertStatus(400).AssertSee("Kuota voucher sudah habis")

	// Batas bayar lewat: kuota kembali sekali saja.
	set(first, map[string]any{"ipaymu_expiry": time.Now().UTC().Add(-2 * time.Hour)})
	used(0, "lewat batas bayar")
	used(0, "jadwal jalan lagi")

	// Dibayar terlambat saat kuota masih ada: dihitung lagi sekali.
	pay(first)
	used(1, "dibayar terlambat")
	used(1, "jadwal jalan lagi sesudah dibayar")

	// Pesanan kedua tidak dibayar, kuotanya diambil pesanan ketiga, lalu yang
	// kedua ternyata dibayar: angka tidak melewati kuota.
	if _, err := e.app.DB.Exec(ctx, "UPDATE vouchers SET used_count = 0 WHERE id = ?", v.ID); err != nil {
		t.Fatal(err)
	}
	second := order()
	set(second, map[string]any{"ipaymu_expiry": time.Now().UTC().Add(-2 * time.Hour)})
	if err := e.svc.ExpireOverdue(ctx); err != nil {
		t.Fatal(err)
	}
	used(0, "kedaluwarsa oleh jadwal")
	third := order()
	used(1, "kuota dipakai pesanan ketiga")
	pay(second)
	used(1, "pesanan kedua dibayar sesudah kuota habis")

	// Pesanan yang sudah lunas tidak pernah dikembalikan.
	pay(third)
	set(third, map[string]any{"ipaymu_expiry": time.Now().UTC().Add(-2 * time.Hour)})
	used(1, "lunas")

	// Gateway tanpa batas bayar: dikembalikan sesudah 48 jam.
	if _, err := e.app.DB.Exec(ctx, "UPDATE vouchers SET used_count = 0 WHERE id = ?", v.ID); err != nil {
		t.Fatal(err)
	}
	fourth := order()
	set(fourth, map[string]any{"ipaymu_expiry": nil})
	used(1, "tanpa batas bayar, masih baru")
	set(fourth, map[string]any{"created_at": time.Now().UTC().Add(-49 * time.Hour)})
	used(0, "tanpa batas bayar, sudah 49 jam")
}
