package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"

	"arvemart-go/app/laporan"
	"arvemart-go/app/models"
)

// isiTransaksi membuat data contoh. Tanggal WIB 18 Des 2026:
// 2 sukses (Rp31.500), 1 gagal di provider, 1 kedaluwarsa, 1 menunggu bayar.
// Satu transaksi 19 Des 00:30 WIB dan satu 17 Des tidak ikut hari 18.
func isiTransaksi(t *testing.T, app *foundation.App) {
	t.Helper()
	ctx := context.Background()
	utc := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, time.UTC) }
	rows := []models.Transaction{
		{OrderID: "A1", PaymentStatus: "settlement", DigiflazzStatus: "success", GrossAmount: 10500, SellingPrice: 10000,
			PurchasePrice: 9000, Fee: 500, Profit: knPtr(500.0), BuyerSKUCode: "ML86", ProductName: knPtr("ML 86 Diamond"),
			CategoryName: knPtr("Mobile Legends"), PaymentMethodName: knPtr("QRIS"), Quantity: 1, WaPembeli: "62811111",
			CustomerName: knPtr("Rahasia Pembeli"), Email: knPtr("pembeli@contoh.com")},
		{OrderID: "A2", PaymentStatus: "success", DigiflazzStatus: "success", GrossAmount: 21000, SellingPrice: 20000,
			PurchasePrice: 18500, Fee: 1000, VoucherDiscount: 500, BuyerSKUCode: "ML86", ProductName: knPtr("ML 86 Diamond"),
			CategoryName: knPtr("Mobile Legends"), PaymentMethodName: knPtr("BCA VA"), Quantity: 1},
		{OrderID: "A3", PaymentStatus: "settlement", DigiflazzStatus: "failed", GrossAmount: 5000, LastErrorCode: knPtr("SALDO"),
			BuyerSKUCode: "FF5", ProductName: knPtr("FF 5")},
		{OrderID: "A4", PaymentStatus: "expired", DigiflazzStatus: "Gagal", GrossAmount: 7000, BuyerSKUCode: "FF5"},
		{OrderID: "A5", PaymentStatus: "pending", DigiflazzStatus: "pending", GrossAmount: 8000, BuyerSKUCode: "FF5"},
		{OrderID: "B1", PaymentStatus: "settlement", DigiflazzStatus: "success", GrossAmount: 99999, BuyerSKUCode: "PLN"},
		{OrderID: "C1", PaymentStatus: "settlement", DigiflazzStatus: "success", GrossAmount: 5000, Fee: 100, Profit: knPtr(200.0), BuyerSKUCode: "PLN"},
	}
	waktu := []time.Time{utc(18, 2, 0), utc(18, 16, 30), utc(18, 5, 0), utc(18, 6, 0), utc(18, 7, 0), utc(18, 17, 30), utc(17, 3, 0)}
	for i := range rows {
		rows[i].CreatedAt = waktu[i]
		rows[i].Provider = "vipreseller"
		if err := database.For[models.Transaction](app.DB).Create(ctx, &rows[i]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := database.For[models.ProfilAplikasi](app.DB).Where("id", ">", 0).
		Update(ctx, map[string]any{"saldo": 1250000.4, "saldo_vip": 30000}); err != nil {
		t.Fatal(err)
	}
}

func TestLaporanAgentTarik(t *testing.T) {
	app, c := setupKonten(t)
	isiTransaksi(t, app)
	url := "/api/agent/v1/reports/transactions?start=2026-12-18&end=2026-12-18"

	// Fitur mati bila token baca kosong.
	c.Get(url).AssertStatus(404)
	t.Setenv("ARVE_AGENT_READ_TOKEN", "rahasia-baca-123")
	c.Get(url).AssertStatus(401)
	c.Headers["Authorization"] = "Bearer salah"
	c.Get(url).AssertStatus(401)
	c.Headers["Authorization"] = "Bearer rahasia-baca-123"

	var tr map[string]any
	c.Get(url).AssertOK().AssertJSON(&tr)
	want := map[string]float64{"orders": 5, "paid": 3, "pending": 1, "cancelled": 1, "success": 2, "processing": 0, "failed": 1, "avg_order_value": 15750}
	for k, v := range want {
		if tr[k] != v {
			t.Errorf("transactions.%s = %v, mau %v", k, tr[k], v)
		}
	}
	if tr["start"] != "2026-12-18" || tr["source"] != "arvemart" || tr["currency"] != "IDR" {
		t.Fatalf("meta laporan = %v", tr)
	}

	var rev map[string]any
	c.Get("/api/agent/v1/reports/revenue?start=2026-12-18&end=2026-12-18").AssertOK().AssertJSON(&rev)
	for k, v := range map[string]float64{"gross": 31500, "discount": 500, "fees": 1500, "net": 30000, "profit": 1000, "orders": 2} {
		if rev[k] != v {
			t.Errorf("revenue.%s = %v, mau %v", k, rev[k], v)
		}
	}
	prev := rev["previous_period"].(map[string]any)
	if prev["start"] != "2026-12-17" || prev["gross"] != 5000.0 || prev["profit"] != 200.0 {
		t.Errorf("previous_period = %v", prev)
	}
	if pm := rev["payment_methods"].([]any); len(pm) != 2 || pm[0].(map[string]any)["name"] != "BCA VA" {
		t.Errorf("payment_methods = %v", pm)
	}

	var sales struct {
		Rows  []map[string]any `json:"rows"`
		Total map[string]any   `json:"total"`
	}
	c.Get("/api/agent/v1/reports/sales?start=2026-12-17&end=2026-12-19").AssertOK().AssertJSON(&sales)
	if len(sales.Rows) != 3 || sales.Rows[1]["date"] != "2026-12-18" || sales.Rows[1]["gross"] != 31500.0 ||
		sales.Rows[2]["gross"] != 99999.0 || sales.Rows[0]["orders"] != 1.0 || sales.Total["orders"] != 4.0 {
		t.Fatalf("sales = %+v", sales)
	}

	var prod struct {
		Rows []map[string]any `json:"rows"`
	}
	c.Get("/api/agent/v1/reports/products?start=2026-12-18&end=2026-12-18").AssertOK().AssertJSON(&prod)
	if len(prod.Rows) != 1 || prod.Rows[0]["sku"] != "ML86" || prod.Rows[0]["qty"] != 2.0 || prod.Rows[0]["gross"] != 31500.0 {
		t.Fatalf("products = %+v", prod)
	}

	var st map[string]any
	c.Get("/api/agent/v1/reports/status?start=2026-12-18&end=2026-12-18").AssertOK().AssertJSON(&st)
	if r := st["failed_reasons"].([]any); len(r) != 1 || r[0].(map[string]any)["code"] != "SALDO" {
		t.Fatalf("status = %v", st)
	}
	var bal map[string]any
	c.Get("/api/agent/v1/reports/balance").AssertOK().AssertJSON(&bal)
	if bal["saldo"] != 1250000.0 || bal["saldo_vip"] != 30000.0 {
		t.Fatalf("balance = %v", bal)
	}

	body := c.Get("/api/agent/v1/reports/transactions?start=2026-12-01&end=2026-12-31").AssertOK().Body
	for _, rahasia := range []string{"Rahasia Pembeli", "pembeli@contoh.com", "62811111", "A1"} {
		if strings.Contains(body, rahasia) {
			t.Fatalf("laporan membocorkan %q", rahasia)
		}
	}
	c.Get("/api/agent/v1/reports/tidakada").AssertStatus(404)
	c.Get("/api/agent/v1/reports/sales?start=2026-13-01").AssertStatus(422)
	c.Get("/api/agent/v1/reports/sales?start=2026-12-10&end=2026-12-01").AssertStatus(422)
	c.Get("/api/agent/v1/reports/sales?start=2024-01-01&end=2026-12-01").AssertStatus(422)
	c.Get("/api/agent/v1/reports/sales?start=2025-12-01&end=2026-12-01").AssertOK()
}

func TestLaporanAgentDorong(t *testing.T) {
	app, _ := setupKonten(t)
	isiTransaksi(t, app)
	ctx := context.Background()
	laporan.LupakanKiriman()
	t.Cleanup(laporan.LupakanKiriman)

	var mu sync.Mutex
	var masuk []map[string]any
	const token = "arvr_tes_token"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mac := hmac.New(sha256.New, []byte(token))
		mac.Write([]byte(r.Header.Get("X-Arve-Timestamp") + "."))
		mac.Write(body)
		if r.Header.Get("Authorization") != "Bearer "+token ||
			r.Header.Get("X-Arve-Signature") != "sha256="+hex.EncodeToString(mac.Sum(nil)) {
			w.WriteHeader(401)
			return
		}
		for _, k := range []string{"email", "phone", "no_hp", "whatsapp", "alamat", "nik", "customer_name", "wa_pembeli"} {
			if strings.Contains(string(body), `"`+k+`"`) {
				w.WriteHeader(422)
				return
			}
		}
		var m map[string]any
		json.Unmarshal(body, &m)
		mu.Lock()
		masuk = append(masuk, m)
		mu.Unlock()
		w.WriteHeader(202)
	}))
	defer srv.Close()

	// Env kosong: tidak mengirim apa pun.
	now := time.Date(2026, 12, 19, 3, 0, 0, 0, time.UTC) // 19 Des 10:00 WIB
	if err := laporan.KirimHarian(ctx, app.DB, now); err != nil || len(masuk) != 0 {
		t.Fatalf("tanpa env: err=%v kiriman=%d", err, len(masuk))
	}

	t.Setenv("ARVE_AGENT_REPORT_URL", srv.URL+"/api/v1/reports/ingest")
	t.Setenv("ARVE_AGENT_REPORT_TOKEN", token)
	if err := laporan.KirimHarian(ctx, app.DB, now); err != nil {
		t.Fatal(err)
	}
	if err := laporan.KirimHarian(ctx, app.DB, now.Add(30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if len(masuk) != 2 {
		t.Fatalf("kiriman = %d, mau 2 (kemarin dan lusa, sekali sehari)", len(masuk))
	}
	hari18 := masuk[1]
	period := hari18["period"].(map[string]any)
	if hari18["kind"] != "daily_summary" || period["start"] != "2026-12-18" || period["end"] != "2026-12-18" {
		t.Fatalf("kiriman = %v", hari18)
	}
	data := hari18["data"].(map[string]any)
	for k, v := range map[string]float64{"orders": 5, "success": 2, "failed": 1, "gross": 31500, "net": 30000, "profit": 1000} {
		if data[k] != v {
			t.Errorf("data.%s = %v, mau %v", k, data[k], v)
		}
	}
	if bal := data["balance"].(map[string]any); bal["saldo"] != 1250000.0 {
		t.Errorf("balance = %v", bal)
	}
	if masuk[0]["period"].(map[string]any)["start"] != "2026-12-17" {
		t.Errorf("kiriman pertama harus 17 Des: %v", masuk[0]["period"])
	}

	// Penerima menolak: galat dikembalikan dan dicoba lagi di putaran berikutnya.
	laporan.LupakanKiriman()
	t.Setenv("ARVE_AGENT_REPORT_TOKEN", "token-lain")
	if err := laporan.KirimHarian(ctx, app.DB, now); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("token salah harus gagal: %v", err)
	}
	// Alamat bukan https ke host lain ditolak.
	t.Setenv("ARVE_AGENT_REPORT_URL", "http://agent.contoh.com/api/v1/reports/ingest")
	if err := laporan.KirimHarian(ctx, app.DB, now); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("http ke luar harus ditolak: %v", err)
	}
}
