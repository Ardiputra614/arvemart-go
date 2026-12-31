package main

import (
	"context"
	"testing"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Ganti provider secara manual untuk pesanan yang gagal.
func TestGantiProviderManual(t *testing.T) {
	e, ap := setupAidiPayToko(t)
	s := e.seed(t)
	gameLewatAidiPay(t, e)
	c := pembeli(t, e)
	ctx := context.Background()
	db := e.app.DB
	if r := e.svc.SyncProducts(ctx, toko.SyncPrepaid, "aidipay"); !r.OK {
		t.Fatalf("sync: %+v", r)
	}
	for sku, vals := range map[string]map[string]any{"AP-ML86": {"is_active": true}, "ML86": {"alt_provider": "aidipay", "alt_sku_code": "AP-ML86"}} {
		if _, err := database.For[models.Product](db).Where("buyer_sku_code", sku).Update(ctx, vals); err != nil {
			t.Fatal(err)
		}
	}
	answer := func(code int) {
		ap.mu.Lock()
		ap.code = code
		ap.mu.Unlock()
	}
	topups := func() (int, string) { return ap.last() }
	pay := func() models.Transaction {
		id, _ := e.mtOrder(t, c, s.diamond.ID, s.va.ID, "111")
		ap.mu.Lock()
		ap.paid[deref(e.tx(t, id).AidiPayPayCode)] = true
		ap.mu.Unlock()
		e.apCallback(t, "/v1.0/transfer-va/payment", vaNotice(e.tx(t, id), id), apSecret).AssertOK()
		return e.tx(t, id)
	}
	proses := func(tr models.Transaction) models.Transaction {
		if err := e.svc.ProcessTopup(ctx, tr.ID); err != nil {
			t.Fatal(err)
		}
		return e.tx(t, tr.OrderID)
	}
	ppob := func(tr models.Transaction, ext, status string) {
		e.apCallback(t, "", map[string]any{"event_type": "ppob.transaction.updated", "tx_uuid": "tx-" + ext, "external_id": ext, "status": status}, apSecret)
	}
	ganti := func(tr models.Transaction, yakin bool) models.Transaction {
		if _, _, err := e.svc.GantiProvider(ctx, tr.ID, yakin); err != nil {
			t.Fatalf("ganti provider: %v", err)
		}
		return proses(e.tx(t, tr.OrderID))
	}

	// AidiPay gagal (callback), dialihkan ke VIP, VIP juga menolak.
	tr := pay()
	if tr.Provider != "aidipay" || deref(tr.LastErrorCode) != toko.CodeVIPPending {
		t.Fatalf("menunggu AidiPay: %+v", tr)
	}
	// Pesanan yang sudah diterima provider tidak boleh dipindah.
	if al := e.svc.PilihanAlihan(ctx, tr); al.Tujuan != "" {
		t.Fatalf("pesanan berjalan bisa dipindah: %+v", al)
	}
	if _, _, err := e.svc.GantiProvider(ctx, tr.ID, true); err == nil {
		t.Fatal("pesanan berjalan dipindah")
	}
	e.vipAnswers(vipTolak)
	ppob(tr, tr.OrderID, "FAILED")
	tr = proses(e.tx(t, tr.OrderID))
	if tr.Provider != "vipreseller" || deref(tr.LastErrorCode) != "VIP_FAILED" || tr.SaldoDebitedAt != nil {
		t.Fatalf("VIP menolak: %+v", tr)
	}

	// Admin mengirim lagi lewat AidiPay: external_id baru.
	al := e.svc.PilihanAlihan(ctx, tr)
	if al.Tujuan != "AidiPay" || al.Ingat != "" || al.Halang != "" {
		t.Fatalf("pilihan: %+v", al)
	}
	before, _ := topups()
	tr = ganti(tr, false)
	n, ext := topups()
	if tr.Provider != "aidipay" || tr.BuyerSKUCode != "AP-ML86" || deref(tr.ProviderFallback) != "vipreseller" || n != before+1 || ext != "R1-"+tr.OrderID {
		t.Fatalf("lewat AidiPay: %d %q %+v", n-before, ext, tr)
	}
	// Kabar gagal percobaan lama tidak mengubah kiriman baru.
	ppob(tr, tr.OrderID, "FAILED")
	if now := e.tx(t, tr.OrderID); now.Provider != "aidipay" || deref(now.LastErrorCode) != toko.CodeVIPPending {
		t.Fatalf("kabar lama mengubah pesanan: %+v", now)
	}

	// Saldo AidiPay kurang lalu VIP menolak: admin kembali ke VIP, kabar
	// VIP "diterima" tidak boleh membuat kiriman kedua.
	answer(402)
	tr = pay()
	tr = proses(tr)
	if tr.Provider != "vipreseller" || deref(tr.LastErrorCode) != "VIP_FAILED" {
		t.Fatalf("keduanya menolak: %+v", tr)
	}
	answer(200)
	saldo, orders := e.saldo(t), e.vip.orderCount()
	tr = ganti(tr, false)
	if tr.Provider != "aidipay" || e.saldo(t) != saldo || e.vip.orderCount() != orders {
		t.Fatalf("ke AidiPay: %+v", tr)
	}

	// Jawaban VIP tidak diketahui: harus ditegaskan dulu.
	answer(402)
	e.vipAnswers(`bukan json`)
	tr = proses(pay())
	if deref(tr.LastErrorCode) != toko.CodeVIPCheck {
		t.Fatalf("harus dicek: %+v", tr)
	}
	answer(200)
	al = e.svc.PilihanAlihan(ctx, tr)
	if al.Tujuan != "AidiPay" || al.Ingat == "" {
		t.Fatalf("harus ada peringatan: %+v", al)
	}
	if _, _, err := e.svc.GantiProvider(ctx, tr.ID, false); err == nil {
		t.Fatal("dipindah tanpa penegasan")
	}
	before, _ = topups()
	tr = ganti(tr, true)
	if n, _ := topups(); tr.Provider != "aidipay" || n != before+1 {
		t.Fatalf("setelah ditegaskan: %+v", tr)
	}
	// Berhasil: tidak ada pilihan lagi.
	ppob(tr, tr.OrderID, "SUCCESS")
	tr = e.tx(t, tr.OrderID)
	if tr.DigiflazzStatus != "success" || e.svc.PilihanAlihan(ctx, tr) != (toko.Alihan{}) {
		t.Fatalf("sukses: %+v", tr)
	}

	// Lewat API aplikasi: peringatan butuh yakin dan password.
	answer(402)
	e.vipAnswers(`bukan json`)
	tr = proses(pay())
	answer(200)
	makeAdmin(t, e, "admin@toko.id")
	app := appClient(t, e, appToken(t, e, "admin@toko.id"))
	url := "/api/app/transaksi/" + tr.OrderID + "/ganti-provider"
	app.Get("/api/app/transaksi/"+tr.OrderID).AssertOK().AssertSee(`"switch_to":"AidiPay"`, `"provider":"vipreseller"`)
	app.Get("/api/app/ringkasan").AssertOK().AssertSee(`"aidipay_aktif":false`)
	app.JSON("POST", url, map[string]any{}).AssertStatus(400)
	app.JSON("POST", url, map[string]any{"yakin": true, "password": "salah"}).AssertStatus(400)
	if e.tx(t, tr.OrderID).Provider != "vipreseller" {
		t.Fatal("dipindah tanpa password benar")
	}
	app.JSON("POST", url, map[string]any{"yakin": true, "password": "rahasia1"}).AssertOK()
	if now := e.tx(t, tr.OrderID); now.Provider != "aidipay" {
		t.Fatalf("API: %+v", now)
	}
}
