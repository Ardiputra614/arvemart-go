package gambar

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/picture"
	"github.com/Ardiputra614/arves-go/storage"
	"golang.org/x/image/webp"
)

// Gambar diperkecil jadi WebP (paket picture ARVES GO), baik saat diupload
// maupun yang sudah terlanjur ada. Ukuran kotaknya sekitar 2x ukuran di layar,
// jadi tetap tajam di HP.
//
// Gambar lama ditimpa: nama dan folder tetap sama, isinya jadi WebP, jadi
// alamat di database tidak berubah. File aslinya hilang, karena itu hanya
// ditimpa bila hasilnya utuh dan lebih kecil.

const (
	mutu   = 82
	awalan = "/uploads/"
	// Versi lama tombol ini menyimpan hasil di ringan/<alamat asli>.webp dan
	// membiarkan aslinya. Gambar seperti itu dikembalikan ke alamat aslinya.
	ringanD = "ringan/"
)

func kotak(w, h int) picture.Options {
	return picture.Options{MaxWidth: w, MaxHeight: h, Quality: mutu}
}

// Kotak adalah batas ukuran gambar menurut folder dan nama isian formnya.
func Kotak(folder, field string) picture.Options {
	switch {
	case folder == "banners" || field == "banner":
		return kotak(1920, 1080)
	case field == "icon":
		return kotak(192, 192)
	case folder == "services":
		return kotak(600, 800)
	case folder == "payment-methods":
		return kotak(320, 160)
	case folder == "branding":
		return kotak(800, 240)
	}
	return kotak(1600, 1600)
}

// kolomRingan: kolom gambar yang bisa diperkecil, yang besar lebih dulu supaya
// gambar yang dipakai di dua tempat memakai kotak terbesar.
var kolomRingan = []struct {
	table, col string
	kotak      picture.Options
}{
	{"banners", "image", kotak(1920, 1080)},
	{"services", "banner", kotak(1920, 1080)},
	{"blog_articles", "cover_image", kotak(1600, 1600)},
	{"blog_stories", "cover_image", kotak(1600, 1600)},
	{"blog_story_pages", "image", kotak(1600, 1600)},
	{"blog_categories", "image", kotak(1600, 1600)},
	{"services", "logo", kotak(600, 800)},
	{"profil_aplikasis", "logo", kotak(800, 240)},
	{"payment_methods", "logo", kotak(320, 160)},
	{"services", "icon", kotak(192, 192)},
}

// Laporan adalah keadaan proses memperkecil gambar lama.
type Laporan struct {
	Jalan                             bool
	Total, Selesai, Diperkecil, Gagal int
	SebelumKB, SesudahKB              int64
	Pesan                             string
}

var (
	kunci   sync.Mutex
	laporan Laporan
)

// Keadaan mengembalikan laporan proses terakhir.
func Keadaan() Laporan {
	kunci.Lock()
	defer kunci.Unlock()
	return laporan
}

func catat(fn func(*Laporan)) {
	kunci.Lock()
	defer kunci.Unlock()
	fn(&laporan)
}

// Jeda memberi napas ke server di antara dua gambar; diganti di tes.
var Jeda = 300 * time.Millisecond

// Ringankan memperkecil gambar lama satu per satu di belakang layar dan
// menimpa file aslinya. false berarti proses masih berjalan. selesai dipanggil
// setiap kali ada gambar yang berubah.
func Ringankan(db *database.DB, disk *storage.S3, uploadDir string, selesai func()) bool {
	kunci.Lock()
	if laporan.Jalan {
		kunci.Unlock()
		return false
	}
	laporan = Laporan{Jalan: true}
	kunci.Unlock()
	go func() {
		ctx := context.Background()
		var pesan string
		defer func() {
			if p := recover(); p != nil {
				pesan = fmt.Sprint("Berhenti karena galat: ", p)
			}
			catat(func(l *Laporan) { l.Jalan, l.Pesan = false, pesan })
		}()
		urls, boxes, err := belumRingan(ctx, db)
		if err != nil {
			pesan = "Gagal membaca database: " + err.Error()
			return
		}
		catat(func(l *Laporan) { l.Total = len(urls) })
		for _, u := range urls {
			before, after, changed, err := ringankanSatu(ctx, db, disk, uploadDir, u, boxes[u])
			catat(func(l *Laporan) {
				l.Selesai++
				switch {
				case err != nil:
					l.Gagal++
					pesan = u + ": " + err.Error()
				case after > 0:
					l.Diperkecil++
					l.SebelumKB += int64(before+1023) / 1024
					l.SesudahKB += int64(after+1023) / 1024
				}
			})
			if changed {
				selesai()
			}
			time.Sleep(Jeda)
		}
	}()
	return true
}

func belumRingan(ctx context.Context, db *database.DB) ([]string, map[string]picture.Options, error) {
	var urls []string
	boxes := map[string]picture.Options{}
	for _, k := range kolomRingan {
		vals, err := nilai(ctx, db, k.table, k.col, awalan+"%")
		if err != nil {
			return nil, nil, err
		}
		for _, u := range vals {
			if _, ada := boxes[u]; ada {
				continue
			}
			boxes[u] = k.kotak
			urls = append(urls, u)
		}
	}
	return urls, boxes, nil
}

func nilai(ctx context.Context, db *database.DB, table, col, like string) ([]string, error) {
	rows, err := db.Query(ctx, "SELECT DISTINCT "+col+" FROM "+table+" WHERE "+col+" LIKE ?", like)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// baca membuka satu file upload: dari R2, atau dari folder upload bila tidak
// ada di R2. dari adalah disk R2 bila dibaca dari sana, nil bila dari folder,
// supaya hasilnya ditulis kembali ke tempat yang sama.
func baca(disk *storage.S3, uploadDir, key string) (data []byte, dari *storage.S3, err error) {
	var r io.ReadCloser
	err = os.ErrNotExist
	if disk != nil {
		r, err = disk.Open(key)
		dari = disk
	}
	if errors.Is(err, os.ErrNotExist) {
		dari = nil
		var root *os.Root
		if root, err = os.OpenRoot(uploadDir); err != nil {
			return nil, nil, err
		}
		defer root.Close()
		r, err = root.Open(filepath.FromSlash(key))
	}
	if err != nil {
		return nil, nil, err
	}
	defer r.Close()
	data, err = io.ReadAll(io.LimitReader(r, maxAsal+1))
	if err == nil && len(data) > maxAsal {
		err = errors.New("gambar terlalu besar")
	}
	return data, dari, err
}

// tulis menimpa satu file. Di folder upload lewat file sementara lalu ganti
// nama, supaya file lama tidak pernah setengah tertulis.
func tulis(disk *storage.S3, uploadDir, key string, data []byte) error {
	if disk != nil {
		return disk.Put(key, bytes.NewReader(data))
	}
	dst := filepath.Join(uploadDir, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(dst), ".ringan-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(0o640)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), dst)
}

func ganti(ctx context.Context, db *database.DB, lama, baru string) error {
	return db.Transaction(ctx, func(tx *database.DB) error {
		for _, k := range kolomRingan {
			if _, err := tx.Exec(ctx, "UPDATE "+k.table+" SET "+k.col+" = ? WHERE "+k.col+" = ?", baru, lama); err != nil {
				return err
			}
		}
		return nil
	})
}

// kunciFile mengubah alamat /uploads/... di database menjadi nama file.
func kunciFile(u string) (string, error) {
	key := path.Clean(strings.TrimPrefix(u, awalan))
	if !filepath.IsLocal(filepath.FromSlash(key)) {
		return "", errors.New("alamat tidak sah")
	}
	return key, nil
}

// asliDari: nama file asli dari hasil versi lama di ringan/.
func asliDari(key string) (string, bool) {
	rest, ok := strings.CutPrefix(key, ringanD)
	if !ok {
		return key, false
	}
	return strings.TrimSuffix(rest, ".webp"), true
}

// utuh: WebP yang bisa dibuka seluruhnya.
func utuh(data []byte) bool {
	_, err := webp.Decode(bytes.NewReader(data))
	return err == nil
}

// kecilkan mengembalikan pengganti data, atau nil bila data dibiarkan. WebP
// yang sudah pas di kotaknya hanya diganti bila hematnya nyata (20%), supaya
// menekan tombol berkali-kali tidak menurunkan mutu sedikit demi sedikit.
func kecilkan(data []byte, box picture.Options) ([]byte, error) {
	out, ok, err := picture.Shrink(data, box)
	if err != nil || !ok || len(out) >= len(data) || !utuh(out) {
		return nil, err
	}
	if c, err := webp.DecodeConfig(bytes.NewReader(data)); err == nil &&
		c.Width <= box.MaxWidth && c.Height <= box.MaxHeight && len(out)*5 > len(data)*4 {
		return nil, nil
	}
	return out, nil
}

// ringankanSatu: after = 0 berarti tidak ada file yang ditimpa (sudah ringan
// atau bukan jenis yang diperkecil). changed = ada file atau alamat berubah.
func ringankanSatu(ctx context.Context, db *database.DB, disk *storage.S3, uploadDir, u string, box picture.Options) (before, after int, changed bool, err error) {
	key, err := kunciFile(u)
	if err != nil {
		return 0, 0, false, err
	}
	asli, lama := asliDari(key)
	data, dari, err := baca(disk, uploadDir, asli)
	var out []byte
	if lama {
		// Pakai hasil versi lama bila utuh dan lebih kecil dari aslinya.
		hasil, dariHasil, herr := baca(disk, uploadDir, key)
		switch {
		case herr != nil || !utuh(hasil):
		case errors.Is(err, os.ErrNotExist): // aslinya sudah tidak ada
			out, dari, err = hasil, dariHasil, nil
		case err == nil && len(hasil) < len(data):
			out = hasil
		}
	}
	if err != nil {
		return 0, 0, false, err
	}
	if out == nil {
		if out, err = kecilkan(data, box); err != nil {
			return 0, 0, false, err
		}
	}
	if out != nil {
		if err := tulis(dari, uploadDir, asli, out); err != nil {
			return 0, 0, false, err
		}
		before, after, changed = max(len(data), len(out)), len(out), true
	}
	if lama {
		if err := ganti(ctx, db, u, awalan+asli); err != nil {
			return before, after, changed, err
		}
		changed = true
	}
	return before, after, changed, nil
}

// Salin menulis zip berisi semua gambar yang bisa ditimpa Ringankan, dengan
// nama file yang sama seperti di tempat simpan. Gambar yang tidak bisa dibaca
// dicatat di GAGAL.txt di dalam zip.
func Salin(ctx context.Context, db *database.DB, disk *storage.S3, uploadDir string, w io.Writer) error {
	urls, _, err := belumRingan(ctx, db)
	if err != nil {
		return err
	}
	z := zip.NewWriter(w)
	var gagal []string
	ada := map[string]bool{}
	for _, u := range urls {
		key, err := kunciFile(u)
		if err != nil {
			gagal = append(gagal, u+": "+err.Error())
			continue
		}
		asli, lama := asliDari(key)
		if ada[asli] {
			continue
		}
		ada[asli] = true
		data, _, err := baca(disk, uploadDir, asli)
		if lama && errors.Is(err, os.ErrNotExist) {
			data, _, err = baca(disk, uploadDir, key)
		}
		if err != nil {
			gagal = append(gagal, u+": "+err.Error())
			continue
		}
		f, err := z.CreateHeader(&zip.FileHeader{Name: asli, Method: zip.Store, Modified: time.Now()})
		if err != nil {
			return err
		}
		if _, err := f.Write(data); err != nil {
			return err
		}
	}
	if len(gagal) > 0 {
		f, err := z.Create("GAGAL.txt")
		if err != nil {
			return err
		}
		if _, err := io.WriteString(f, strings.Join(gagal, "\n")+"\n"); err != nil {
			return err
		}
	}
	return z.Close()
}
