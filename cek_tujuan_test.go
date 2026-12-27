package main

import (
	"strings"
	"testing"
)

// Tombol "WA pembeli: cek nomor": hanya untuk pesanan yang ditolak VIP, sekali
// per pesanan, tanpa menyebut refund.
func TestAdminWACekNomor(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	admin, _ := adminClient(t, e)
	makeAdmin(t, e, "hp@toko.id")
	app := appClient(t, e, appToken(t, e, "hp@toko.id"))

	// Belum ditolak VIP: tombol tidak ada dan permintaan ditolak.
	running := e.paidTx(t, s, "888")
	e.svc.Wait()
	app.Get("/api/app/transaksi/" + running.OrderID).AssertOK().AssertSee(`"ask_buyer":false`)
	app.JSON("POST", "/api/app/transaksi/"+running.OrderID+"/wa-cek-nomor", map[string]any{}).AssertStatus(409)

	e.vip.mu.Lock()
	e.vip.orderResp = `{"result":false,"message":"Transaksi Gagal"}`
	e.vip.mu.Unlock()
	tr := e.paidTx(t, s, "889")
	e.svc.Wait()
	if len(e.wa.find("PESANAN BELUM BERHASIL")) != 0 {
		t.Fatal("alasan tidak jelas tidak boleh di-WA otomatis")
	}
	app.Get("/api/app/transaksi/" + tr.OrderID).AssertOK().AssertSee(`"ask_buyer":true`)
	admin.Get("/admin/transaction/" + tr.OrderID).AssertOK().AssertSee("WA pembeli: cek nomor")

	path := "/api/app/transaksi/" + tr.OrderID + "/wa-cek-nomor"
	app.JSON("POST", path, map[string]any{}).AssertOK().AssertSee("dikirim ke pembeli")
	m := e.wa.find("PESANAN BELUM BERHASIL")
	if len(m) != 1 || m[0]["ref"] != "arvemart:"+tr.OrderID+":cek-tujuan" || strings.Contains(strings.ToLower(m[0]["text"]), "refund") {
		t.Fatalf("WA cek nomor: %v", m)
	}
	// Tekan lagi tidak mengirim lagi.
	app.JSON("POST", path, map[string]any{}).AssertStatus(409).AssertSee("sudah dikirim")
	if n := len(e.wa.find("PESANAN BELUM BERHASIL")); n != 1 {
		t.Fatalf("terkirim %d kali", n)
	}
	app.Get("/api/app/transaksi/" + tr.OrderID).AssertOK().AssertSee(`"ask_buyer":false`)
	admin.Get("/admin/transaction/"+tr.OrderID).AssertOK().
		AssertSee("sudah dikirim ke pembeli", "WA cek nomor dikirim ke pembeli").AssertDontSee("WA pembeli: cek nomor")

	// Kiriman otomatis (alasan menyebut nomor salah) ikut tercatat.
	e.vip.mu.Lock()
	e.vip.orderResp = `{"result":false,"message":"Nomor tujuan salah"}`
	e.vip.mu.Unlock()
	auto := e.paidTx(t, s, "890")
	e.svc.Wait()
	app.Get("/api/app/transaksi/" + auto.OrderID).AssertOK().AssertSee(`"ask_buyer":false`)
	admin.Get("/admin/transaction/"+auto.OrderID).AssertOK().AssertSee("Otomatis", "WA cek nomor dikirim ke pembeli")
}
