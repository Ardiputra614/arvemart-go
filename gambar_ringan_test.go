package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/database"
	"golang.org/x/image/webp"

	"arvemart-go/app/models"
	"arvemart-go/app/services/gambar"
)

func pngBesar(t *testing.T, w, h int) []byte {
	t.Helper()
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.SetNRGBA(x, y, color.NRGBA{uint8(x * y), uint8(x ^ y), uint8(x + y), 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Upload baru otomatis jadi WebP; gambar lama diperkecil lewat tombol admin,
// file aslinya tetap ada dan bisa dipakai lagi.
func TestGambarRingan(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("UPLOAD_DIR", dir)
	t.Setenv("CLOUDINARY_CLOUD_NAME", "")
	gambar.Jeda = 0
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	c, _ := adminClient(t, e)
	besar := pngBesar(t, 2400, 800)

	id := "/admin/services/" + strconv.FormatInt(s.svc.ID, 10)
	multipartReq(t, c, "PUT", "/api/admin/services/"+strconv.FormatInt(s.svc.ID, 10), nil, map[string][]byte{"banner": besar}, true).AssertOK()
	svc, err := database.For[models.Service](e.app.DB).Find(ctx, s.svc.ID)
	if err != nil || svc.Banner == nil || !strings.HasSuffix(*svc.Banner, ".webp") {
		t.Fatalf("banner baru: %v %v", svc.Banner, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, strings.TrimPrefix(*svc.Banner, "/uploads/")))
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err := webp.DecodeConfig(bytes.NewReader(data)); err != nil || cfg.Width != 1920 || cfg.Height != 640 {
		t.Fatal("ukuran banner", cfg.Width, cfg.Height, err)
	}
	if body := e.c.Get("/mobile-legends").AssertOK().Body; !strings.Contains(body, *svc.Banner) || strings.Contains(body, "blur-md") {
		t.Fatal("banner tidak tampil di halaman pesan")
	}
	c.Get(id + "/edit").AssertOK().AssertSee("Banner halaman pesan")

	// Gambar lama: ditaruh langsung di disk, seperti upload sebelum ada fitur ini.
	if err := os.MkdirAll(filepath.Join(dir, "services"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "services", "lama.png"), besar, 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := database.For[models.Service](e.app.DB).Where("id", s.svc.ID).Update(ctx, map[string]any{"logo": "/uploads/services/lama.png"}); err != nil {
		t.Fatal(err)
	}
	c.Get("/admin/profil-aplikasi").AssertOK().AssertSee("Ringankan gambar lama")
	c.Post("/admin/profil-aplikasi/gambar/ringankan", nil).AssertRedirect("/admin/profil-aplikasi")
	for batas := time.Now().Add(2 * time.Minute); gambar.Keadaan().Jalan && time.Now().Before(batas); {
		time.Sleep(10 * time.Millisecond)
	}
	got := gambar.Keadaan()
	if got.Jalan || got.Diperkecil != 1 || got.SesudahKB >= got.SebelumKB {
		t.Fatalf("laporan: %+v", got)
	}
	svc, _ = database.For[models.Service](e.app.DB).Find(ctx, s.svc.ID)
	if svc.Logo == nil || *svc.Logo != "/uploads/ringan/services/lama.png.webp" {
		t.Fatal("alamat logo", svc.Logo)
	}
	e.c.Get(*svc.Logo).AssertOK()
	if _, err := os.Stat(filepath.Join(dir, "services", "lama.png")); err != nil {
		t.Fatal("file asli hilang", err)
	}

	c.Post("/admin/profil-aplikasi/gambar/kembalikan", nil).AssertRedirect("/admin/profil-aplikasi")
	svc, _ = database.For[models.Service](e.app.DB).Find(ctx, s.svc.ID)
	if svc.Logo == nil || *svc.Logo != "/uploads/services/lama.png" {
		t.Fatal("tidak kembali ke asli", svc.Logo)
	}
}
