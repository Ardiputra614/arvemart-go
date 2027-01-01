package admin

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/picture"
	"github.com/Ardiputra614/arves-go/validate"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/services/cloudinary"
	"arvemart-go/app/services/gambar"
)

// Batas upload sama dengan lib/upload.ts: 5 MB, gambar JPG/PNG/WEBP/GIF.
// SVG tidak diterima (bisa membawa script); Next dulu menerimanya.
const maxUpload = 5 << 20

var imageRules = web.UploadRules{MaxSize: maxUpload, Types: []string{"image/jpeg", "image/png", "image/webp", "image/gif"}}

// image adalah gambar yang sudah disimpan.
type image struct {
	URL      string
	PublicID string // kosong untuk R2 dan simpanan lokal
}

// upload menyimpan file dari field form: isi file dicek dengan
// web.UploadRules (tipe asli dan ukuran), lalu disimpan ke folder
// "{folder}/{tahun}/{bulan}": di R2 bila diatur, kalau tidak di Cloudinary,
// kalau tidak di UploadDir. R2 dan UploadDir disajikan di /uploads/....
func (a *Admin) upload(c *web.Context, field, folder string) (image, error) {
	tmp, err := os.MkdirTemp("", "arvemart-upload-")
	if err != nil {
		return image{}, err
	}
	defer os.RemoveAll(tmp)
	name, err := c.SaveUpload(field, tmp, imageRules)
	if err != nil {
		var ve validate.Errors
		if errors.As(err, &ve) {
			return image{}, fail(http.StatusBadRequest, uploadMessage(ve.First(field)))
		}
		return image{}, err
	}
	// Diperkecil jadi WebP sebelum disimpan; kalau gagal, file asli dipakai.
	name = a.ringankan(tmp, name, gambar.Kotak(folder, field))
	saved := filepath.Join(tmp, name)
	now := time.Now()
	rel := path.Join(folder, now.Format("2006"), now.Format("01"), name)
	if disk := a.R2(); disk != nil {
		f, err := os.Open(saved)
		if err != nil {
			return image{}, err
		}
		defer f.Close()
		if err := disk.Put(rel, f); err != nil {
			a.log().Warn("[UPLOAD] gagal ke R2", "error", err)
			return image{}, fail(http.StatusBadGateway, "Upload gagal. Coba lagi sebentar lagi.")
		}
		return image{URL: "/uploads/" + rel}, nil
	}
	cloud := a.Cloud()
	if cloud.Configured() {
		data, err := os.ReadFile(saved)
		if err != nil {
			return image{}, err
		}
		_, header, _ := c.Request.FormFile(field)
		filename := name
		if header != nil && header.Filename != "" {
			filename = safeName(header.Filename, filepath.Ext(name))
		}
		res, err := cloud.Upload(c.Context(), data, filename, folder)
		if err != nil {
			a.log().Warn("[UPLOAD] gagal ke Cloudinary", "error", err)
			return image{}, fail(http.StatusBadGateway, "Upload gagal: "+err.Error())
		}
		return image{URL: res.URL, PublicID: res.PublicID}, nil
	}
	dst := filepath.Join(a.UploadDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return image{}, err
	}
	if err := os.Rename(saved, dst); err != nil {
		data, rerr := os.ReadFile(saved)
		if rerr != nil {
			return image{}, err
		}
		if err := os.WriteFile(dst, data, 0o640); err != nil {
			return image{}, err
		}
	}
	return image{URL: "/uploads/" + rel}, nil
}

// ringankan mengganti file di dir dengan versi WebP yang lebih kecil dan
// mengembalikan nama file yang harus dipakai.
func (a *Admin) ringankan(dir, name string, box picture.Options) string {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return name
	}
	out, ok, err := picture.Shrink(data, box)
	if err != nil {
		a.log().Warn("[UPLOAD] gambar tidak bisa diperkecil, file asli dipakai", "error", err)
	}
	if !ok {
		return name
	}
	next := strings.TrimSuffix(name, filepath.Ext(name)) + ".webp"
	if err := os.WriteFile(filepath.Join(dir, next), out, 0o600); err != nil {
		return name
	}
	return next
}

func uploadMessage(m string) string {
	switch {
	case strings.Contains(m, "too large"):
		return "Ukuran file maksimal 5MB"
	case strings.Contains(m, "type"):
		return "Tipe file tidak didukung (pakai JPG, PNG, WEBP atau GIF)"
	case strings.Contains(m, "required"), strings.Contains(m, "empty"):
		return "File wajib diupload"
	}
	return "File tidak bisa dibaca"
}

// safeName membuat nama file yang rapi untuk use_filename Cloudinary.
func safeName(name, ext string) string {
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	var b strings.Builder
	for _, r := range base {
		if b.Len() >= 40 {
			break
		}
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		s = "upload"
	}
	return s + ext
}

// removeImage menghapus gambar lama setelah data baru tersimpan: memakai
// public_id yang tersimpan, atau public_id dari URL Cloudinary, atau file
// lokal di /uploads/. Gagal hapus hanya dicatat.
func (a *Admin) removeImage(ctx context.Context, url, publicID string) {
	url = strings.TrimSpace(url)
	if url == "" && publicID == "" {
		return
	}
	cloud := a.Cloud()
	if publicID == "" && cloudinary.IsCloudinaryURL(url) {
		publicID = cloudinary.ExtractPublicID(url)
	}
	if publicID != "" {
		if !cloud.Configured() {
			return
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		if err := cloud.Destroy(ctx, publicID); err != nil {
			a.log().Warn("[UPLOAD] gagal hapus gambar lama", "public_id", publicID, "error", err)
		}
		return
	}
	if rel, ok := strings.CutPrefix(url, "/uploads/"); ok {
		if disk := a.R2(); disk != nil {
			if err := disk.Delete(rel); err != nil {
				a.log().Warn("[UPLOAD] gagal hapus gambar di R2", "file", rel, "error", err)
			}
		}
		root, err := os.OpenRoot(a.UploadDir)
		if err != nil {
			return
		}
		defer root.Close()
		_ = root.Remove(filepath.FromSlash(rel))
	}
}

// Uploads menyajikan gambar R2 dan lokal di /uploads/... (tanpa daftar
// folder). Dengan R2 diatur, R2 dibaca dulu; file lama yang belum
// dipindahkan tetap dibaca dari UploadDir.
func (a *Admin) Uploads(c *web.Context) error {
	rel := strings.TrimPrefix(c.Request.URL.Path, "/uploads/")
	if rel == "" || strings.HasSuffix(rel, "/") {
		return web.Abort(http.StatusNotFound, "Not Found")
	}
	var remote error
	if disk, typ := a.R2(), gambar.Tipe(rel); disk != nil && typ != "" {
		var body io.ReadCloser
		if body, remote = disk.Open(rel); remote == nil {
			defer body.Close()
			isi := bufio.NewReader(body)
			head, _ := isi.Peek(512)
			typ = gambar.TipeIsi(head, rel)
			c.SetHeader("Cache-Control", "public, max-age=2592000")
			c.SetHeader("Content-Type", typ)
			c.SetHeader("X-Content-Type-Options", "nosniff")
			if typ == "image/svg+xml" {
				c.SetHeader("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
			}
			_, err := io.Copy(c.Response, isi)
			return err
		}
		if !errors.Is(remote, os.ErrNotExist) {
			a.log().Warn("[UPLOAD] gagal baca dari R2", "file", rel, "error", remote)
		}
	}
	root, err := os.OpenRoot(a.UploadDir)
	if err != nil {
		return web.Abort(http.StatusNotFound, "Not Found")
	}
	defer root.Close()
	f, err := root.Open(filepath.FromSlash(rel))
	if err != nil {
		return web.Abort(http.StatusNotFound, "Not Found")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		return web.Abort(http.StatusNotFound, "Not Found")
	}
	c.SetHeader("Cache-Control", "public, max-age=2592000")
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if typ := gambar.TipeIsi(head[:n], rel); typ != "" {
		c.SetHeader("Content-Type", typ)
	}
	http.ServeContent(c.Response, c.Request, st.Name(), st.ModTime(), f)
	return nil
}

// imgCols menjelaskan satu gambar di tabel: field form, checkbox hapus,
// folder Cloudinary, kolom URL dan kolom public_id (boleh kosong).
type imgCols struct {
	field, remove, folder, url, pid string
}

// changeImage mengisi vals bila ada file baru atau gambar diminta dihapus.
// fresh adalah gambar yang baru diunggah (dihapus lagi bila simpan gagal),
// stale adalah gambar lama yang dihapus setelah simpan berhasil.
func (a *Admin) changeImage(c *web.Context, in *Input, k imgCols, oldURL, oldPID string, vals map[string]any) (fresh, stale image, err error) {
	if _, ok := in.Files[k.field]; ok {
		fresh, err = a.upload(c, k.field, k.folder)
		if err != nil {
			return fresh, stale, err
		}
		vals[k.url] = fresh.URL
		if k.pid != "" {
			vals[k.pid] = nilIfEmpty(fresh.PublicID)
		}
		return fresh, image{URL: oldURL, PublicID: oldPID}, nil
	}
	if k.remove != "" && in.Truthy(k.remove, false) {
		vals[k.url] = nil
		if k.pid != "" {
			vals[k.pid] = nil
		}
		return fresh, image{URL: oldURL, PublicID: oldPID}, nil
	}
	return fresh, stale, nil
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// drop menghapus gambar (dipakai setelah simpan berhasil atau gagal).
func (a *Admin) drop(c *web.Context, img image) {
	if img.URL != "" || img.PublicID != "" {
		a.removeImage(c.Context(), img.URL, img.PublicID)
	}
}
