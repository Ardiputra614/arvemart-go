package main

import (
	"context"
	"testing"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/vip"
)

// Admin menetapkan pesanan tertahan sebagai gagal atau berhasil: wajib alasan
// dan password, tercatat, dan kabar VIP belakangan tidak mengirim ulang.
func TestAdminUbahStatusPesanan(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	admin, _ := adminClient(t, e)
	makeAdmin(t, e, "hp@toko.id")
	app := appClient(t, e, appToken(t, e, "hp@toko.id"))

	belum := e.pendingTx(t, s, "1")
	tr := e.paidTx(t, s, "2") // diterima VIP, menunggu callback
	if tr.SaldoDebitedAt == nil || e.saldo(t) != 81000 {
		t.Fatalf("persiapan: %+v saldo %v", tr, e.saldo(t))
	}
	path := "/api/app/transaksi/" + tr.OrderID + "/status"
	body := map[string]any{"status": "failed", "alasan": "Ditolak di dashboard VIP", "password": "salah123"}
	app.JSON("POST", path, body).AssertStatus(400).AssertSee("Password salah")
	app.JSON("POST", path, map[string]any{"status": "failed", "alasan": "x", "password": "rahasia1"}).AssertStatus(400)
	app.JSON("POST", path, map[string]any{"status": "Sukses", "alasan": "Ditolak di dashboard VIP", "password": "rahasia1"}).AssertStatus(400)
	app.JSON("POST", "/api/app/transaksi/"+belum.OrderID+"/status",
		map[string]any{"status": "success", "alasan": "Sudah dibayar tunai", "password": "rahasia1"}).AssertStatus(409).AssertSee("belum lunas")
	if got := e.tx(t, tr.OrderID); got.DigiflazzStatus != tr.DigiflazzStatus || e.saldo(t) != 81000 {
		t.Fatalf("berubah padahal ditolak: %+v", got)
	}

	body["password"] = "rahasia1"
	app.JSON("POST", path, body).AssertOK().AssertSee("tidak dikembalikan otomatis")
	got := e.tx(t, tr.OrderID)
	if got.DigiflazzStatus != "failed" || got.PaymentStatus != "settlement" || got.SaldoDebitedAt != nil || e.saldo(t) != 100000 {
		t.Fatalf("gagal manual: %+v saldo %v", got, e.saldo(t))
	}
	app.JSON("POST", path, body).AssertStatus(409).AssertSee("sudah final")
	// Kabar gagal dari VIP belakangan tidak menghidupkan dan mengirim ulang.
	orders := e.vip.orderCount()
	if err := e.svc.ApplyProviderStatus(ctx, got, vip.OrderData{Status: "error", Note: "gagal"}); err != nil {
		t.Fatal(err)
	}
	if e.tx(t, tr.OrderID).DigiflazzStatus != "failed" || e.vip.orderCount() != orders {
		t.Fatalf("hidup lagi: %+v", e.tx(t, tr.OrderID))
	}
	logs, err := database.For[models.AuditLog](e.app.DB).Where("action", "transaction.set_status").Get(ctx)
	if err != nil || len(logs) != 1 || logs[0].UserID == nil || logs[0].TargetID != tr.OrderID {
		t.Fatalf("audit: %+v %v", logs, err)
	}
	admin.Get("/admin/transaction/"+tr.OrderID).AssertOK().AssertSee("Ditandai gagal: Ditolak di dashboard VIP", "Budi")

	// Lewat halaman web: tandai berhasil dengan serial number.
	lain := e.paidTx(t, s, "3")
	admin.Get("/admin/transaction/"+lain.OrderID).AssertOK().AssertSee("Simpan status", "Password akun kamu")
	admin.Post("/admin/transaction/"+lain.OrderID+"/status", map[string]string{"status": "success", "alasan": "Sukses di dashboard VIP",
		"serial_number": "SN-99", "password": "rahasia1"}).AssertStatus(303)
	ok := e.tx(t, lain.OrderID)
	if ok.DigiflazzStatus != "success" || deref(ok.SerialNumber) != "SN-99" || ok.NextRetryAt != nil {
		t.Fatalf("berhasil manual: %+v", ok)
	}
}

// Tebakan password dibatasi.
func TestAdminUbahStatusBatasPassword(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	makeAdmin(t, e, "hp@toko.id")
	app := appClient(t, e, appToken(t, e, "hp@toko.id"))
	tr := e.paidTx(t, s, "1")
	body := map[string]any{"status": "failed", "alasan": "Coba-coba saja", "password": "salah123"}
	for range 20 {
		if app.JSON("POST", "/api/app/transaksi/"+tr.OrderID+"/status", body).Code == 429 {
			return
		}
	}
	t.Fatal("tebakan password tidak dibatasi")
}

// Callback hilang: pembayaran dicek ulang ke gateway, tidak diketik.
func TestAdminCekUlangPembayaran(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	makeAdmin(t, e, "hp@toko.id")
	app := appClient(t, e, appToken(t, e, "hp@toko.id"))
	a := e.pendingTx(t, s, "1")
	b := e.pendingTx(t, s, "2")
	trx := deref(a.IpaymuSessionID)
	e.ip.mu.Lock()
	e.ip.status[trx] = 1
	e.ip.mu.Unlock()

	// Transaksi milik pesanan lain tidak bisa dipakai melunasi.
	app.JSON("POST", "/api/app/transaksi/"+b.OrderID+"/cek-bayar", map[string]any{"ipaymu_trx": trx}).AssertStatus(400)
	if e.tx(t, b.OrderID).PaymentStatus != "pending" {
		t.Fatal("pesanan lain ikut lunas")
	}
	app.JSON("POST", "/api/app/transaksi/"+a.OrderID+"/cek-bayar", map[string]any{"ipaymu_trx": trx}).AssertOK().AssertSee("lunas")
	got := e.tx(t, a.OrderID)
	if got.PaymentStatus != "settlement" || got.SaldoDebitedAt == nil || got.PaidAt == nil {
		t.Fatalf("setelah cek ulang: %+v", got)
	}
}
