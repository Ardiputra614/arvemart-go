// Package gambar mengatur tempat simpan gambar di Cloudflare R2 (disk S3 bawaan ARVES GO) dan memindahkan
// gambar lama ke sana. Bucket tetap privat: gambar disajikan aplikasi di /uploads/....
package gambar

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/storage"
)

var envNames = []string{"R2_ACCOUNT_ID", "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY", "R2_BUCKET"}

var client = &http.Client{Timeout: time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// R2 mengembalikan disk R2 dari env, atau nil bila belum diatur. R2_ENDPOINT (opsional) menggantikan alamat
// dari R2_ACCOUNT_ID, mis. bucket yurisdiksi EU.
func R2() *storage.S3 {
	v := func(k string) string { return strings.TrimSpace(os.Getenv(k)) }
	ep := strings.TrimRight(v("R2_ENDPOINT"), "/")
	if ep == "" && v("R2_ACCOUNT_ID") != "" {
		ep = "https://" + v("R2_ACCOUNT_ID") + ".r2.cloudflarestorage.com"
	}
	if ep == "" || v("R2_ACCESS_KEY_ID") == "" || v("R2_SECRET_ACCESS_KEY") == "" || v("R2_BUCKET") == "" {
		return nil
	}
	return &storage.S3{Endpoint: ep, Region: "auto", Bucket: v("R2_BUCKET"), Key: v("R2_ACCESS_KEY_ID"),
		Secret: v("R2_SECRET_ACCESS_KEY"), PathStyle: true, Client: client}
}

// Kurang: nama variabel yang masih kosong bila baru sebagian yang diisi.
func Kurang() []string {
	var missing []string
	filled := false
	for _, k := range envNames {
		if strings.TrimSpace(os.Getenv(k)) != "" {
			filled = true
		} else if k != "R2_ACCOUNT_ID" || strings.TrimSpace(os.Getenv("R2_ENDPOINT")) == "" {
			missing = append(missing, k)
		}
	}
	if !filled {
		return nil
	}
	return missing
}

var types = map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp",
	".gif": "image/gif", ".avif": "image/avif", ".ico": "image/x-icon", ".svg": "image/svg+xml"}

// Tipe adalah Content-Type gambar menurut ekstensinya, "" bila bukan gambar.
func Tipe(name string) string { return types[strings.ToLower(path.Ext(name))] }

// TipeIsi adalah Content-Type gambar menurut isinya: gambar yang sudah
// diringankan tetap bernama .png atau .jpg tetapi isinya WebP. Bila isinya
// tidak dikenali sebagai gambar (mis. SVG), dipakai ekstensinya.
func TipeIsi(head []byte, name string) string {
	typ := Tipe(name)
	if typ != "" {
		if t := http.DetectContentType(head); strings.HasPrefix(t, "image/") {
			return t
		}
	}
	return typ
}

// UploadDir: folder gambar di server (env UPLOAD_DIR, bawaan storage/uploads).
func UploadDir() string {
	if d := strings.TrimSpace(os.Getenv("UPLOAD_DIR")); d != "" {
		return d
	}
	return filepath.Join("storage", "uploads")
}
