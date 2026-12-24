package main

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/Ardiputra614/arves-go/arvestest"

	"arvemart-go/app/services/toko"
)

// Perbaikan data pesanan lalu proses ulang: uang asli, jadi yang diuji di
// sini terutama kapan pesanan TIDAK boleh dikirim lagi.

const (
	vipTolak  = `{"result":false,"message":"Data tidak valid"}`
	vipTerima = `{"result":true,"message":"ok","data":{"trxid":"VIP-NEW","status":"waiting"}}`
)

func (e *tokoEnv) vipAnswers(resp string) {
	e.vip.mu.Lock()
	e.vip.orderResp = resp
	e.vip.mu.Unlock()
}

func (e *tokoEnv) setTx(t *testing.T, id int64, vals map[string]any) {
	t.Helper()
	if _, err := e.svc.Transactions().Where("id", id).Update(context.Background(), vals); err != nil {
		t.Fatal(err)
	}
}

func TestPerbaikiDataPesananDitolak(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	e.vipAnswers(vipTolak)
	tr := e.paidTx(t, s, "123|99")
	e.setTx(t, tr.ID, map[string]any{"product_type": "gamefeature", "customer_no": "123 (99)"})
	c, _ := adminClient(t, e)
	path := "/admin/transaction/" + tr.OrderID
	c.Get(path).AssertSee("Perbaiki data tujuan lalu proses ulang", `name="field1" value="123"`, `name="field2" value="99"`, "Zone ID")

	e.vipAnswers(vipTerima)
	before := e.vip.orderCount()
	c.Post(path+"/retry-with-number", arvestest.Form{"field1": "123", "field2": ""}).AssertRedirect(path)
	if e.vip.orderCount() != before {
		t.Fatal("zone kosong tetap dikirim")
	}
	c.Get(path)
	c.Post(path+"/retry-with-number", arvestest.Form{"field1": " 456 ", "field2": "2001"}).AssertRedirect(path)
	if n := e.vip.orderCount(); n != before+1 {
		t.Fatalf("order = %d, mau %d", n, before+1)
	}
	sent := e.vip.orders[before]
	if sent.Get("data_no") != "456" || sent.Get("data_zone") != "2001" {
		t.Fatalf("terkirim %v", sent)
	}
	got := e.tx(t, tr.OrderID)
	if got.CustomerNo != "456 (2001)" || deref(got.LastErrorCode) != toko.CodeVIPPending || deref(got.ProviderTrxID) != "VIP-NEW" {
		t.Fatalf("setelah diproses ulang: %+v", got)
	}
	// Ketukan kedua: sudah diterima VIP, tidak dikirim lagi.
	c.Post(path+"/retry-with-number", arvestest.Form{"field1": "456", "field2": "2001"}).AssertRedirect(path)
	c.Get(path).AssertSee("sudah diterima VIP-Reseller", "Cek status di VIP").AssertDontSee("Perbaiki data tujuan lalu")
	if _, err := e.svc.RetryWithNumber(ctx, got, "789", ""); err == nil {
		t.Fatal("pesanan yang menunggu VIP boleh diubah")
	}
	if e.vip.orderCount() != before+1 {
		t.Fatal("pesanan terkirim dua kali")
	}
}

// Setelah gagal permanen saldo toko dikembalikan; proses ulang harus
// memotongnya lagi, bukan memberi barang gratis.
func TestProsesUlangMemotongSaldoLagi(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	e.vipAnswers(`{"result":true,"message":"gagal","data":{"trxid":"VIP-1","status":"error"}}`)
	tr := e.paidTx(t, s, "08123")
	if got := e.tx(t, tr.OrderID); got.SaldoDebitedAt != nil || deref(got.LastErrorCode) != "VIP_ERR" || e.saldo(t) != 100000 {
		t.Fatalf("gagal: %+v, saldo %v", got, e.saldo(t))
	}
	e.vipAnswers(vipTerima)
	if _, err := e.svc.RetryWithNumber(context.Background(), tr, "08999", ""); err != nil {
		t.Fatal(err)
	}
	if got := e.tx(t, tr.OrderID); got.SaldoDebitedAt == nil || e.saldo(t) != 100000-got.PurchasePrice {
		t.Fatalf("saldo tidak dipotong lagi: %v", e.saldo(t))
	}
}

func TestPerbaikiDataDitolakBilaHasilBelumPasti(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	e.vipAnswers(vipTolak)
	tr := e.paidTx(t, s, "08123")
	before := e.vip.orderCount()
	base := map[string]any{"payment_status": "settlement", "digiflazz_status": "pending", "last_error_code": "VIP_FAILED",
		"product_type": "prepaid", "partial_remain": nil}
	for name, vals := range map[string]map[string]any{
		"belum dibayar":    {"payment_status": "pending"},
		"sukses":           {"digiflazz_status": "success"},
		"dibatalkan":       {"digiflazz_status": "cancelled"},
		"ditandai gagal":   {"digiflazz_status": "failed"},
		"hasil VIP belum":  {"last_error_code": toko.CodeVIPCheck},
		"menunggu VIP":     {"last_error_code": toko.CodeVIPPending},
		"sedang diproses":  {"last_error_code": nil},
		"kode tak dikenal": {"last_error_code": "NETWORK_ER"},
		"pascabayar":       {"product_type": "postpaid"},
		"terisi sebagian":  {"partial_remain": 0},
	} {
		e.setTx(t, tr.ID, base)
		e.setTx(t, tr.ID, vals)
		if _, err := e.svc.RetryWithNumber(ctx, tr, "08999", ""); err == nil {
			t.Errorf("%s: boleh diubah", name)
		}
	}
	if e.vip.orderCount() != before || e.tx(t, tr.OrderID).CustomerNo != "08123" {
		t.Fatal("pesanan yang ditolak tetap berubah atau terkirim")
	}
}

// Selagi pesanan sedang dikirim, perbaikan data dan Force Retry ditolak.
func TestTidakAdaKirimGandaSelagiDiproses(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	e.vipAnswers(vipTolak)
	tr := e.paidTx(t, s, "08123")
	before := e.vip.orderCount()
	e.vipAnswers(vipTerima)
	var errs []error
	var once sync.Once
	e.vip.mu.Lock()
	e.vip.onOrder = func() {
		once.Do(func() {
			_, err := e.svc.RetryWithNumber(ctx, tr, "08777", "")
			_, _, err2 := e.svc.ForceRetry(ctx, tr.ID)
			errs = append(errs, err, err2)
		})
	}
	e.vip.mu.Unlock()
	if _, err := e.svc.RetryWithNumber(ctx, tr, "08999", ""); err != nil {
		t.Fatal(err)
	}
	if len(errs) != 2 || !errors.Is(errs[0], toko.ErrBusy) || !errors.Is(errs[1], toko.ErrBusy) {
		t.Fatalf("selagi dikirim: %v", errs)
	}
	if e.vip.orderCount() != before+1 || e.tx(t, tr.OrderID).CustomerNo != "08999" {
		t.Fatal("terkirim ganda")
	}
}

func TestKetukanGandaBersamaan(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	e.vipAnswers(vipTolak)
	tr := e.paidTx(t, s, "08123")
	before := e.vip.orderCount()
	e.vipAnswers(vipTerima)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = e.svc.RetryWithNumber(context.Background(), tr, "08999", "")
		}()
	}
	wg.Wait()
	if n := e.vip.orderCount() - before; n != 1 {
		t.Fatalf("terkirim %d kali", n)
	}
}

func TestForceRetryTidakMengirimUlangPesananYangDiterima(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	tr := e.paidTx(t, s, "08123")
	before := e.vip.orderCount()
	e.vip.mu.Lock()
	e.vip.status = `{"result":true,"data":[{"trxid":"VIP-1","status":"success","data":"SN-1"}]}`
	e.vip.mu.Unlock()
	c, _ := adminClient(t, e)
	c.JSON("POST", "/api/admin/monitor/retry-jobs/"+tr.OrderID+"/force", nil).AssertStatus(409).AssertSee("tidak dikirim ulang", "success")
	if e.vip.orderCount() != before || e.tx(t, tr.OrderID).DigiflazzStatus != "success" {
		t.Fatalf("force retry: order %d, status %s", e.vip.orderCount()-before, e.tx(t, tr.OrderID).DigiflazzStatus)
	}
}

func TestAplikasiPerbaikiDataPesanan(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	makeAdmin(t, e, "admin@toko.id")
	e.vipAnswers(vipTolak)
	tr := e.paidTx(t, s, "123")
	e.setTx(t, tr.ID, map[string]any{"product_type": "gamefeature", "customer_no": "123 (99)"})
	app := appClient(t, e, appToken(t, e, "admin@toko.id"))
	d := jsonMap(t, app.Get("/api/app/transaksi/"+tr.OrderID).AssertOK())["data"].(map[string]any)
	edit := d["edit"].(map[string]any)
	if edit["allowed"] != true || edit["dual"] != true || edit["value1"] != "123" || edit["value2"] != "99" || edit["label1"] != "User ID" || edit["label2"] != "Zone ID" {
		t.Fatalf("edit = %v", edit)
	}
	e.vipAnswers(vipTerima)
	before := e.vip.orderCount()
	body := map[string]any{"field1": "456", "field2": "2001"}
	app.JSON("POST", "/api/app/transaksi/"+tr.OrderID+"/ganti-nomor", body).AssertOK()
	app.JSON("POST", "/api/app/transaksi/"+tr.OrderID+"/ganti-nomor", body).AssertStatus(409)
	if e.vip.orderCount() != before+1 || e.vip.orders[before].Get("data_zone") != "2001" {
		t.Fatal("aplikasi: kirim ulang salah")
	}
}
