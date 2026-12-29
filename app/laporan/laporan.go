// Package laporan menyiapkan ringkasan bisnis ARVEMART untuk ARVE Agent:
// endpoint baca-saja /api/agent/v1/reports/{laporan} (arah tarik) dan
// kiriman harian ke penerima laporan agent (arah dorong). Lihat
// docs/BUSINESS_REPORTS.md dan docs/REPORT_INGEST.md di repo arve-agent.
//
// Isinya hanya angka gabungan: tidak ada nama pembeli, nomor HP, email,
// nomor tujuan, atau order id.
package laporan

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// WIB adalah zona waktu toko; tanggal laporan dihitung dalam WIB.
var WIB = func() *time.Location {
	if l, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return l
	}
	return time.FixedZone("WIB", 7*3600)
}()

// Status pembayaran (payment_status) dan status provider (digiflazz_status)
// yang dipakai arvemart-nextjs, dikelompokkan supaya mudah dibaca.
var (
	bayarLunas = map[string]bool{"settlement": true, "success": true, "paid": true, "capture": true, "berhasil": true}
	bayarBatal = map[string]bool{"expired": true, "expire": true, "failed": true, "cancel": true, "cancelled": true, "deny": true, "gagal": true}
	provSukses = map[string]bool{"success": true, "sukses": true}
	provGagal  = map[string]bool{"failed": true, "gagal": true, "cancelled": true, "cancel": true}
)

// Ringkasan adalah angka gabungan transaksi dalam satu rentang tanggal.
// Omzet (gross), diskon, biaya, net dan profit hanya dari transaksi yang
// sukses dikirim provider (digiflazz_status = success).
type Ringkasan struct {
	Start, End string // YYYY-MM-DD (WIB)

	Orders     int64 // semua transaksi dibuat
	Paid       int64 // pembayaran lunas
	Pending    int64 // menunggu pembayaran
	Cancelled  int64 // pembayaran kedaluwarsa/gagal
	Success    int64 // terkirim (sukses di provider)
	Processing int64 // sudah bayar, provider masih proses
	Failed     int64 // sudah bayar, gagal di provider (perlu refund/ulang)

	Gross    int64
	Discount int64
	Fees     int64
	Net      int64
	Profit   int64

	Harian   map[string]*Baris
	Metode   map[string]*Baris
	Kategori map[string]*Baris
	Produk   map[string]*Produk
	Gagal    map[string]int64 // alasan gagal (kode error / status)

	StatusBayar    map[string]int64
	StatusProvider map[string]int64
}

// Baris adalah jumlah pesanan sukses dan nilainya untuk satu kelompok.
type Baris struct {
	Orders int64 `json:"orders"`
	Gross  int64 `json:"gross"`
	Net    int64 `json:"net"`
	Profit int64 `json:"profit"`
}

// Produk adalah penjualan sukses satu produk.
type Produk struct {
	SKU      string `json:"sku"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Qty      int64  `json:"qty"`
	Orders   int64  `json:"orders"`
	Gross    int64  `json:"gross"`
	Profit   int64  `json:"profit"`
}

// kolom yang dibaca dari transactions (tanpa data pribadi).
var kolomTransaksi = []string{"id", "created_at", "payment_status", "digiflazz_status", "gross_amount",
	"selling_price", "purchase_price", "fee", "voucher_discount", "profit", "quantity", "buyer_sku_code",
	"product_name", "category_name", "payment_method_name", "payment_method_code", "last_error_code"}

// Rentang mengubah tanggal WIB (inklusif) menjadi batas waktu UTC [a, b).
func Rentang(start, end time.Time) (time.Time, time.Time) {
	s := start.In(WIB)
	e := end.In(WIB)
	a := time.Date(s.Year(), s.Month(), s.Day(), 0, 0, 0, 0, WIB)
	b := time.Date(e.Year(), e.Month(), e.Day(), 0, 0, 0, 0, WIB).AddDate(0, 0, 1)
	return a.UTC(), b.UTC()
}

// Hitung membaca transaksi dalam rentang tanggal WIB [start, end] dan
// menjumlahkannya. Transaksi dibaca bertahap (per 1000) supaya hemat memori.
func Hitung(ctx context.Context, db *database.DB, start, end time.Time) (*Ringkasan, error) {
	a, b := Rentang(start, end)
	r := &Ringkasan{
		Start: start.In(WIB).Format(time.DateOnly), End: end.In(WIB).Format(time.DateOnly),
		Harian: map[string]*Baris{}, Metode: map[string]*Baris{}, Kategori: map[string]*Baris{},
		Produk: map[string]*Produk{}, Gagal: map[string]int64{},
		StatusBayar: map[string]int64{}, StatusProvider: map[string]int64{},
	}
	err := database.For[models.Transaction](db).Select(kolomTransaksi...).
		Where("created_at", ">=", a).Where("created_at", "<", b).
		Chunk(ctx, 1000, func(rows []models.Transaction) error {
			for i := range rows {
				r.tambah(&rows[i])
			}
			return nil
		})
	return r, err
}

func (r *Ringkasan) tambah(t *models.Transaction) {
	bayar := strings.ToLower(strings.TrimSpace(t.PaymentStatus))
	prov := strings.ToLower(strings.TrimSpace(t.DigiflazzStatus))
	r.Orders++
	r.StatusBayar[kunci(bayar)]++
	r.StatusProvider[kunci(prov)]++
	lunas := bayarLunas[bayar]
	switch {
	case provSukses[prov]:
		// Sukses di provider berarti sudah dibayar, walau status bayar lama.
		lunas = true
	case lunas && provGagal[prov]:
		r.Failed++
		r.Gagal[kunci(alasan(t))]++
	case lunas:
		r.Processing++
	case bayarBatal[bayar]:
		r.Cancelled++
	default:
		r.Pending++
	}
	if lunas {
		r.Paid++
	}
	if !provSukses[prov] {
		return
	}
	r.Success++
	gross := bulat(t.GrossAmount)
	fee := bulat(t.Fee)
	profit := bulat(t.SellingPrice - t.PurchasePrice - t.Fee)
	if t.Profit != nil {
		profit = bulat(*t.Profit)
	}
	net := gross - fee
	r.Gross += gross
	r.Fees += fee
	r.Discount += bulat(t.VoucherDiscount)
	r.Net += net
	r.Profit += profit

	tambahBaris(r.Harian, t.CreatedAt.In(WIB).Format(time.DateOnly), gross, net, profit)
	metode := strOr(t.PaymentMethodName, strOr(t.PaymentMethodCode, "-"))
	tambahBaris(r.Metode, metode, gross, net, profit)
	tambahBaris(r.Kategori, strOr(t.CategoryName, "-"), gross, net, profit)

	sku := strings.TrimSpace(t.BuyerSKUCode)
	if sku == "" {
		sku = strOr(t.ProductName, "-")
	}
	p := r.Produk[sku]
	if p == nil {
		p = &Produk{SKU: sku, Name: strOr(t.ProductName, sku), Category: strOr(t.CategoryName, "-")}
		r.Produk[sku] = p
	}
	qty := int64(t.Quantity)
	if qty < 1 {
		qty = 1
	}
	p.Qty += qty
	p.Orders++
	p.Gross += gross
	p.Profit += profit
}

func tambahBaris(m map[string]*Baris, k string, gross, net, profit int64) {
	b := m[k]
	if b == nil {
		b = &Baris{}
		m[k] = b
	}
	b.Orders++
	b.Gross += gross
	b.Net += net
	b.Profit += profit
}

// alasan gagal: kode error terakhir dari provider, atau statusnya.
func alasan(t *models.Transaction) string {
	if t.LastErrorCode != nil && strings.TrimSpace(*t.LastErrorCode) != "" {
		return strings.TrimSpace(*t.LastErrorCode)
	}
	return strings.ToLower(strings.TrimSpace(t.DigiflazzStatus))
}

// RataRata adalah nilai rata-rata pesanan sukses.
func (r *Ringkasan) RataRata() int64 {
	if r.Success == 0 {
		return 0
	}
	return r.Gross / r.Success
}

// ProdukTerlaris mengurutkan produk dari omzet terbesar (maksimal n).
func (r *Ringkasan) ProdukTerlaris(n int) []Produk {
	out := make([]Produk, 0, len(r.Produk))
	for _, p := range r.Produk {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Gross != out[j].Gross {
			return out[i].Gross > out[j].Gross
		}
		if out[i].Qty != out[j].Qty {
			return out[i].Qty > out[j].Qty
		}
		return out[i].SKU < out[j].SKU
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// Kelompok adalah satu baris berlabel (metode bayar, kategori).
type Kelompok struct {
	Nama string `json:"name"`
	Baris
}

// Urut mengubah peta kelompok menjadi daftar dari omzet terbesar.
func Urut(m map[string]*Baris) []Kelompok {
	out := make([]Kelompok, 0, len(m))
	for k, v := range m {
		out = append(out, Kelompok{Nama: k, Baris: *v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Gross != out[j].Gross {
			return out[i].Gross > out[j].Gross
		}
		return out[i].Nama < out[j].Nama
	})
	return out
}

// Alasan adalah jumlah kegagalan per alasan.
type Alasan struct {
	Code  string `json:"code"`
	Count int64  `json:"count"`
}

// AlasanGagal mengurutkan alasan gagal terbanyak (maksimal n).
func (r *Ringkasan) AlasanGagal(n int) []Alasan {
	out := make([]Alasan, 0, len(r.Gagal))
	for k, v := range r.Gagal {
		out = append(out, Alasan{Code: k, Count: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Code < out[j].Code
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// Saldo adalah saldo provider dari profil_aplikasis (diperbarui admin lewat
// sinkronisasi saldo).
type Saldo struct {
	Saldo     int64     `json:"saldo"`
	SaldoVip  int64     `json:"saldo_vip"`
	AidiPay   int64     `json:"saldo_aidipay"`
	UpdatedAt time.Time `json:"updated_at"`
}

// SaldoProvider membaca saldo provider saat ini.
func SaldoProvider(ctx context.Context, db *database.DB) (Saldo, error) {
	p, err := database.For[models.ProfilAplikasi](db).OrderBy("id").First(ctx)
	if database.IsNotFound(err) {
		return Saldo{}, nil
	}
	if err != nil {
		return Saldo{}, err
	}
	return Saldo{Saldo: bulat(p.Saldo), SaldoVip: bulat(p.SaldoVip), AidiPay: bulat(p.SaldoAidiPay), UpdatedAt: p.UpdatedAt}, nil
}

func bulat(f float64) int64 {
	if f < 0 {
		return int64(f - 0.5)
	}
	return int64(f + 0.5)
}

func strOr(p *string, def string) string {
	if p == nil || strings.TrimSpace(*p) == "" {
		return def
	}
	return strings.TrimSpace(*p)
}

func kunci(s string) string {
	if s == "" {
		return "-"
	}
	if len(s) > 60 {
		return s[:60]
	}
	return s
}
