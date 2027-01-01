package gambar

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/storage"
)

// Salinan semua file: isi bucket R2 dan folder upload server, dalam satu zip.
// Nama di zip sama dengan di tempat simpan. File yang ada di dua tempat tetapi
// isinya beda: versi R2 (yang disajikan) memakai nama aslinya, versi server
// masuk folder dariServer.

const dariServer = "versi-server/"

// Objek adalah satu file di R2.
type Objek struct {
	Nama   string
	Ukuran int64
}

// DaftarR2 mengembalikan semua file di bucket, kosong bila R2 belum diatur.
func DaftarR2(disk *storage.S3) ([]Objek, error) {
	var out []Objek
	if disk == nil {
		return out, nil
	}
	err := disk.List("", func(name string, size int64) error {
		// Nama berakhiran "/" tanpa isi hanyalah penanda folder.
		if !(strings.HasSuffix(name, "/") && size == 0) {
			out = append(out, Objek{name, size})
		}
		return nil
	})
	return out, err
}

type penyalin struct {
	zip   *zip.Writer
	nama  map[string]bool
	gagal []string
}

func (p *penyalin) catat(name string, err error) {
	p.gagal = append(p.gagal, name+": "+err.Error())
}

// masukkan menambah satu file ke zip. Galat berarti zip-nya sendiri tidak bisa
// ditulis lagi; file yang tidak bisa dimasukkan hanya dicatat.
func (p *penyalin) masukkan(name string, data io.Reader) error {
	// Nama seperti "../x" bisa menulis di luar folder saat zip dibuka.
	if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\\x00") {
		p.catat(name, errors.New("nama file tidak aman"))
		return nil
	}
	if p.nama[name] {
		p.catat(name, errors.New("nama kembar"))
		return nil
	}
	p.nama[name] = true
	f, err := p.zip.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: time.Now()})
	if err != nil {
		return err
	}
	_, err = io.Copy(f, data)
	return err
}

// unduhKe menaruh satu objek R2 di file sementara, supaya file yang putus di
// tengah jalan tidak pernah masuk zip sebagai file utuh.
func unduhKe(disk *storage.S3, o Objek, tmp *os.File) ([]byte, error) {
	if err := tmp.Truncate(0); err != nil {
		return nil, err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	r, err := disk.Open(o.Nama)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), r)
	if err != nil {
		return nil, err
	}
	if n != o.Ukuran {
		return nil, fmt.Errorf("terbaca %d dari %d byte", n, o.Ukuran)
	}
	_, err = tmp.Seek(0, io.SeekStart)
	return h.Sum(nil), err
}

// Salin menulis zip berisi semua file: objek r2 (hasil DaftarR2) dan isi
// uploadDir. Hanya satu file yang diproses pada satu waktu, tanpa memuatnya ke
// memori. Yang gagal dimasukkan dicatat di GAGAL.txt di dalam zip dan
// dikembalikan.
func Salin(w io.Writer, disk *storage.S3, uploadDir string, r2 []Objek) (gagal []string, err error) {
	p := &penyalin{zip: zip.NewWriter(w), nama: map[string]bool{}}
	if kurang := Kurang(); len(kurang) > 0 {
		p.catat("R2", errors.New("belum lengkap diatur ("+strings.Join(kurang, ", ")+"), isinya tidak disalin"))
	}
	isiR2 := map[string][]byte{} // nama yang sudah masuk dari R2 dan sidik isinya
	if disk != nil {
		// File besar di R2 boleh lebih lama dari batas klien biasa.
		lama := *disk
		lama.Client = &http.Client{Timeout: 10 * time.Minute, CheckRedirect: client.CheckRedirect}
		tmp, err := os.CreateTemp("", "arvemart-salin-*")
		if err != nil {
			return nil, err
		}
		defer os.Remove(tmp.Name())
		defer tmp.Close()
		for _, o := range r2 {
			sidik, err := unduhKe(&lama, o, tmp)
			if err != nil {
				p.catat(o.Nama, err)
				continue
			}
			if err := p.masukkan(o.Nama, tmp); err != nil {
				return nil, err
			}
			isiR2[o.Nama] = sidik
		}
	}
	if err := p.folder(uploadDir, isiR2); err != nil {
		return nil, err
	}
	if len(p.gagal) > 0 {
		f, err := p.zip.Create("GAGAL.txt")
		if err != nil {
			return nil, err
		}
		if _, err := io.Copy(f, bytes.NewBufferString(strings.Join(p.gagal, "\n")+"\n")); err != nil {
			return nil, err
		}
	}
	return p.gagal, p.zip.Close()
}

// folder memasukkan isi uploadDir. File tersembunyi (termasuk file sementara)
// dilewati.
func (p *penyalin) folder(uploadDir string, isiR2 map[string][]byte) error {
	root, err := os.OpenRoot(uploadDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		p.catat("folder server", err)
		return nil
	}
	defer root.Close()
	return fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			p.catat("folder server: "+name, err)
			return nil
		}
		if name != "." && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			p.catat("folder server: "+name, errors.New("bukan file biasa (mis. symlink)"))
			return nil
		}
		f, err := root.Open(name)
		if err != nil {
			p.catat("folder server: "+name, err)
			return nil
		}
		defer f.Close()
		tujuan := name
		if sidik, ada := isiR2[name]; ada {
			h := sha256.New()
			if _, err := io.Copy(h, f); err != nil {
				p.catat("folder server: "+name, err)
				return nil
			}
			if bytes.Equal(h.Sum(nil), sidik) {
				return nil // sama persis dengan yang di R2
			}
			if _, err := f.Seek(0, io.SeekStart); err != nil {
				p.catat("folder server: "+name, err)
				return nil
			}
			tujuan = dariServer + name
		}
		return p.masukkan(tujuan, f)
	})
}
