package main

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// Akun penulis: token hanya untuk menulis draf blog, dibersihkan, tidak bisa
// membuka yang lain, dan mati saat dicabut.
func TestAkunPenulisBlog(t *testing.T) {
	e := setupToko(t)
	e.seed(t)
	ctx := context.Background()
	admin, _ := adminClient(t, e)
	cat := models.BlogCategory{Name: "Tips", Slug: "tips", Type: "both", IsActive: true}
	if err := database.For[models.BlogCategory](e.app.DB).Create(ctx, &cat); err != nil {
		t.Fatal(err)
	}

	admin.Post("/admin/blog/penulis", map[string]string{"name": "ARVE Agent", "password": "salah123"}).AssertOK().AssertSee("Password salah").AssertDontSee("arv_")
	page := admin.Post("/admin/blog/penulis", map[string]string{"name": "ARVE Agent", "password": "rahasia1"}).AssertOK()
	token := regexp.MustCompile(`arv_[A-Za-z0-9_-]{20,}`).FindString(page.Body)
	if token == "" {
		t.Fatal("token tidak tampil")
	}
	admin.Get("/admin/blog/penulis").AssertOK().AssertSee("ARVE Agent").AssertDontSee(token)

	ai := func() *arvestest.Client { return appClient(t, e, token) }
	ai().Get("/api/penulis/kategori").AssertOK().AssertSee("Tips")
	var out struct {
		Data map[string]any `json:"data"`
	}
	ai().JSON("POST", "/api/penulis/artikel", map[string]any{"title": "Cara Top Up & Aman", "category_id": cat.ID,
		"content": `<p>Halo</p><script>alert(1)</script><img src="x" onerror="alert(2)">`, "status": "published", "is_featured": true,
	}).AssertStatus(201).AssertJSON(&out)
	id := int64(out.Data["id"].(float64))
	row, err := database.For[models.BlogArticle](e.app.DB).Find(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != "draft" || row.IsFeatured || row.PublishedAt != nil || row.AuthorName != "ARVE Agent" || row.WriterID == nil ||
		row.Title != "Cara Top Up & Aman" || strings.Contains(row.Content, "script") || strings.Contains(row.Content, "onerror") || !strings.Contains(row.Content, "Halo") {
		t.Fatalf("draf: %+v", row)
	}
	// Draf tidak tampil ke umum.
	arvestest.New(t, routesHandler(e.app)).Get("/blog/" + row.Slug).AssertStatus(404)

	url := "/api/penulis/artikel/" + itoa(id)
	ai().JSON("PUT", url, map[string]any{"title": "Judul Baru"}).AssertOK().AssertSee("Judul Baru")
	ai().JSON("PUT", url, map[string]any{"content": "<script>x</script>"}).AssertStatus(422)
	ai().JSON("POST", "/api/penulis/artikel", map[string]any{"title": "Tanpa kategori", "content": "<p>x</p>", "category_id": 999}).AssertStatus(422)
	ai().Get("/api/penulis/artikel").AssertOK().AssertSee("Judul Baru")

	// Artikel milik pemilik tidak terlihat oleh penulis.
	punya := models.BlogArticle{Title: "Rahasia Pemilik", Slug: "rahasia", Content: "<p>a</p>", CategoryID: cat.ID, AuthorName: "Admin", Status: "draft"}
	if err := database.For[models.BlogArticle](e.app.DB).Create(ctx, &punya); err != nil {
		t.Fatal(err)
	}
	ai().Get("/api/penulis/artikel/" + itoa(punya.ID)).AssertStatus(404)
	ai().JSON("PUT", "/api/penulis/artikel/"+itoa(punya.ID), map[string]any{"title": "Dibajak"}).AssertStatus(404)
	ai().Get("/api/penulis/artikel").AssertDontSee("Rahasia Pemilik")

	// Token penulis ditolak di API admin dan aplikasi.
	ai().Get("/api/app/ringkasan").AssertStatus(403)
	ai().Get("/api/app/transaksi").AssertStatus(403)
	ai().Get("/api/admin/transaction").AssertStatus(401)
	ai().Get("/admin/transaction").AssertStatus(303)
	ai().Get("/api/history").AssertStatus(401)
	// Token aplikasi admin tidak berlaku di API penulis.
	makeAdmin(t, e, "hp@toko.id")
	appClient(t, e, appToken(t, e, "hp@toko.id")).Get("/api/penulis/artikel").AssertStatus(403)

	// Pemilik menerbitkan; penulis tidak bisa mengubahnya lagi.
	admin.Post("/admin/blog/articles/"+itoa(id)+"/toggle", nil).AssertStatus(303)
	arvestest.New(t, routesHandler(e.app)).Get("/blog/" + row.Slug).AssertOK().AssertSee("Judul Baru")
	ai().JSON("PUT", url, map[string]any{"title": "Diubah diam-diam"}).AssertStatus(409)

	// Dicabut: token mati.
	admin.Post("/admin/blog/penulis/"+itoa(*row.WriterID)+"/cabut", nil).AssertStatus(303)
	ai().Get("/api/penulis/artikel").AssertStatus(401)
	admin.Get("/admin/blog/penulis").AssertOK().AssertSee("Belum ada penulis")
}
