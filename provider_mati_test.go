package main

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/cachedata"
	"arvemart-go/app/controllers"
	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Provider yang dimatikan di Admin > Provider tidak dijual dan tidak dikirimi.
func TestProviderNonaktif(t *testing.T) {
	e, ap := setupAidiPayToko(t)
	s := e.seed(t)
	ctx := context.Background()
	db := e.app.DB
	admin, _ := adminClient(t, e)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ids := map[string]int64{}
	for _, name := range []string{"vipreseller", "aidipay"} {
		rows := database.For[models.Provider](db)
		p, err := rows.Where("name", name).First(ctx)
		if database.IsNotFound(err) {
			p = models.Provider{Name: name, DisplayName: name, ApiURL: "https://x.example", IsActive: true}
			err = database.For[models.Provider](db).Create(ctx, &p)
		}
		must(err)
		ids[name] = p.ID
	}
	toggle := func(name string) {
		admin.JSON("PATCH", fmt.Sprintf("/api/admin/providers/%d/toggle", ids[name]), nil).AssertOK()
	}
	produk := func(sku, provider, name string, price int64) models.Product {
		p := s.diamond
		p.ID, p.BuyerSKUCode, p.Provider, p.Brand, p.ProductName, p.Slug = 0, sku, provider, "SHOPEEPAY", name, "shopee-pay"
		p.Category, p.Type, p.ProductType, p.Price, p.SellingPrice = "E-Money", "Umum", toko.SyncPrepaid, price, price+500
		p.NormalizedName = nil
		must(database.For[models.Product](db).Create(ctx, &p))
		return p
	}
	must(database.For[models.Service](db).Create(ctx, &models.Service{Name: "Shopee Pay", Slug: "shopee-pay", CategoryID: s.cat.ID,
		CustomerNoFormat: "satu_input", Field1Label: "Nomor HP", IsActive: true}))
	vip := produk("SP20", "vipreseller", "Shopee Pay 20.000", 20100)
	produk("AP-SP20", "aidipay", "SALDO SHOPEE PAY 20K", 20200)

	tampil := func() string {
		t.Helper()
		rows, err := controllers.ServiceProducts(ctx, e.svc, "shopee-pay")
		must(err)
		var out []string
		for _, p := range rows {
			out = append(out, p.BuyerSKUCode)
		}
		return strings.Join(out, ",")
	}
	beli := func(p models.Product) map[string]any {
		return map[string]any{"product_id": p.ID, "product_name": p.ProductName, "customer_no": "081234567890",
			"payment_method_name": "x", "payment_method_id": s.va.ID, "wa_pembeli": "081234567890", "customer_name": "Budi"}
	}
	c := pembeli(t, e)
	cachedata.Bust() // data dibuat langsung di database, bukan lewat admin
	// E-wallet bawaan: AidiPay utama, VIP cadangan.
	if got := tampil(); got != "AP-SP20" {
		t.Fatal(got)
	}
	c.Get("/daftar-harga/layanan/shopee-pay").AssertOK().AssertSee("SALDO SHOPEE PAY 20K").AssertDontSee("Shopee Pay 20.000")

	// AidiPay mati: VIP mengambil alih.
	toggle("aidipay")
	if got := tampil(); got != "SP20" {
		t.Fatal(got)
	}
	c.Get("/daftar-harga/layanan/shopee-pay").AssertOK().AssertSee("Shopee Pay 20.000").AssertDontSee("SALDO SHOPEE PAY 20K")
	var out map[string]any
	c.JSON("POST", "/api/create-transaction", beli(vip)).AssertOK().AssertJSON(&out)
	if tr := e.tx(t, out["order_id"].(string)); tr.Provider != "vipreseller" {
		t.Fatalf("harus lewat VIP: %s", tr.Provider)
	}
	toggle("aidipay")

	// VIP mati, belum dipasangkan: nominal VIP tidak bisa dibeli.
	toggle("vipreseller")
	if got := tampil(); got != "AP-SP20" {
		t.Fatal(got)
	}
	c.JSON("POST", "/api/create-transaction", beli(vip)).AssertStatus(400).AssertSee("tidak tersedia")

	// Dipasangkan: pesanan nominal VIP dikirim lewat AidiPay.
	_, err := database.For[models.Product](db).Where("id", vip.ID).Update(ctx, map[string]any{"alt_provider": "aidipay", "alt_sku_code": "AP-SP20"})
	must(err)
	cachedata.Bust()
	c.JSON("POST", "/api/create-transaction", beli(vip)).AssertOK().AssertJSON(&out)
	if tr := e.tx(t, out["order_id"].(string)); tr.Provider != "aidipay" || tr.BuyerSKUCode != "AP-SP20" {
		t.Fatalf("harus lewat AidiPay: %s %s", tr.Provider, tr.BuyerSKUCode)
	}

	// Dua-duanya mati: tidak ada yang dijual.
	toggle("aidipay")
	if got := tampil(); got != "" {
		t.Fatal(got)
	}
	c.JSON("POST", "/api/create-transaction", beli(vip)).AssertStatus(400)
	toggle("vipreseller")
	toggle("aidipay")

	// Provider dimatikan sesudah pesanan dibuat: tidak dikirim ke sana.
	c.JSON("POST", "/api/create-transaction", beli(s.diamond)).AssertOK().AssertJSON(&out)
	id := out["order_id"].(string)
	toggle("vipreseller")
	ap.mu.Lock()
	ap.paid[deref(e.tx(t, id).AidiPayPayCode)] = true
	ap.mu.Unlock()
	e.apCallback(t, "/v1.0/transfer-va/payment", vaNotice(e.tx(t, id), id), apSecret).AssertOK()
	must(e.svc.ProcessTopup(ctx, e.tx(t, id).ID))
	if tr := e.tx(t, id); e.vip.orderCount() != 0 || tr.PaymentStatus != "settlement" || deref(tr.LastErrorCode) != "PROV_OFF" {
		t.Fatalf("tidak boleh dikirim ke provider nonaktif: %d %s %s", e.vip.orderCount(), tr.PaymentStatus, deref(tr.LastErrorCode))
	}
}
