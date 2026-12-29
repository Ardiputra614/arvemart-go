package main

import (
	"context"
	"testing"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Cadangan provider: urutan dari menu Provider, dialihkan hanya bila provider
// pertama pasti menolak.
func TestProviderCadangan(t *testing.T) {
	e, ap := setupAidiPayToko(t)
	s := e.seed(t)
	c := pembeli(t, e)
	ctx := context.Background()
	db := e.app.DB
	if r := e.svc.SyncProducts(ctx, toko.SyncPrepaid, "aidipay"); !r.OK {
		t.Fatalf("sync: %+v", r)
	}
	update := func(sku string, vals map[string]any) {
		if _, err := database.For[models.Product](db).Where("buyer_sku_code", sku).Update(ctx, vals); err != nil {
			t.Fatal(err)
		}
	}
	update("AP-ML86", map[string]any{"is_active": true})
	update("ML86", map[string]any{"alt_provider": "aidipay", "alt_sku_code": "ML86"}) // tanpa AP- juga dikenali

	pay := func() (string, models.Transaction) {
		id, _ := e.mtOrder(t, c, s.diamond.ID, s.va.ID, "111")
		ap.mu.Lock()
		ap.paid[deref(e.tx(t, id).AidiPayPayCode)] = true
		ap.mu.Unlock()
		e.apCallback(t, "/v1.0/transfer-va/payment", vaNotice(e.tx(t, id), id), apSecret).AssertOK()
		return id, e.tx(t, id)
	}
	answer := func(code int) {
		ap.mu.Lock()
		ap.code = code
		ap.mu.Unlock()
	}
	topups := func() int { n, _ := ap.last(); return n }

	// Bawaan: AidiPay dulu. Ditolak jelas (saldo kurang), dialihkan ke VIP.
	saldo := e.saldo(t)
	answer(402)
	id, tr := pay()
	if tr.Provider != "vipreseller" || tr.BuyerSKUCode != "ML86" || deref(tr.ProviderFallback) != "aidipay" || tr.PurchasePrice != 19000 || topups() != 1 {
		t.Fatalf("harus dialihkan ke VIP: %+v", tr)
	}
	if err := e.svc.ProcessTopup(ctx, tr.ID); err != nil {
		t.Fatal(err)
	}
	if tr = e.tx(t, id); e.vip.orderCount() != 1 || tr.SaldoDebitedAt == nil || e.saldo(t) != saldo-19000 {
		t.Fatalf("VIP: %d %+v", e.vip.orderCount(), tr)
	}

	// Hasil tidak jelas (500): tidak pernah dialihkan, juga bila sesudahnya ditolak.
	answer(500)
	id, tr = pay()
	if tr.Provider != "aidipay" || deref(tr.ProviderFallback) != "unsure" || tr.NextRetryAt == nil {
		t.Fatalf("tunggu AidiPay: %+v", tr)
	}
	answer(400)
	if err := e.svc.ProcessTopup(ctx, tr.ID); err != nil {
		t.Fatal(err)
	}
	if tr = e.tx(t, id); tr.Provider != "aidipay" || deref(tr.LastErrorCode) != "AP_FAILED" || e.vip.orderCount() != 1 {
		t.Fatalf("tidak boleh ke VIP: %+v", tr)
	}

	// Menu Provider: VIP utama, AidiPay cadangan.
	for name, urutan := range map[string]int{"vipreseller": 1, "aidipay": 2} {
		rows := database.For[models.Provider](db)
		n, err := rows.Where("name", name).Update(ctx, map[string]any{"priority": urutan, "is_active": true})
		if err == nil && n == 0 {
			err = database.For[models.Provider](db).Create(ctx, &models.Provider{Name: name, DisplayName: name, ApiURL: "https://x.example", IsActive: true, Priority: urutan})
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	answer(200)
	e.vipAnswers(`{"result":false,"message":"Layanan sedang gangguan"}`)
	saldo, before, vip := e.saldo(t), topups(), e.vip.orderCount()
	id, tr = pay()
	if tr.Provider != "aidipay" || tr.BuyerSKUCode != "AP-ML86" || deref(tr.ProviderFallback) != "vipreseller" || e.saldo(t) != saldo {
		t.Fatalf("harus dialihkan ke AidiPay, saldo VIP kembali: %v %+v", e.saldo(t), tr)
	}
	if err := e.svc.ProcessTopup(ctx, tr.ID); err != nil {
		t.Fatal(err)
	}
	if topups() != before+1 || e.vip.orderCount() != vip+1 {
		t.Fatalf("AidiPay: %d %d", topups(), e.vip.orderCount())
	}

	// Saldo VIP kosong: pesanan baru langsung lewat cadangan AidiPay.
	e.setSaldo(t, 0)
	_, tr = pay()
	if tr.Provider != "aidipay" || deref(tr.ProviderFallback) != "" || tr.SaldoHoldUntil != nil {
		t.Fatalf("saldo VIP kosong: %+v", tr)
	}
}
