package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/gambar"
)

func fakeR2(t *testing.T) func() map[string]string {
	t.Helper()
	var mu sync.Mutex
	files := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		key := strings.TrimPrefix(r.URL.Path, "/gambar/")
		switch r.Method {
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			files[key] = string(b)
		case http.MethodDelete:
			delete(files, key)
			w.WriteHeader(204)
		default:
			if r.URL.Query().Get("list-type") == "2" {
				daftarPalsu(w, r.URL.Query().Get("continuation-token"), files)
				return
			}
			b, ok := files[key]
			if !ok {
				w.WriteHeader(404)
				return
			}
			_, _ = io.WriteString(w, b)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("R2_ENDPOINT", srv.URL)
	t.Setenv("R2_BUCKET", "gambar")
	t.Setenv("R2_ACCESS_KEY_ID", "k")
	t.Setenv("R2_SECRET_ACCESS_KEY", "s")
	return func() map[string]string {
		mu.Lock()
		defer mu.Unlock()
		out := map[string]string{}
		for k, v := range files {
			out[k] = v
		}
		return out
	}
}

// daftarPalsu menjawab ListObjectsV2, dua file per halaman.
func daftarPalsu(w io.Writer, token string, files map[string]string) {
	var keys []string
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	start, _ := strconv.Atoi(token)
	end := min(start+2, len(keys))
	_, _ = io.WriteString(w, "<ListBucketResult>")
	for _, k := range keys[start:end] {
		var name strings.Builder
		_ = xml.EscapeText(&name, []byte(k))
		fmt.Fprintf(w, "<Contents><Key>%s</Key><Size>%d</Size></Contents>", name.String(), len(files[k]))
	}
	fmt.Fprintf(w, "<IsTruncated>%t</IsTruncated><NextContinuationToken>%d</NextContinuationToken></ListBucketResult>", end < len(keys), end)
}

// Salinan berisi semua file di R2 (juga yang tidak dipakai di database) dan di
// folder server.
func TestUnduhSalinanSemuaFile(t *testing.T) {
	stored := fakeR2(t)
	dir := t.TempDir()
	t.Setenv("UPLOAD_DIR", dir)
	e := setupToko(t)
	e.seed(t)
	c, _ := adminClient(t, e)
	disk := gambar.R2()
	for name, isi := range map[string]string{"blog-image/foto kopi.webp": "satu", "services/a.png": "dua", "sama.txt": "sama"} {
		if err := disk.Put(name, strings.NewReader(isi)); err != nil {
			t.Fatal(name, err)
		}
	}
	// Penanda folder seperti buatan dashboard: tidak ikut masuk zip.
	req, _ := http.NewRequest(http.MethodPut, os.Getenv("R2_ENDPOINT")+"/gambar/blog-image/", nil)
	if res, err := http.DefaultClient.Do(req); err != nil {
		t.Fatal(err)
	} else {
		res.Body.Close()
	}
	for name, isi := range map[string]string{"services/a.png": "versi lama", "sama.txt": "sama", "lokal/b.gif": "hanya di server",
		".ringan-123": "sementara"} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(isi), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	res := c.Get("/admin/profil-aplikasi/gambar/unduh").AssertOK()
	want := map[string]string{"blog-image/foto kopi.webp": "satu", "services/a.png": "dua", "sama.txt": "sama",
		"versi-server/services/a.png": "versi lama", "lokal/b.gif": "hanya di server"}
	if got := isiZip(t, res.Body); !maps.Equal(got, want) {
		t.Fatalf("isi zip: %v (bucket %v)", got, stored())
	}
	e.c.Get("/admin/profil-aplikasi/gambar/unduh").AssertStatus(303)
}

// Yang tidak bisa disalin disebut di GAGAL.txt, dan daftar R2 yang gagal
// dibaca tidak menghasilkan zip kosong.
func TestUnduhSalinanMelaporkanGagal(t *testing.T) {
	stored := fakeR2(t)
	var zipBuf bytes.Buffer
	if err := gambar.R2().Put("ada.txt", strings.NewReader("ada")); err != nil {
		t.Fatal(err)
	}
	gagal, err := gambar.Salin(&zipBuf, gambar.R2(), t.TempDir(),
		[]gambar.Objek{{Nama: "ada.txt", Ukuran: 3}, {Nama: "hilang.txt", Ukuran: 1}, {Nama: "ada.txt", Ukuran: 99}})
	if err != nil || len(gagal) != 2 {
		t.Fatal(gagal, err, stored())
	}
	isi := isiZip(t, zipBuf.String())
	if len(isi) != 2 || isi["ada.txt"] != "ada" || !strings.Contains(isi["GAGAL.txt"], "hilang.txt") ||
		!strings.Contains(isi["GAGAL.txt"], "3 dari 99") {
		t.Fatal(isi)
	}
	t.Setenv("R2_ENDPOINT", "http://127.0.0.1:1")
	if _, err := gambar.DaftarR2(gambar.R2()); err == nil {
		t.Fatal("R2 mati harus galat, bukan daftar kosong")
	}
}

func TestAdminUploadsGoToR2(t *testing.T) {
	stored := fakeR2(t)
	cloud := newFakeCloud(t) // R2 diutamakan walau Cloudinary masih diatur
	e := setupToko(t)
	e.seed(t)
	c, _ := adminClient(t, e)

	r := multipartReq(t, c, "POST", "/api/admin/banners", map[string]string{"title": "Promo", "order": "1"},
		map[string][]byte{"image": pngBytes}, true).AssertStatus(201)
	b := jsonMap(t, r)["data"].(map[string]any)
	url := b["image"].(string)
	if !strings.HasPrefix(url, "/uploads/banners/") || b["image_public_id"] != nil {
		t.Fatalf("banner = %v", b)
	}
	key := strings.TrimPrefix(url, "/uploads/")
	if ups, _ := cloud.state(); stored()[key] != string(pngBytes) || len(ups) != 0 {
		t.Fatalf("tidak tersimpan di R2: %v %v", stored(), ups)
	}
	if got := c.Get(url).AssertOK(); got.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("header = %v", got.Header)
	}
	c.Get("/uploads/banners/tidak-ada.png").AssertStatus(404)

	// Hapus banner: objek di R2 ikut terhapus.
	c.JSON("DELETE", fmt.Sprintf("/api/admin/banners/%d", int(b["id"].(float64))), nil).AssertOK()
	if len(stored()) != 0 {
		t.Fatalf("objek masih ada: %v", stored())
	}
}

func TestPindahGambarKeR2(t *testing.T) {
	stored := fakeR2(t)
	dir := t.TempDir()
	t.Setenv("UPLOAD_DIR", dir)
	t.Setenv("CLOUDINARY_CLOUD_NAME", "toko")
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	_ = os.MkdirAll(filepath.Join(dir, "services"), 0o750)
	_ = os.WriteFile(filepath.Join(dir, "services", "lama.png"), pngBytes, 0o640)

	const logo = "https://res.cloudinary.com/toko/image/upload/v9/arvemart/services/logo.png"
	const lain = "https://res.cloudinary.com/orang-lain/image/upload/v1/x.png"
	if _, err := database.For[models.Service](e.app.DB).Where("id", s.svc.ID).Update(ctx, map[string]any{"logo": logo, "logo_public_id": "arvemart/services/logo", "icon": lain}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.app.DB.Exec(ctx, "UPDATE profil_aplikasis SET logo = ?", logo); err != nil {
		t.Fatal(err)
	}
	orig := gambar.Unduh
	diambil := []string{}
	gambar.Unduh = func(_ context.Context, u string) ([]byte, error) {
		diambil = append(diambil, u)
		return pngBytes, nil
	}
	defer func() { gambar.Unduh = orig }()

	var out strings.Builder
	if err := gambar.Pindah(ctx, e.app.DB, gambar.R2(), dir, false, &out); err != nil || len(stored()) != 0 || len(diambil) != 0 {
		t.Fatalf("tanpa --yes tidak boleh mengubah: %v %s", err, out.String())
	}
	if err := gambar.Pindah(ctx, e.app.DB, gambar.R2(), dir, true, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	svc, _ := database.For[models.Service](e.app.DB).Find(ctx, s.svc.ID)
	url := deref(svc.Logo)
	if !strings.HasPrefix(url, "/uploads/cloudinary/") || svc.LogoPublicID != nil || deref(svc.Icon) != lain {
		t.Fatalf("layanan = %v %v", url, deref(svc.Icon))
	}
	if len(diambil) != 1 || !strings.Contains(diambil[0], "/upload/c_limit,q_auto,w_1600/v9/") {
		t.Fatalf("unduhan = %v", diambil)
	}
	got := stored()
	if len(got) != 2 || got["services/lama.png"] == "" || got[strings.TrimPrefix(url, "/uploads/")] == "" {
		t.Fatalf("isi R2: %d", len(got))
	}
	if _, err := os.Stat(filepath.Join(dir, "services", "lama.png")); err != nil {
		t.Fatal("file asli tidak boleh dihapus")
	}
	out.Reset()
	if err := gambar.Pindah(ctx, e.app.DB, gambar.R2(), dir, true, &out); err != nil || len(diambil) != 1 || !strings.Contains(out.String(), "0 disalin, 1 sudah ada") {
		t.Fatalf("jalan kedua: %v\n%s", err, out.String())
	}
}

// "Ringankan gambar lama" menimpa objek R2 dengan nama yang sama, disajikan
// sebagai WebP walau namanya .png; salinan aslinya bisa diunduh dulu.
func TestRingankanMenimpaDiR2(t *testing.T) {
	stored := fakeR2(t)
	t.Setenv("UPLOAD_DIR", t.TempDir())
	t.Setenv("CLOUDINARY_CLOUD_NAME", "")
	gambar.Jeda = 0
	e := setupToko(t)
	s := e.seed(t)
	c, _ := adminClient(t, e)
	besar := pngBesar(t, 2400, 800)
	if err := gambar.R2().Put("services/lama.png", bytes.NewReader(besar)); err != nil {
		t.Fatal(err)
	}
	if _, err := database.For[models.Service](e.app.DB).Where("id", s.svc.ID).Update(context.Background(),
		map[string]any{"logo": "/uploads/services/lama.png"}); err != nil {
		t.Fatal(err)
	}
	res := c.Get("/admin/profil-aplikasi/gambar/unduh").AssertOK()
	if isiZip(t, res.Body)["services/lama.png"] != string(besar) {
		t.Fatal("salinan tidak sama dengan aslinya")
	}
	if got := ringankan(t, c); got.Diperkecil != 1 || got.Gagal != 0 {
		t.Fatalf("laporan: %+v", got)
	}
	baru := stored()["services/lama.png"]
	if len(stored()) != 1 || len(baru) >= len(besar) || http.DetectContentType([]byte(baru)) != "image/webp" {
		t.Fatal("objek tidak ditimpa", len(stored()), len(baru))
	}
	got := c.Get("/uploads/services/lama.png").AssertOK()
	if got.Header.Get("Content-Type") != "image/webp" || got.Body != baru {
		t.Fatal("sajian", got.Header.Get("Content-Type"), len(got.Body))
	}
}
