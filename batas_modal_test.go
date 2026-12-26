package main

import (
	"context"
	"fmt"
	"testing"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Produk dengan harga modal di atas batas tidak tampil dan tidak bisa dipesan;
// pascabayar tidak kena, dan 0 mengembalikan semuanya.
func TestBatasHargaModal(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	admin, _ := adminClient(t, e)
	c := pembeli(t, e)
	atur := func(batas int64) {
		admin.JSON("PUT", fmt.Sprintf("/api/admin/profil-aplikasi/%d", models.Profil(context.Background()).ID),
			map[string]any{"batas_harga_modal": batas}).AssertOK()
	}
	pesan := map[string]any{"product_id": s.diamond.ID, "product_name": s.diamond.ProductName, "customer_no": "123",
		"payment_method_code": "qris", "payment_method_name": "QRIS"}

	c.Get("/api/products/mobile-legends").AssertOK().AssertSee("86 Diamonds", "5 Diamonds")
	atur(15000)
	c.Get("/api/products/mobile-legends").AssertOK().AssertSee("5 Diamonds").AssertDontSee("86 Diamonds")
	c.Get("/mobile-legends").AssertOK().AssertDontSee("86 Diamonds")
	c.JSON("POST", "/api/create-transaction", pesan).AssertStatus(400).AssertSee("tidak tersedia")
	c.Get("/api/pasca/pln-pasca").AssertOK().AssertSee("PLN Pascabayar")
	// Harga modal tepat di batas masih dijual.
	atur(19000)
	c.Get("/api/products/mobile-legends").AssertOK().AssertSee("86 Diamonds")
	atur(0)
	c.Get("/api/products/token-pln").AssertOK().AssertSee("Token 20.000")
	c.JSON("POST", "/api/create-transaction", pesan).AssertOK()

	mahal := s.diamond
	mahal.ProductType = toko.SyncPostpaid
	if !toko.DalamBatasModal(mahal, 1) {
		t.Error("produk pascabayar tidak boleh kena batas")
	}
}
