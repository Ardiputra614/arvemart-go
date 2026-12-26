package gambar

import (
	"bytes"
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/storage"
)

// Memindahkan gambar lama ke R2 (perintah: gambar:r2). Aslinya tidak dihapus: file di server tetap ada dan
// gambar di Cloudinary tetap ada. Aman dijalankan berulang.

// kolom gambar yang bisa berisi alamat Cloudinary. html = isinya HTML, gambar ada di dalamnya.
var kolom = []struct {
	table, col, pid string
	html            bool
}{
	{table: "services", col: "logo", pid: "logo_public_id"},
	{table: "services", col: "icon", pid: "icon_public_id"},
	{table: "services", col: "banner", pid: "banner_public_id"},
	{table: "payment_methods", col: "logo", pid: "logo_public_id"},
	{table: "banners", col: "image", pid: "image_public_id"},
	{table: "profil_aplikasis", col: "logo"},
	{table: "blog_categories", col: "image"},
	{table: "blog_articles", col: "cover_image", pid: "cover_image_pid"},
	{table: "blog_stories", col: "cover_image", pid: "cover_image_pid"},
	{table: "blog_story_pages", col: "image"},
	{table: "blog_articles", col: "content", html: true},
	{table: "blog_story_pages", col: "content", html: true},
}

var cloudURL = regexp.MustCompile(`https?://res\.cloudinary\.com/([A-Za-z0-9_-]+)/image/upload/[^"'<>\\\s)]+`)

const maxAsal = 25 << 20

// Unduh mengambil satu gambar; diganti di tes.
var Unduh = func(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	res, err := (&http.Client{Timeout: time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAsal+1))
	if err == nil && len(data) > maxAsal {
		err = errors.New("gambar terlalu besar")
	}
	return data, err
}

// Pindah menyalin isi uploadDir ke R2, lalu memindahkan gambar Cloudinary yang dipakai di database dan
// mengganti alamatnya menjadi /uploads/.... apply=false hanya menghitung.
func Pindah(ctx context.Context, db *database.DB, disk *storage.S3, uploadDir string, apply bool, out io.Writer) error {
	if disk == nil {
		return errors.New("R2 belum diatur: isi R2_ACCOUNT_ID, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY dan R2_BUCKET di .env")
	}
	if err := cek(disk, apply); err != nil {
		return fmt.Errorf("R2 tidak bisa diakses, periksa kunci dan nama bucket: %w", err)
	}
	failed := 0

	// 1. File di server.
	copied, present := 0, 0
	err := filepath.WalkDir(uploadDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && p == uploadDir {
				return nil
			}
			return err
		}
		if p != uploadDir && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() || Tipe(d.Name()) == "" {
			return nil
		}
		rel, err := filepath.Rel(uploadDir, p)
		if err != nil {
			return err
		}
		key := filepath.ToSlash(rel)
		if disk.Exists(key) {
			present++
			return nil
		}
		if apply {
			f, err := os.Open(p)
			if err == nil {
				err = disk.Put(key, f)
				_ = f.Close()
			}
			if err != nil {
				failed++
				fmt.Fprintf(out, "GAGAL %s: %v\n", key, err)
				return nil
			}
		}
		copied++
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "File di server (%s): %d %s, %d sudah ada di R2.\n", uploadDir, copied, verb(apply, "disalin", "akan disalin"), present)

	// 2. Gambar Cloudinary yang dipakai di database.
	urls, err := dipakai(ctx, db)
	if err != nil {
		return err
	}
	moved := 0
	for _, u := range urls {
		if apply {
			next, err := pindahSatu(ctx, db, disk, u)
			if err != nil {
				failed++
				fmt.Fprintf(out, "GAGAL %s: %v\n", u, err)
				continue
			}
			fmt.Fprintf(out, "%s -> %s\n", u, next)
		}
		moved++
	}
	fmt.Fprintf(out, "Gambar Cloudinary: %d %s.\n", moved, verb(apply, "dipindahkan", "akan dipindahkan"))

	if failed > 0 {
		return fmt.Errorf("%d gambar gagal; jalankan lagi untuk mencoba ulang", failed)
	}
	if !apply {
		fmt.Fprintln(out, "Belum ada yang diubah. Jalankan lagi dengan --yes untuk memindahkan.")
	}
	return nil
}

func verb(apply bool, done, plan string) string {
	if apply {
		return done
	}
	return plan
}

// cek: dry run hanya membaca; dengan apply juga menulis dan menghapus satu file uji, karena nama bucket yang
// salah baru ketahuan saat menulis.
func cek(disk *storage.S3, apply bool) error {
	if !apply {
		r, err := disk.Open("_cek/tidak-ada")
		if err == nil {
			return r.Close()
		}
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := disk.Put("_cek/arvemart.txt", bytes.NewReader([]byte("ok"))); err != nil {
		return err
	}
	return disk.Delete("_cek/arvemart.txt")
}

// dipakai: semua alamat Cloudinary di kolom gambar. Bila CLOUDINARY_CLOUD_NAME diisi, hanya akun itu.
func dipakai(ctx context.Context, db *database.DB) ([]string, error) {
	cloud := strings.TrimSpace(os.Getenv("CLOUDINARY_CLOUD_NAME"))
	seen := map[string]bool{}
	for _, k := range kolom {
		rows, err := db.Query(ctx, "SELECT "+k.col+" FROM "+k.table+" WHERE "+k.col+" LIKE '%res.cloudinary.com/%'")
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				_ = rows.Close()
				return nil, err
			}
			for _, m := range cloudURL.FindAllStringSubmatch(v, -1) {
				if cloud == "" || m[1] == cloud {
					seen[m[0]] = true
				}
			}
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return nil, err
		}
	}
	urls := make([]string, 0, len(seen))
	for u := range seen {
		urls = append(urls, u)
	}
	sort.Strings(urls)
	return urls, nil
}

// ukuranWajar meminta Cloudinary versi paling lebar 1600 px (ukuran terbesar yang ditampilkan toko), karena R2
// tidak bisa mengecilkan gambar. Alamat yang sudah bertransformasi dan SVG diambil apa adanya.
func ukuranWajar(u string) string {
	const tanda = "/image/upload/"
	i := strings.Index(u, tanda)
	rest := u[i+len(tanda):]
	first, _, _ := strings.Cut(rest, "/")
	if strings.Contains(first, ",") || strings.HasPrefix(first, "w_") || strings.HasPrefix(first, "f_") || strings.HasSuffix(strings.ToLower(rest), ".svg") {
		return u
	}
	return u[:i+len(tanda)] + "c_limit,q_auto,w_1600/" + rest
}

func jenis(data []byte, u string) string {
	switch t, _, _ := strings.Cut(http.DetectContentType(data), ";"); t {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	}
	// SVG lama dari Next: disajikan dengan CSP sandbox, jadi script di dalamnya tidak jalan.
	if strings.HasSuffix(strings.ToLower(u), ".svg") && bytes.Contains(data, []byte("<svg")) {
		return ".svg"
	}
	return ""
}

// pindahSatu mengunduh satu gambar, menyimpannya di R2, lalu mengganti alamatnya di database. Nama file
// diturunkan dari alamat lama, jadi mengulang tidak membuat salinan baru.
func pindahSatu(ctx context.Context, db *database.DB, disk *storage.S3, u string) (string, error) {
	data, err := Unduh(ctx, ukuranWajar(u))
	if err != nil {
		return "", err
	}
	ext := jenis(data, u)
	if ext == "" {
		return "", errors.New("bukan gambar")
	}
	key := path.Join("cloudinary", fmt.Sprintf("%x", sha1.Sum([]byte(u)))+ext)
	if err := disk.Put(key, bytes.NewReader(data)); err != nil {
		return "", err
	}
	next := "/uploads/" + key
	err = db.Transaction(ctx, func(tx *database.DB) error {
		for _, k := range kolom {
			if !k.html {
				set := k.col + " = ?"
				if k.pid != "" {
					set += ", " + k.pid + " = NULL"
				}
				if _, err := tx.Exec(ctx, "UPDATE "+k.table+" SET "+set+" WHERE "+k.col+" = ?", next, u); err != nil {
					return err
				}
				continue
			}
			if err := gantiHTML(ctx, tx, k.table, k.col, u, next); err != nil {
				return err
			}
		}
		return nil
	})
	return next, err
}

func gantiHTML(ctx context.Context, tx *database.DB, table, col, u, next string) error {
	rows, err := tx.Query(ctx, "SELECT id, "+col+" FROM "+table+" WHERE "+col+" LIKE '%res.cloudinary.com/%'")
	if err != nil {
		return err
	}
	changed := map[int64]string{}
	for rows.Next() {
		var id int64
		var v string
		if err := rows.Scan(&id, &v); err != nil {
			_ = rows.Close()
			return err
		}
		// Hanya alamat yang persis sama, bukan yang sekadar berawalan sama.
		n := cloudURL.ReplaceAllStringFunc(v, func(found string) string {
			if found == u {
				return next
			}
			return found
		})
		if n != v {
			changed[id] = n
		}
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return err
	}
	for id, v := range changed {
		if _, err := tx.Exec(ctx, "UPDATE "+table+" SET "+col+" = ? WHERE id = ?", v, id); err != nil {
			return err
		}
	}
	return nil
}
