package main

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/picture"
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
// dan file aslinya ditimpa dengan nama yang sama.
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
	c.Get("/admin/profil-aplikasi").AssertOK().AssertSee("Ringankan gambar lama").AssertSee("Unduh salinan semua file")

	// Salinan diambil sebelum ditimpa: isinya file asli dengan nama yang sama.
	res := c.Get("/admin/profil-aplikasi/gambar/unduh").AssertOK()
	if got := isiZip(t, res.Body)["services/lama.png"]; got != string(besar) {
		t.Fatal("salinan tidak sama dengan aslinya", len(got))
	}
	e.c.Get("/admin/profil-aplikasi/gambar/unduh").AssertStatus(303)

	got := ringankan(t, c)
	if got.Diperkecil != 1 || got.Gagal != 0 || got.SesudahKB >= got.SebelumKB {
		t.Fatalf("laporan: %+v", got)
	}
	svc, _ = database.For[models.Service](e.app.DB).Find(ctx, s.svc.ID)
	if svc.Logo == nil || *svc.Logo != "/uploads/services/lama.png" {
		t.Fatal("alamat logo berubah", svc.Logo)
	}
	baru, err := os.ReadFile(filepath.Join(dir, "services", "lama.png"))
	if err != nil || len(baru) >= len(besar) {
		t.Fatal("file asli tidak ditimpa", len(baru), err)
	}
	if cfg, err := webp.DecodeConfig(bytes.NewReader(baru)); err != nil || cfg.Width != 600 {
		t.Fatal("isi bukan WebP yang diperkecil", cfg.Width, err)
	}
	if typ := e.c.Get(*svc.Logo).AssertOK().Header.Get("Content-Type"); typ != "image/webp" {
		t.Fatal("Content-Type", typ)
	}

	// Ditekan lagi: tidak ada yang berubah.
	if got := ringankan(t, c); got.Diperkecil != 0 || got.Gagal != 0 {
		t.Fatalf("laporan kedua: %+v", got)
	}
	if lagi, _ := os.ReadFile(filepath.Join(dir, "services", "lama.png")); !bytes.Equal(lagi, baru) {
		t.Fatal("file ditimpa lagi")
	}
	if sisa, _ := filepath.Glob(filepath.Join(dir, "services", ".ringan-*")); len(sisa) != 0 {
		t.Fatal("file sementara tertinggal", sisa)
	}
}

// Hasil versi lama di ringan/ dipindahkan ke alamat aslinya; hasil yang lebih
// besar atau rusak tidak pernah menimpa aslinya.
func TestGambarRinganFolderLama(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("UPLOAD_DIR", dir)
	t.Setenv("CLOUDINARY_CLOUD_NAME", "")
	gambar.Jeda = 0
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	c, _ := adminClient(t, e)
	besar := pngBesar(t, 2400, 800)
	ringan, ok, err := picture.Shrink(besar, picture.Options{MaxWidth: 600, MaxHeight: 800, Quality: 82})
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	tulis := func(name string, data []byte) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o640); err != nil {
			t.Fatal(err)
		}
	}
	kecil := pngBesar(t, 8, 8)
	rusak := []byte("bukan gambar")
	tulis("services/a.png", besar)
	tulis("ringan/services/a.png.webp", ringan)
	tulis("services/b.png", kecil)
	tulis("ringan/services/b.png.webp", ringan) // lebih besar dari aslinya
	tulis("services/c.png", besar)
	tulis("ringan/services/c.png.webp", rusak)
	set := func(col, v string) {
		if _, err := database.For[models.Service](e.app.DB).Where("id", s.svc.ID).Update(ctx, map[string]any{col: v}); err != nil {
			t.Fatal(err)
		}
	}
	set("banner", "/uploads/ringan/services/a.png.webp")
	set("icon", "/uploads/ringan/services/b.png.webp")
	set("logo", "/uploads/ringan/services/c.png.webp")

	if got := ringankan(t, c); got.Gagal != 0 {
		t.Fatalf("laporan: %+v", got)
	}
	svc, _ := database.For[models.Service](e.app.DB).Find(ctx, s.svc.ID)
	if *svc.Banner != "/uploads/services/a.png" || *svc.Icon != "/uploads/services/b.png" || *svc.Logo != "/uploads/services/c.png" {
		t.Fatal("alamat", *svc.Logo, *svc.Icon, *svc.Banner)
	}
	baca := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if !bytes.Equal(baca("services/a.png"), ringan) {
		t.Fatal("a tidak ditimpa dengan hasil lama")
	}
	if got := baca("services/b.png"); len(got) > len(kecil) || bytes.Equal(got, ringan) {
		t.Fatal("b ditimpa dengan hasil yang lebih besar")
	}
	if cfg, err := webp.DecodeConfig(bytes.NewReader(baca("services/c.png"))); err != nil || cfg.Width != 600 {
		t.Fatal("c harus diperkecil dari aslinya", cfg.Width, err)
	}
}

func ringankan(t *testing.T, c *arvestest.Client) gambar.Laporan {
	t.Helper()
	c.Post("/admin/profil-aplikasi/gambar/ringankan", nil).AssertRedirect("/admin/profil-aplikasi")
	for batas := time.Now().Add(2 * time.Minute); gambar.Keadaan().Jalan && time.Now().Before(batas); {
		time.Sleep(10 * time.Millisecond)
	}
	got := gambar.Keadaan()
	if got.Jalan {
		t.Fatal("tidak selesai")
	}
	return got
}

func isiZip(t *testing.T, body string) map[string]string {
	t.Helper()
	z, err := zip.NewReader(strings.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = string(data)
	}
	return out
}
