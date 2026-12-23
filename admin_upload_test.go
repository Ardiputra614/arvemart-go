package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

func TestAdminCloudinaryUploads(t *testing.T) {
	cloud := newFakeCloud(t)
	e := setupToko(t)
	s := e.seed(t)
	c, _ := adminClient(t, e)
	ctx := context.Background()
	month := time.Now().Format("2006/01")

	// Banner baru dengan gambar lewat API multipart.
	r := multipartReq(t, c, "POST", "/api/admin/banners", map[string]string{"title": "Promo", "link": "/mobile-legends", "order": "1"},
		map[string][]byte{"image": pngBytes}, true).AssertStatus(201)
	b := jsonMap(t, r)["data"].(map[string]any)
	if !strings.HasPrefix(b["image"].(string), "https://res.cloudinary.com/toko/image/upload/v1/arvemart/banners/"+month+"/img") || b["image_public_id"] != "arvemart/banners/"+month+"/img1" {
		t.Fatalf("banner = %v", b)
	}
	bid := int(b["id"].(float64))
	// File bukan gambar ditolak (isi asli diperiksa, bukan nama).
	multipartReq(t, c, "POST", "/api/admin/banners", map[string]string{"title": "X"}, map[string][]byte{"image": []byte("<svg onload=alert(1)>")}, true).
		AssertStatus(400).AssertSee("Tipe file tidak didukung")
	big := make([]byte, 6<<20)
	copy(big, pngBytes)
	multipartReq(t, c, "POST", "/api/admin/banners", map[string]string{"title": "X"}, map[string][]byte{"image": big}, true).
		AssertStatus(400).AssertSee("Ukuran file maksimal 5MB")
	c.JSON("POST", "/api/admin/banners", map[string]any{"title": "Link jahat", "link": "javascript:alert(1)"}).AssertStatus(400)

	// Ganti gambar lewat form halaman: gambar lama dihapus memakai public_id.
	multipartReq(t, c, "POST", fmt.Sprintf("/admin/banners/%d", bid), map[string]string{"title": "Promo 2", "is_active": "1"},
		map[string][]byte{"image": pngBytes}, false).AssertRedirect("/admin/banners")
	ups, gone := cloud.state()
	if len(ups) != 2 || strings.Join(gone, ",") != "arvemart/banners/"+month+"/img1" {
		t.Fatalf("upload %v hapus %v", ups, gone)
	}
	got, _ := database.For[models.Banner](e.app.DB).Find(ctx, bid)
	if got.Title != "Promo 2" || deref(got.ImagePublicID) != "arvemart/banners/"+month+"/img2" {
		t.Fatalf("banner setelah edit = %+v", got)
	}
	// Hapus gambar saja, lalu hapus banner.
	multipartReq(t, c, "PUT", fmt.Sprintf("/api/admin/banners/%d", bid), map[string]string{"remove_image": "1"}, nil, true).AssertOK().AssertSee(`"image":null`)
	c.JSON("DELETE", fmt.Sprintf("/api/admin/banners/%d", bid), nil).AssertOK()
	if _, gone = cloud.state(); len(gone) != 2 {
		t.Fatalf("gambar yang dihapus = %v", gone)
	}

	// Logo metode bayar, logo dan ikon layanan, upload umum dan blog.
	m := jsonMap(t, multipartReq(t, c, "POST", "/api/admin/payment-method", map[string]string{"name": "GoPay", "code": "gopay", "type": "ewallet"},
		map[string][]byte{"logo": pngBytes}, true).AssertStatus(201))["data"].(map[string]any)
	if !strings.Contains(m["logo"].(string), "payment-methods/"+month) || m["logo_public_id"] == nil {
		t.Fatalf("logo metode = %v", m)
	}
	if _, err := database.For[models.Service](e.app.DB).Where("id", s.svc.ID).Update(ctx, map[string]any{"logo": "https://res.cloudinary.com/toko/image/upload/v9/services/lama.png"}); err != nil {
		t.Fatal(err)
	}
	multipartReq(t, c, "PUT", fmt.Sprintf("/api/admin/services/%d", s.svc.ID), map[string]string{"is_popular": "0"},
		map[string][]byte{"logo": pngBytes, "icon": pngBytes}, true).AssertOK()
	svc, _ := database.For[models.Service](e.app.DB).Find(ctx, s.svc.ID)
	if !strings.Contains(deref(svc.Logo), "arvemart/services/"+month) || !strings.Contains(deref(svc.Icon), "services/"+month) || svc.IsPopular {
		t.Fatalf("layanan = %+v", svc)
	}
	// Logo lama layanan (URL Cloudinary tanpa public_id) dihapus dari URL-nya.
	if _, gone = cloud.state(); gone[len(gone)-1] != "services/lama" {
		t.Fatalf("logo lama layanan tidak dihapus: %v", gone)
	}
	u := jsonMap(t, multipartReq(t, c, "POST", "/api/admin/upload", nil, map[string][]byte{"logo": pngBytes}, true).AssertStatus(201))
	if u["message"] != "Upload berhasil" || !strings.Contains(u["url"].(string), "branding/"+month) {
		t.Fatalf("upload = %v", u)
	}
	bu := jsonMap(t, multipartReq(t, c, "POST", "/api/admin/blog/upload", nil, map[string][]byte{"image": pngBytes}, true).AssertStatus(201))
	if bu["data"].(map[string]any)["url"] != bu["url"] || !strings.Contains(bu["url"].(string), "blog/"+month) {
		t.Fatalf("blog upload = %v", bu)
	}
	multipartReq(t, c, "POST", "/api/admin/upload", nil, nil, true).AssertStatus(400).AssertSee("File wajib diupload (field: logo)")

	// Logo profil lewat form: logo lama diganti dan dihapus.
	multipartReq(t, c, "POST", "/admin/profil-aplikasi", map[string]string{"application_name": "Arvemart"}, map[string][]byte{"logo_file": pngBytes}, false).
		AssertRedirect("/admin/profil-aplikasi")
	if p := models.Profil(ctx); !strings.Contains(p.Logo, "branding/"+month) {
		t.Fatalf("logo profil = %q", p.Logo)
	}
}

func TestAdminLocalUploadWithoutCloudinary(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("UPLOAD_DIR", dir)
	t.Setenv("CLOUDINARY_CLOUD_NAME", "")
	e := setupToko(t)
	e.seed(t)
	c, _ := adminClient(t, e)
	r := jsonMap(t, multipartReq(t, c, "POST", "/api/admin/banners", map[string]string{"title": "Lokal"}, map[string][]byte{"image": pngBytes}, true).AssertStatus(201))
	img := r["data"].(map[string]any)["image"].(string)
	if !strings.HasPrefix(img, "/uploads/banners/") || !strings.HasSuffix(img, ".png") {
		t.Fatalf("url lokal = %s", img)
	}
	file := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(img, "/uploads/")))
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
	guest := arvestest.New(t, routesHandler(e.app))
	if got := guest.Get(img).AssertOK(); got.Body != string(pngBytes) {
		t.Fatal("gambar lokal tidak disajikan")
	}
	guest.Get("/uploads/banners/").AssertStatus(404)
	guest.Get("/uploads/../go.mod").AssertStatus(404)
	c.JSON("DELETE", fmt.Sprintf("/api/admin/banners/%d", int(r["data"].(map[string]any)["id"].(float64))), nil).AssertOK()
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("file lokal tidak dihapus")
	}
}
