package main

import (
	"context"
	"fmt"
	"testing"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// Blog lewat API aplikasi admin: draf dibaca, diterbitkan, diubah dan dihapus.
func TestAppBlog(t *testing.T) {
	e := setupToko(t)
	makeAdmin(t, e, "bos@toko.id")
	app := appClient(t, e, appToken(t, e, "bos@toko.id"))
	ctx := context.Background()

	cat := models.BlogCategory{Name: "Tips", Slug: "tips", Type: "both", IsActive: true}
	if err := database.For[models.BlogCategory](e.app.DB).Create(ctx, &cat); err != nil {
		t.Fatal(err)
	}
	app.Get("/api/app/blog/kategori").AssertOK().AssertSee("Tips")

	res := jsonMap(t, app.JSON("POST", "/api/app/blog/artikel", map[string]any{"title": "Hemat Kuota", "content": "<p>Isi rahasia</p>", "category_id": cat.ID}).AssertStatus(201))
	id := int(res["data"].(map[string]any)["id"].(float64))
	app.Get("/api/app/blog/artikel?status=draft").AssertOK().AssertSee("Hemat Kuota", `"draf":1`).AssertDontSee("Isi rahasia")
	app.Get(fmt.Sprintf("/api/app/blog/artikel/%d", id)).AssertOK().AssertSee("Isi rahasia", `"dari_penulis":false`)
	app.JSON("POST", fmt.Sprintf("/api/app/blog/artikel/%d", id), map[string]any{"status": "published"}).AssertOK().AssertSee(`"status":"published"`)
	app.Get("/api/app/blog/artikel").AssertOK().AssertSee(`"draf":0`)
	app.JSON("POST", fmt.Sprintf("/api/app/blog/artikel/%d/hapus", id), nil).AssertOK()
	app.Get(fmt.Sprintf("/api/app/blog/artikel/%d", id)).AssertStatus(404)

	res = jsonMap(t, app.JSON("POST", "/api/app/blog/cerita", map[string]any{"title": "Petualangan", "category_id": cat.ID}).AssertStatus(201))
	sid := int(res["data"].(map[string]any)["id"].(float64))
	res = jsonMap(t, app.JSON("POST", fmt.Sprintf("/api/app/blog/cerita/%d/halaman", sid), map[string]any{"content": "<p>Bab satu</p>", "page_num": 1}).AssertStatus(201))
	pid := int(res["data"].(map[string]any)["id"].(float64))
	app.JSON("POST", fmt.Sprintf("/api/app/blog/cerita/%d/halaman/%d", sid, pid), map[string]any{"content": "<p>Bab satu baru</p>"}).AssertOK()
	app.Get(fmt.Sprintf("/api/app/blog/cerita/%d", sid)).AssertOK().AssertSee("Bab satu baru", `"total_pages":1`)
	app.JSON("POST", fmt.Sprintf("/api/app/blog/cerita/%d", sid), map[string]any{"status": "published"}).AssertOK()
	app.Get("/api/app/blog/cerita").AssertOK().AssertSee("Petualangan", `"status":"published"`)
	app.JSON("POST", fmt.Sprintf("/api/app/blog/cerita/%d/halaman/%d/hapus", sid, pid), nil).AssertOK()
	app.JSON("POST", fmt.Sprintf("/api/app/blog/cerita/%d/hapus", sid), nil).AssertOK()

	// Tanpa token tidak bisa.
	appClient(t, e, "arv_salah").Get("/api/app/blog/artikel").AssertStatus(401)
}
