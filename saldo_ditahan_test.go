package main

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

func (e *tokoEnv) setSaldo(t *testing.T, v float64) {
	t.Helper()
	if _, err := database.For[models.ProfilAplikasi](e.app.DB).Where("id", ">", 0).Update(context.Background(), map[string]any{"saldo_vip": v}); err != nil {
		t.Fatal(err)
	}
}

func pesanDiamond(s seeded) map[string]any {
	return map[string]any{"product_id": s.diamond.ID, "product_name": s.diamond.ProductName, "customer_no": "1",
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID}
}

func (e *tokoEnv) ditahan(t *testing.T) float64 {
	t.Helper()
	v, err := e.svc.SaldoDitahan(context.Background(), e.app.DB)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// Saldo yang hanya cukup satu pesanan hanya boleh dipesan satu kali; tahanan
// lepas saat kedaluwarsa dan berubah jadi potongan saat diproses.
func TestSaldoDitahanSaatPesan(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	e.setSaldo(t, 20000) // modal 86 Diamonds 19000
	c := pembeli(t, e)
	pertama := e.pendingTx(t, s, "1")
	if e.ditahan(t) != 19000 || e.saldo(t) != 20000 {
		t.Fatalf("ditahan %v, saldo %v", e.ditahan(t), e.saldo(t))
	}
	c.JSON("POST", "/api/create-transaction", pesanDiamond(s)).AssertStatus(400).AssertSee("sedang habis").AssertDontSee("19000")

	// Kedaluwarsa melepas tahanan, pesanan lain bisa masuk.
	if ok, err := e.svc.ExpireOrder(context.Background(), pertama.OrderID); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if e.ditahan(t) != 0 {
		t.Fatalf("masih ditahan %v", e.ditahan(t))
	}
	kedua := e.pendingTx(t, s, "2")

	// Lunas: tahanan menjadi potongan, tidak terhitung dua kali.
	tr := e.payTx(t, kedua)
	if tr.SaldoDebitedAt == nil || tr.SaldoHoldUntil != nil || e.ditahan(t) != 0 || e.saldo(t) != 1000 {
		t.Fatalf("setelah diproses: ditahan %v, saldo %v, %+v", e.ditahan(t), e.saldo(t), tr)
	}

	// Pembayaran telat untuk pesanan yang sudah kedaluwarsa: saldo tidak
	// cukup, tidak dipotong, menunggu seperti biasa.
	telat := e.payTx(t, e.tx(t, pertama.OrderID))
	if telat.PaymentStatus == "settlement" && (telat.SaldoDebitedAt != nil || deref(telat.LastErrorCode) != "INSUFF") {
		t.Fatalf("bayar telat: %+v", telat)
	}
	if e.saldo(t) != 1000 {
		t.Fatalf("saldo %v", e.saldo(t))
	}
}

// Tahanan pesanan yang belum dibayar habis sendiri lewat batas bayarnya.
func TestSaldoDitahanLewatBatas(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	e.setSaldo(t, 20000)
	tr := e.pendingTx(t, s, "1")
	if _, err := e.svc.Transactions().Where("id", tr.ID).Update(context.Background(),
		map[string]any{"saldo_hold_until": time.Now().UTC().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if e.ditahan(t) != 0 {
		t.Fatalf("masih ditahan %v", e.ditahan(t))
	}
}

// Banyak pembeli bersamaan: hanya sebanyak yang muat di saldo yang diterima.
func TestSaldoDitahanBersamaan(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	e.setSaldo(t, 40000) // muat dua
	const n = 8
	clients := make([]*arvestest.Client, n)
	for i := range clients {
		clients[i] = pembeli(t, e)
	}
	status := make([]int, n)
	var wg sync.WaitGroup
	for i := range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status[i] = clients[i].JSON("POST", "/api/create-transaction", pesanDiamond(s)).Code
		}()
	}
	wg.Wait()
	ok := 0
	for _, st := range status {
		switch st {
		case 200:
			ok++
		case 400:
		default:
			t.Errorf("status %v", status)
		}
	}
	if ok != 2 || e.ditahan(t) != 38000 {
		t.Fatalf("diterima %d (mau 2), ditahan %v, status %v", ok, e.ditahan(t), status)
	}
}
