package toko

import (
	"context"

	"arvemart-go/app/models"
)

// Menyaring produk yang tampil memeriksa provider, batas harga modal dan SKU
// cadangan untuk tiap layanan dan produk. Tanpa memo, satu muatan daftar harga
// menjadi ribuan kueri, dan database yang jauh dari server membuatnya lebih
// dari 10 detik. Dengan SekaliBaca, tiap data itu dibaca sekali saja.
//
// Hanya untuk tampilan. Checkout dan kirim pesanan tidak memakainya, jadi
// selalu membaca database.

type kunciMemo struct{}

type providerMenu struct {
	order map[string]int
	off   map[string]bool
}

type kunciSKU struct{ provider, sku string }

// memo hidup selama satu penyusunan tampilan, di satu goroutine.
type memo struct {
	menu  *providerMenu
	batas *int64
	// sku: hasil cari SKU cadangan; nil di map berarti tidak ada.
	sku map[kunciSKU]*models.Product
	// lengkap: sku sudah berisi semua produk yang bisa menjadi cadangan.
	lengkap bool
}

// SekaliBaca mengembalikan ctx yang membaca data penyaring tampilan sekali
// saja. Pakai untuk satu penyusunan tampilan, jangan disimpan.
func SekaliBaca(ctx context.Context) context.Context {
	if memoDari(ctx) != nil {
		return ctx
	}
	return context.WithValue(ctx, kunciMemo{}, &memo{sku: map[kunciSKU]*models.Product{}})
}

func memoDari(ctx context.Context) *memo { m, _ := ctx.Value(kunciMemo{}).(*memo); return m }

// SiapkanCadangan memberi memo semua produk yang aktif di admin, sehingga SKU
// cadangan tidak perlu dicari satu-satu ke database. rows harus memuat semua
// produk yang bisa dibeli, dengan kolom yang dipakai Sellable dan ruteProduk.
func SiapkanCadangan(ctx context.Context, rows []models.Product) {
	m := memoDari(ctx)
	if m == nil {
		return
	}
	for i := range rows {
		k := kunciSKU{rows[i].Provider, rows[i].BuyerSKUCode}
		if m.sku[k] == nil {
			m.sku[k] = &rows[i]
		}
	}
	m.lengkap = true
}

// BatasHargaModal adalah batas di Profil Aplikasi (0: tanpa batas).
func BatasHargaModal(ctx context.Context) int64 {
	m := memoDari(ctx)
	if m == nil {
		return models.Profil(ctx).BatasHargaModal
	}
	if m.batas == nil {
		b := models.Profil(ctx).BatasHargaModal
		m.batas = &b
	}
	return *m.batas
}
