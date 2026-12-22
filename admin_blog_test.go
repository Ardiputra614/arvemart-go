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

func TestAdminBlog(t *testing.T) {
	e := setupToko(t)
	c, _ := adminClient(t, e)
	ctx := context.Background()

	// Kategori: slug dicek, dipakai artikel tidak boleh dihapus.
	c.JSON("POST", "/api/admin/blog/categories", map[string]any{"name": "Tips", "slug": "Tips Game!", "type": "lain"}).AssertStatus(422).
		AssertSee("Slug hanya boleh huruf kecil", "type harus salah satu dari: both, article, story")
	cat := jsonMap(t, c.JSON("POST", "/api/admin/blog/categories", map[string]any{"name": "Tips Game", "slug": "tips-game", "type": "both"}).AssertStatus(201))["data"].(map[string]any)
	catID := int(cat["id"].(float64))
	c.JSON("POST", "/api/admin/blog/categories", map[string]any{"name": "Lain", "slug": "tips-game"}).AssertStatus(422).AssertSee("Slug sudah dipakai")
	c.Post("/admin/blog/categories", arvestest.Form{"name": "Cerita Seru", "type": "story", "is_active": "1"}).AssertRedirect("/admin/blog/categories")
	if n, _ := database.For[models.BlogCategory](e.app.DB).Where("slug", "cerita-seru").Count(ctx); n != 1 {
		t.Fatal("slug kategori tidak dibuat dari nama")
	}

	// Artikel: konten HTML disimpan apa adanya, status draft/published.
	c.JSON("POST", "/api/admin/blog/articles", map[string]any{"title": ""}).AssertStatus(422).AssertSee("Judul wajib diisi", "Konten wajib diisi", "Kategori wajib dipilih")
	content := `<h2>Cara top up</h2><p onclick="x()">Langkah <b>1</b></p><script>alert(1)</script>`
	a := jsonMap(t, c.JSON("POST", "/api/admin/blog/articles", map[string]any{"title": "Cara Top Up ML", "content": content, "category_id": catID,
		"status": "published", "is_featured": "1", "cover_image": "https://images.unsplash.com/foto.jpg"}).AssertStatus(201))["data"].(map[string]any)
	if a["slug"] != "cara-top-up-ml" || a["content"] != content || a["published_at"] == nil || a["is_featured"] != true || a["author_name"] != "Admin" ||
		a["cover_image"] != "https://images.unsplash.com/foto.jpg" {
		t.Fatalf("artikel = %v", a)
	}
	aid := int(a["id"].(float64))
	c.JSON("POST", "/api/admin/blog/articles", map[string]any{"title": "Cara Top Up ML", "content": "x", "category_id": catID}).AssertStatus(422).AssertSee("Slug sudah dipakai")
	list := jsonMap(t, c.Get("/api/admin/blog/articles?status=published").AssertOK())["data"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["category_name"] != "Tips Game" || list[0].(map[string]any)["category_slug"] != "tips-game" {
		t.Fatalf("daftar artikel = %v", list)
	}
	r := jsonMap(t, c.JSON("PATCH", fmt.Sprintf("/api/admin/blog/articles/%d/toggle", aid), nil).AssertOK())
	if r["message"] != "Artikel berhasil di-draft" || r["data"].(map[string]any)["published_at"] != nil {
		t.Fatalf("toggle artikel = %v", r)
	}
	c.JSON("PUT", fmt.Sprintf("/api/admin/blog/articles/%d", aid), map[string]any{"status": "aneh"}).AssertStatus(422)
	c.JSON("PUT", fmt.Sprintf("/api/admin/blog/articles/%d", aid), map[string]any{"title": "Judul Baru", "slug": ""}).AssertOK().AssertSee(`"slug":"judul-baru"`)
	// Form halaman: tampilan editor aman, isi asli tetap di textarea.
	page := c.Get(fmt.Sprintf("/admin/blog/articles/%d/edit", aid)).AssertOK()
	if strings.Contains(page.Body, "<script>alert(1)</script>") || strings.Contains(page.Body, `onclick="x()"`) || !strings.Contains(page.Body, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatal("editor admin harus menampilkan HTML yang sudah dibersihkan")
	}
	c.Post("/admin/blog/articles", arvestest.Form{"title": "Draft", "content": "<p>isi</p>", "category_id": fmt.Sprint(catID), "status": "draft"}).AssertRedirect("/admin/blog/articles")
	c.Post("/admin/blog/articles", arvestest.Form{"title": "", "content": "<p>isi panjang</p>", "category_id": ""}).AssertStatus(422).AssertSee("Judul wajib diisi", "isi panjang")

	// Komentar: bentuk JSON dengan article {id,title}, setujui dan hapus.
	cm := models.BlogComment{ArticleID: ptr(int64(aid)), UserName: "Rudi", Content: "Mantap <b>sekali</b>"}
	if err := database.For[models.BlogComment](e.app.DB).Create(ctx, &cm); err != nil {
		t.Fatal(err)
	}
	cl := jsonMap(t, c.Get("/api/admin/blog/comments?status=pending").AssertOK())["data"].([]any)
	first := cl[0].(map[string]any)
	if len(cl) != 1 || first["article"].(map[string]any)["title"] != "Judul Baru" || first["article_title"] != "Judul Baru" || first["story"] != nil {
		t.Fatalf("komentar = %v", cl)
	}
	c.JSON("PATCH", fmt.Sprintf("/api/admin/blog/comments/%d/toggle", cm.ID), nil).AssertOK().AssertSee("Komentar disetujui")
	c.Post(fmt.Sprintf("/admin/blog/comments/%d/toggle", cm.ID), nil).AssertRedirect("/admin/blog/comments")
	c.Get("/admin/blog/comments").AssertSee("Komentar disembunyikan", "Mantap sekali")
	c.JSON("DELETE", fmt.Sprintf("/api/admin/blog/comments/%d", cm.ID), nil).AssertOK()

	// Cerita dan halamannya.
	st := jsonMap(t, c.JSON("POST", "/api/admin/blog/stories", map[string]any{"title": "Petualangan", "category_id": catID}).AssertStatus(201))["data"].(map[string]any)
	sid := int(st["id"].(float64))
	if st["status"] != "draft" || st["total_pages"].(float64) != 0 {
		t.Fatalf("cerita = %v", st)
	}
	c.JSON("POST", fmt.Sprintf("/api/admin/blog/stories/%d/pages", sid), map[string]any{"content": ""}).AssertStatus(422)
	p1 := jsonMap(t, c.JSON("POST", fmt.Sprintf("/api/admin/blog/stories/%d/pages", sid), map[string]any{"page_num": 1, "title": "Awal", "content": "<p>Satu</p>"}).AssertStatus(201))
	if p1["total_pages"].(float64) != 1 {
		t.Fatalf("halaman = %v", p1)
	}
	c.Post(fmt.Sprintf("/admin/blog/stories/%d/pages", sid), arvestest.Form{"page_num": "2", "title": "Kedua", "content": "<p>Dua</p>"}).AssertRedirect(fmt.Sprintf("/admin/blog/stories/%d/pages", sid))
	sp := jsonMap(t, c.Get(fmt.Sprintf("/api/admin/blog/stories/%d", sid)).AssertOK())
	pages := sp["pages"].([]any)
	if len(pages) != 2 || sp["data"].(map[string]any)["category_name"] != "Tips Game" || sp["data"].(map[string]any)["total_pages"].(float64) != 2 {
		t.Fatalf("cerita lengkap = %v", sp)
	}
	pid1 := int(p1["data"].(map[string]any)["id"].(float64))
	c.Post(fmt.Sprintf("/admin/blog/stories/%d/pages/%d/move", sid, pid1), arvestest.Form{"dir": "down"}).AssertStatus(303)
	pl := jsonMap(t, c.Get(fmt.Sprintf("/api/admin/blog/stories/%d/pages", sid)))
	if pl["pages"].([]any)[0].(map[string]any)["title"] != "Kedua" || len(pl["data"].([]any)) != 2 {
		t.Fatalf("urutan halaman = %v", pl)
	}
	c.JSON("PUT", fmt.Sprintf("/api/admin/blog/stories/%d/pages/%d", sid, pid1), map[string]any{"content": "<p>Satu baru</p>"}).AssertOK().AssertSee(`"total_pages":2`)
	c.JSON("PUT", fmt.Sprintf("/api/admin/blog/stories/%d/pages/%d", sid+99, pid1), map[string]any{"content": "x"}).AssertStatus(404)
	c.JSON("DELETE", fmt.Sprintf("/api/admin/blog/stories/%d/pages/%d", sid, pid1), nil).AssertOK().AssertSee(`"total_pages":1`)
	c.JSON("PATCH", fmt.Sprintf("/api/admin/blog/stories/%d/toggle", sid), nil).AssertOK().AssertSee("Cerita berhasil di-published")

	c.JSON("DELETE", fmt.Sprintf("/api/admin/blog/categories/%d", catID), nil).AssertStatus(409).AssertSee("Kategori masih dipakai 2 artikel dan 1 cerita")
	c.JSON("DELETE", fmt.Sprintf("/api/admin/blog/stories/%d", sid), nil).AssertOK()
	if n, _ := database.For[models.BlogStoryPage](e.app.DB).Where("story_id", sid).Count(ctx); n != 0 {
		t.Fatal("halaman cerita ikut terhapus")
	}
	c.JSON("DELETE", fmt.Sprintf("/api/admin/blog/articles/%d", aid), nil).AssertOK()
	c.Get("/admin/blog").AssertSee("Blog Management", "Draft")
}
