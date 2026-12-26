package gambar

import (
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
)

// Gambar diperkecil jadi WebP (paket picture ARVES GO), baik saat diupload
// maupun yang sudah terlanjur ada. Ukuran kotaknya sekitar 2x ukuran di layar,
// jadi tetap tajam di HP.

const (
	mutu    = 82
	awalan  = "/uploads/"
	ringanD = "ringan/" // gambar lama yang sudah diperkecil: ringan/<alamat asli>.webp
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

// Ringankan memperkecil gambar lama satu per satu di belakang layar. File asli
// tidak dihapus, jadi bisa dikembalikan. false berarti proses masih berjalan.
// selesai dipanggil setiap kali alamat di database berubah.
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
			before, after, err := ringankanSatu(ctx, db, disk, uploadDir, u, boxes[u])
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
			if after > 0 {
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
			if _, ada := boxes[u]; ada || strings.HasPrefix(u, awalan+ringanD) {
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
// ada di R2.
func baca(disk *storage.S3, uploadDir, key string) ([]byte, error) {
	var r io.ReadCloser
	err := os.ErrNotExist
	if disk != nil {
		r, err = disk.Open(key)
	}
	if errors.Is(err, os.ErrNotExist) {
		var root *os.Root
		if root, err = os.OpenRoot(uploadDir); err != nil {
			return nil, err
		}
		defer root.Close()
		r, err = root.Open(filepath.FromSlash(key))
	}
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, maxAsal+1))
}

func tulis(disk *storage.S3, uploadDir, key string, data []byte) error {
	if disk != nil {
		return disk.Put(key, bytes.NewReader(data))
	}
	dst := filepath.Join(uploadDir, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o640)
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

// ringankanSatu: after = 0 berarti gambarnya sudah ringan atau bukan jenis
// yang diperkecil, jadi dibiarkan.
func ringankanSatu(ctx context.Context, db *database.DB, disk *storage.S3, uploadDir, u string, box picture.Options) (before, after int, err error) {
	key := path.Clean(strings.TrimPrefix(u, awalan))
	if !filepath.IsLocal(filepath.FromSlash(key)) {
		return 0, 0, errors.New("alamat tidak sah")
	}
	data, err := baca(disk, uploadDir, key)
	if err != nil {
		return 0, 0, err
	}
	if len(data) > maxAsal {
		return 0, 0, errors.New("gambar terlalu besar")
	}
	out, ok, err := picture.Shrink(data, box)
	if err != nil || !ok {
		return 0, 0, err
	}
	next := ringanD + strings.TrimPrefix(u, awalan) + ".webp"
	if err := tulis(disk, uploadDir, next, out); err != nil {
		return 0, 0, err
	}
	if err := ganti(ctx, db, u, awalan+next); err != nil {
		return 0, 0, err
	}
	return len(data), len(out), nil
}

// Kembalikan memakai lagi gambar asli untuk semua yang pernah diperkecil oleh
// Ringankan. Mengembalikan jumlah gambar.
func Kembalikan(ctx context.Context, db *database.DB) (int, error) {
	if Keadaan().Jalan {
		return 0, errors.New("tunggu proses memperkecil selesai")
	}
	n := 0
	for _, k := range kolomRingan {
		vals, err := nilai(ctx, db, k.table, k.col, awalan+ringanD+"%")
		if err != nil {
			return n, err
		}
		for _, u := range vals {
			asli := awalan + strings.TrimSuffix(strings.TrimPrefix(u, awalan+ringanD), ".webp")
			if err := ganti(ctx, db, u, asli); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}
