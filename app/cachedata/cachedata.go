// Package cachedata menyimpan sebentar data yang dibaca hampir di setiap
// halaman tetapi jarang berubah: profil toko, kategori, layanan, metode
// bayar, banner dan daftar produk per layanan. Nilai disimpan di memori
// proses apa adanya (tanpa diubah ke JSON), jadi pemanggil tidak boleh
// mengubah isi nilai yang dikembalikan.
//
// Invalidasi: Bust() dipanggil setelah admin mengubah data (lihat
// admin.Guard) dan setelah sync produk; semua kunci lama langsung tidak
// berlaku. Proses lain (bila ada beberapa proses web) memakai data baru
// paling lambat setelah TTL.
//
// Perhitungan harga saat checkout tidak memakai cache: selalu dibaca dari
// database.
package cachedata

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ardiputra614/arves-go/database"
)

// TTL adalah umur maksimal data di cache.
const TTL = time.Minute

type entry struct {
	val any
	exp time.Time
}

var (
	mu    sync.Mutex
	items = map[string]entry{}
	gen   atomic.Int64
	off   atomic.Bool
)

// Bust membuat semua data di cache tidak berlaku.
func Bust() {
	gen.Add(1)
	mu.Lock()
	clear(items)
	mu.Unlock()
}

// Disable mematikan cache (dipakai tes yang mengubah database langsung).
func Disable(v bool) { off.Store(v) }

// Remember mengembalikan nilai untuk key dari cache, atau memanggil fn lalu
// menyimpannya selama TTL. Galat tidak disimpan. Kunci memuat database
// bawaan supaya beberapa app (misalnya di tes) tidak saling tertukar.
func Remember[T any](ctx context.Context, key string, fn func() (T, error)) (T, error) {
	if off.Load() {
		return fn()
	}
	g := gen.Load()
	k := fmt.Sprintf("%p:%d:%s", database.Default(), g, key)
	now := time.Now()
	mu.Lock()
	if e, ok := items[k]; ok && now.Before(e.exp) {
		mu.Unlock()
		if v, ok := e.val.(T); ok {
			return v, nil
		}
	} else {
		mu.Unlock()
	}
	v, err := fn()
	if err != nil {
		return v, err
	}
	if gen.Load() == g { // tidak menyimpan data yang dibaca sebelum Bust
		mu.Lock()
		if len(items) > 2000 {
			clear(items) // batas sederhana: data ini kecil dan jumlah kuncinya sedikit
		}
		items[k] = entry{val: v, exp: now.Add(TTL)}
		mu.Unlock()
	}
	return v, nil
}
