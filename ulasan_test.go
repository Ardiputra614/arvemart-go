package main

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// Ulasan hanya dari pembeli pesanan yang berhasil, sekali per pesanan, dan
// admin hanya bisa menyembunyikan.
func TestServiceReviews(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	buyer, u := loginAs(t, e, "pembeli@toko.id", models.RoleUser)
	other, _ := loginAs(t, e, "lain@toko.id", models.RoleUser)
	admin, _ := adminClient(t, e)

	order := func(id, pay, sent string, byAdmin bool) models.Transaction {
		tr := models.Transaction{UserID: &u.ID, ProductID: &s.diamond.ID, OrderID: id, CustomerName: ptr("Budi Santoso"),
			PaymentStatus: pay, DigiflazzStatus: sent, IsAdmin: byAdmin, Quantity: 1}
		if err := database.For[models.Transaction](e.app.DB).Create(ctx, &tr); err != nil {
			t.Fatal(err)
		}
		return tr
	}
	order("OK1", "settlement", "success", false)
	order("BELUM", "settlement", "pending", false)
	order("TUNAI", "settlement", "success", true)

	count := func() int64 {
		n, err := database.For[models.ServiceReview](e.app.DB).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	send := func(c *arvestest.Client, id, rating, comment string) {
		c.Get("/history/" + id).AssertOK()
		c.Post("/history/"+id+"/review", arvestest.Form{"rating": rating, "comment": comment}).AssertRedirect("/history/" + id)
	}

	buyer.Get("/history/OK1").AssertSee("Kirim Ulasan")
	other.Get("/history/OK1").AssertDontSee("Kirim Ulasan")
	admin.Get("/history/OK1").AssertDontSee("Kirim Ulasan")
	buyer.Get("/history/BELUM").AssertDontSee("Kirim Ulasan")
	buyer.Get("/history/TUNAI").AssertDontSee("Kirim Ulasan")
	for _, c := range []*arvestest.Client{other, admin} {
		send(c, "OK1", "1", "palsu")
	}
	send(buyer, "BELUM", "5", "")
	send(buyer, "TUNAI", "5", "")
	send(buyer, "OK1", "9", "")
	send(buyer, "OK1", "5", strings.Repeat("a", 501))
	if n := count(); n != 0 {
		t.Fatalf("ulasan tidak sah tersimpan: %d", n)
	}

	e.c.Get("/mobile-legends").AssertSee("Belum ada ulasan")
	send(buyer, "OK1", "4", "Cepat <b>sekali</b>")
	send(buyer, "OK1", "5", "kedua")
	if n := count(); n != 1 {
		t.Fatalf("ulasan = %d, seharusnya 1", n)
	}
	buyer.Get("/history/OK1").AssertSee("Ulasan kamu").AssertDontSee("Kirim Ulasan")
	e.c.Get("/mobile-legends").AssertSee("4,0 ★", "dari 1 ulasan", "Bu***", "Cepat &lt;b&gt;sekali&lt;/b&gt;").AssertDontSee("Santoso", "kedua")

	r, err := database.For[models.ServiceReview](e.app.DB).First(ctx)
	if err != nil || r.ServiceID != s.svc.ID {
		t.Fatalf("ulasan = %+v %v", r, err)
	}
	admin.Get("/admin/reviews").AssertOK().AssertSee("Mobile Legends", "Bu***")
	admin.Get("/admin/reviews/create").AssertStatus(403)
	admin.Post(fmt.Sprintf("/admin/reviews/%d", r.ID), arvestest.Form{"is_hidden": "1", "rating": "1"}).AssertRedirect("/admin/reviews")
	got, err := database.For[models.ServiceReview](e.app.DB).Find(ctx, r.ID)
	if err != nil || !got.IsHidden || got.Rating != 4 || got.Comment != r.Comment {
		t.Fatalf("setelah disembunyikan = %+v %v", got, err)
	}
	e.c.Get("/mobile-legends").AssertSee("Belum ada ulasan").AssertDontSee("Bu***")
}
