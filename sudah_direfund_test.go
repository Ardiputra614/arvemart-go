package main

import (
	"context"
	"strings"
	"testing"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// Pesanan gagal yang uangnya sudah dikembalikan ditandai admin dengan
// password, keluar dari Perlu aksi, dan tidak bisa dikirim lagi.
func TestAdminSudahDirefund(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	admin, _ := adminClient(t, e)
	makeAdmin(t, e, "hp@toko.id")
	app := appClient(t, e, appToken(t, e, "hp@toko.id"))
	tr := e.paidTx(t, s, "1")
	path := "/api/app/transaksi/" + tr.OrderID + "/refund"
	body := map[string]any{"alasan": "Transfer DANA 26 Des", "password": "rahasia1"}

	// Masih berjalan: harus ditandai gagal dulu.
	app.JSON("POST", path, body).AssertStatus(409).AssertSee("Gagal dulu")
	app.JSON("POST", "/api/app/transaksi/"+tr.OrderID+"/status",
		map[string]any{"status": "failed", "alasan": "Ditolak di dashboard VIP", "password": "rahasia1"}).AssertOK()
	app.Get("/api/app/ringkasan").AssertOK().AssertSee(tr.OrderID)
	app.Get("/api/app/transaksi/" + tr.OrderID).AssertOK().AssertSee(`"refund":true`)
	admin.Get("/admin/transaction/" + tr.OrderID).AssertOK().AssertSee("Sudah direfund")

	app.JSON("POST", path, map[string]any{"alasan": "Transfer DANA 26 Des", "password": "salah123"}).AssertStatus(400).AssertSee("Password salah")
	app.JSON("POST", path, map[string]any{"alasan": "x", "password": "rahasia1"}).AssertStatus(400)
	if e.tx(t, tr.OrderID).RefundedAt != nil {
		t.Fatal("ditandai padahal ditolak")
	}
	saldo, orders := e.saldo(t), e.vip.orderCount()
	app.JSON("POST", path, body).AssertOK().AssertSee("sudah direfund")
	got := e.tx(t, tr.OrderID)
	if got.RefundedAt == nil || got.DigiflazzStatus != "failed" || got.PaymentStatus != "settlement" || e.saldo(t) != saldo {
		t.Fatalf("setelah ditandai: %+v saldo %v", got, e.saldo(t))
	}
	app.JSON("POST", path, body).AssertStatus(409).AssertSee("sudah ditandai")

	// Keluar dari Perlu aksi dan notifikasi.
	for _, url := range []string{"/api/app/ringkasan", "/api/app/notifikasi?sejak=2020-01-01T00:00:00Z"} {
		var out struct {
			Problems []map[string]any `json:"problems"`
		}
		app.Get(url).AssertOK().AssertJSON(&out)
		if len(out.Problems) != 0 {
			t.Fatalf("%s: %+v", url, out.Problems)
		}
	}
	// Tidak bisa dikirim ulang lewat mana pun.
	app.JSON("POST", "/api/app/transaksi/"+tr.OrderID+"/ganti-nomor", map[string]any{"customer_no": "99999|1234"}).AssertStatus(409)
	if err := e.svc.ProcessTopup(ctx, got.ID); err != nil {
		t.Fatal(err)
	}
	if e.vip.orderCount() != orders {
		t.Fatal("dikirim lagi setelah direfund")
	}

	logs, err := database.For[models.AuditLog](e.app.DB).Where("action", "transaction.mark_refunded").Get(ctx)
	if err != nil || len(logs) != 1 || logs[0].UserID == nil || !strings.Contains(deref(logs[0].Metadata), "Transfer DANA") {
		t.Fatalf("audit: %+v %v", logs, err)
	}
	admin.Get("/admin/transaction/"+tr.OrderID).AssertOK().AssertSee("Dana dikembalikan", "Ditandai sudah direfund: Transfer DANA 26 Des", "Budi")
}
