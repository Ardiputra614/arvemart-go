package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

func TestAdminMatchesPaymentMethodsWithTripay(t *testing.T) {
	e := setupToko(t)
	e.seed(t)
	ctx := context.Background()
	body := `{"success":true,"message":"Success","data":[
	 {"group":"Virtual Account","code":"BCAVA","name":"BCA Virtual Account","type":"direct","fee_merchant":{"flat":5500,"percent":0},"fee_customer":{"flat":0,"percent":0},"total_fee":{"flat":5500,"percent":"0.00"},"minimum_fee":null,"maximum_fee":null,"icon_url":"https://assets.tripay.co.id/bca.png","active":true},
	 {"group":"E-Wallet","code":"QRIS","name":"QRIS by ShopeePay","type":"direct","fee_merchant":{"flat":750,"percent":0.7},"fee_customer":{"flat":0,"percent":0},"total_fee":{"flat":750,"percent":"0.70"},"icon_url":"https://assets.tripay.co.id/qris.png","active":true},
	 {"group":"Virtual Account","code":"BRIVA","name":"BRI Virtual Account","type":"direct","fee_merchant":{"flat":4250,"percent":0},"fee_customer":{"flat":0,"percent":0},"total_fee":{"flat":4250,"percent":"0.00"},"icon_url":"https://assets.tripay.co.id/bri.png","active":true},
	 {"group":"Convenience Store","code":"INDOMARET","name":"Indomaret","type":"direct","fee_merchant":{"flat":3500,"percent":0},"fee_customer":{"flat":0,"percent":0},"total_fee":{"flat":3500,"percent":"0.00"},"icon_url":"","active":false}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/merchant/payment-channel" {
			w.WriteHeader(404)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("PAYMENT_GATEWAY", "tripay")
	t.Setenv("TRIPAY_API_KEY", "DEV-key")
	t.Setenv("TRIPAY_PRIVATE_KEY", "priv")
	t.Setenv("TRIPAY_MERCHANT_CODE", "T0001")
	t.Setenv("TRIPAY_BASE_URL", srv.URL)
	c, _ := adminClient(t, e)

	c.Get("/admin/payment-method").AssertOK().AssertSee("Samakan dengan Tripay")
	c.Post("/admin/payment-method/sync-tripay", nil).AssertRedirect("/admin/payment-method")

	get := func(code string) models.PaymentMethod {
		m, err := database.For[models.PaymentMethod](e.app.DB).Where("code", code).First(ctx)
		if err != nil {
			t.Fatalf("metode %s: %v", code, err)
		}
		return m
	}
	if m := get("bca"); m.NominalFee != 5500 || m.FeeType != "flat" || !m.IsActive || m.Name != "BCA VA" {
		t.Fatalf("bca = %+v", m)
	}
	if m := get("qris"); m.FeeType != "mixed" || m.NominalFee != 750 || m.PercentageFee != 0.7 {
		t.Fatalf("qris = %+v", m)
	}
	if m := get("BRIVA"); m.Type != "bank_transfer" || !m.IsActive || deref(m.Logo) != "https://assets.tripay.co.id/bri.png" {
		t.Fatalf("briva baru = %+v", m)
	}
	for _, code := range []string{"dana", "alfamart"} {
		if get(code).IsActive {
			t.Fatalf("%s tidak ada di Tripay, harus nonaktif", code)
		}
	}
	if n, _ := database.For[models.PaymentMethod](e.app.DB).Where("code", "INDOMARET").Count(ctx); n != 0 {
		t.Fatal("channel nonaktif tidak boleh ditambahkan")
	}
	// Dijalankan lagi tidak menggandakan metode.
	c.Post("/admin/payment-method/sync-tripay", nil).AssertRedirect("/admin/payment-method")
	get("BRIVA")
	if n, _ := database.For[models.PaymentMethod](e.app.DB).Where("code", "BRIVA").Count(ctx); n != 1 {
		t.Fatalf("BRIVA %d buah", n)
	}
}
