package main

import (
	"context"
	"strings"
	"testing"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// rahasiaToko adalah nama kolom yang tidak boleh sampai ke pembeli.
var rahasiaToko = []string{`"price":19000`, `"purchase_price"`, `"profit"`, `"profit_margin"`, `"buyer_sku_code"`,
	`"seller_name"`, `"commission"`, `"provider"`, `"provider_name"`, `"alt_sku_code"`, `"alt_price"`, `"digiflazz_request"`,
	`"digiflazz_response"`, `"digiflazz_callback"`, `"ipaymu_response"`, `"tripay_response"`, `"aidipay_response"`,
	`"midtrans_response"`, `"signature"`, `"admin_note"`, `"merchant_fee"`, `"status_message"`, `"aidipay_zona"`,
	"VIPayment", "vipreseller", "ML86", "PLNPASCA"}

// Harga modal, provider dan kode SKU dulu ikut dikirim API publik.
func TestAttackPublicAPILeaksCost(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	tamu := arvestest.New(t, routesHandler(e.app))
	for _, path := range []string{"/api/products/mobile-legends", "/api/pasca/pln-pasca", "/api/service/mobile-legends",
		"/api/services", "/api/services/popular", "/api/services/search?q=mobile"} {
		tamu.Get(path).AssertOK().AssertDontSee(rahasiaToko...)
	}

	u := makeUser(t, e.app, "p@b.com", "rahasia1", true, true)
	tr := e.paidTx(t, s, "08123456789")
	if _, err := e.svc.Transactions().Where("id", tr.ID).Update(ctx, map[string]any{"user_id": u.ID, "purchase_price": 19000,
		"profit": 1000, "serial_number": "SN-SAYA", "status_message": "AidiPay: kiriman ref X", "digiflazz_response": `{"price":19000}`,
		"provider_name": "VIPayment"}); err != nil {
		t.Fatal(err)
	}
	c := arvestest.New(t, routesHandler(e.app))
	c.Post("/login", arvestest.Form{"email": "p@b.com", "password": "rahasia1"}).AssertRedirect("/")
	c.Get("/")
	// Pembeli sendiri tetap melihat nomor serinya, tanpa harga modal toko.
	c.Get("/api/history/"+tr.OrderID).AssertOK().AssertSee("SN-SAYA", "08123456789").AssertDontSee(rahasiaToko...)
	c.Get("/api/history").AssertOK().AssertSee(tr.OrderID).AssertDontSee(rahasiaToko...)
	tamu.Get("/api/history/"+tr.OrderID).AssertOK().AssertSee(`"payment_status":"settlement"`).
		AssertDontSee(rahasiaToko...).AssertDontSee("SN-SAYA", "08123456789")

	if _, err := e.svc.Transactions().Where("id", tr.ID).Update(ctx, map[string]any{"last_error_code": "54",
		"digiflazz_status": "pending", "provider_trx_id": nil}); err != nil {
		t.Fatal(err)
	}
	c.JSON("POST", "/api/transaction/"+tr.OrderID+"/retry-with-number", map[string]any{"customer_no": "08999888777"}).
		AssertOK().AssertDontSee(rahasiaToko...)

	beli := pembeli(t, e)
	beli.JSON("POST", "/api/inquiry", map[string]any{"customer_no": "5512", "buyer_sku_code": "PLNPASCA"}).AssertOK().
		AssertSee(`"BUDI PLN"`, `"total":52500`).AssertDontSee(`"service"`)
	beli.JSON("POST", "/api/inquiry-pln", map[string]any{"customer_no": "5512"}).AssertOK().AssertDontSee(`"raw"`)
}

// Pulsa operator luar negeri (XOX, StarHub) ditolak karena nomornya bukan 08.
func TestPulsaLuarNegeri(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	db := e.app.DB
	xox := models.Service{Name: "XOX", Slug: "xox", CategoryID: s.cat.ID, CustomerNoFormat: "satu_input",
		Field1Label: "Nomor HP", Field1Placeholder: "08xxxxxxxxxx", IsActive: true}
	if err := database.For[models.Service](db).Create(ctx, &xox); err != nil {
		t.Fatal(err)
	}
	p := s.diamond
	p.ID, p.ProductName, p.Slug, p.Brand, p.Category, p.Type, p.BuyerSKUCode = 0, "XOX 5", "xox", "XOX", "Umum", "pulsa-internasional", "XOX5"
	if err := database.For[models.Product](db).Create(ctx, &p); err != nil {
		t.Fatal(err)
	}
	pesan := func(no string) *arvestest.Response {
		return pembeli(t, e).JSON("POST", "/api/create-transaction", map[string]any{"product_id": p.ID, "product_name": p.ProductName,
			"customer_no": no, "payment_method_name": "QRIS", "payment_method_id": s.qris.ID, "payment_type": "qris", "wa_pembeli": "081234"})
	}
	var out map[string]any
	pesan("60123456789").AssertOK().AssertJSON(&out)
	if got := e.tx(t, out["order_id"].(string)).CustomerNo; got != "60123456789" {
		t.Fatalf("nomor luar negeri berubah: %q", got)
	}
	pesan("12ab").AssertStatus(400).AssertSee("isi angka saja")
	// Halaman pesan tidak memaksa awalan 08.
	e.c.Get("/xox").AssertOK().AssertSee(`data-hp=""`)
	if _, err := e.svc.TidyServices(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := database.For[models.Service](db).Where("id", xox.ID).First(ctx)
	if err != nil || strings.HasPrefix(got.Field1Placeholder, "08") {
		t.Fatalf("petunjuk masih 08: %q %v", got.Field1Placeholder, err)
	}
}
