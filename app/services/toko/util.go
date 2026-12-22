package toko

import (
	"crypto/rand"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// TruncateErrorCode memotong kode error menjadi paling banyak 10 karakter
// (kolom last_error_code). Kode kosong menjadi nil.
func TruncateErrorCode(code string) *string {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil
	}
	if len(code) > 10 {
		code = code[:10]
	}
	return &code
}

// Jakarta adalah zona waktu bisnis toko (WIB). iPaymu mengirim waktu
// kedaluwarsa dalam WIB, jam cut off VIP Reseller juga WIB, dan waktu
// ditampilkan ke pembeli dalam WIB, apa pun APP_TIMEZONE server. Database
// tetap menyimpan UTC.
var Jakarta = func() *time.Location {
	if loc, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return loc
	}
	return time.FixedZone("WIB", 7*60*60)
}()

// TruncateStatusMessage memotong pesan supaya muat di VARCHAR(255).
func TruncateStatusMessage(msg string) string {
	r := []rune(msg)
	if len(r) <= 255 {
		return msg
	}
	return string(r[:252]) + "..."
}

// MaskOrderID menyamarkan order id untuk daftar transaksi publik.
func MaskOrderID(id string) string {
	if len(id) <= 6 {
		return id
	}
	return id[:2] + strings.Repeat("x", len(id)-5) + id[len(id)-3:]
}

// MaskCustomerNo hanya menampilkan 3 karakter terakhir nomor tujuan.
func MaskCustomerNo(no string) string {
	r := []rune(no)
	if len(r) <= 3 {
		return no
	}
	return strings.Repeat("*", len(r)-3) + string(r[len(r)-3:])
}

// MaskAmount menampilkan dua digit pertama nominal: "IDR 15xxx".
func MaskAmount(amount float64) string {
	s := strconv.FormatInt(int64(amount+0.5), 10)
	if len(s) <= 2 {
		return "IDR " + s
	}
	return "IDR " + s[:2] + strings.Repeat("x", len(s)-2)
}

// FormatIndoDateTime memformat waktu "20-12-2026 14:05:09" di zona loc.
func FormatIndoDateTime(t time.Time, loc *time.Location) string {
	return t.In(loc).Format("02-01-2006 15:04:05")
}

var slugJunk = regexp.MustCompile(`[^a-z0-9]+`)

// Slug membuat slug huruf kecil dengan tanda hubung.
func Slug(s string) string {
	return strings.Trim(slugJunk.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

const idChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

func randomString(n int, chars string) string {
	b := make([]byte, n)
	for i := range b {
		k, _ := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		b[i] = chars[k.Int64()]
	}
	return string(b)
}

// ProviderTrxID membuat id baru untuk kirim ulang pesanan: ORDERID-XXXXXX.
func ProviderTrxID(orderID string) string { return orderID + "-" + randomString(6, idChars) }

// NewOrderID membuat order id "ORD-<detik unix><4 angka acak>". Arvemart
// lama memakai "ORD-<detik>", yang bisa bentrok bila dua pesanan masuk di
// detik yang sama; angka acak juga membuat id tidak mudah ditebak.
func NewOrderID(now time.Time) string {
	return "ORD-" + strconv.FormatInt(now.Unix(), 10) + randomString(4, "0123456789")
}

// errorCodes sama dengan ERROR_CODES di lib/utils.ts.
var errorCodes = map[string]string{
	"CUTOFF":        "Produk sedang dalam masa cut off (maintenance provider)",
	"VIP_ERROR":     "Gagal menghubungi server VipReseller",
	"VIP_FAILED":    "Pesanan ditolak oleh VipReseller",
	"VIP_PENDING":   "Pesanan sedang diproses VipReseller",
	"VIP_ERR":       "Terjadi kesalahan saat diproses VipReseller",
	"VIP_CHECK":     "Hasil belum diketahui: cek riwayat di VipReseller sebelum retry",
	"INSUFF":        "Saldo provider tidak mencukupi",
	"NOPROF":        "Konfigurasi aplikasi tidak ditemukan",
	"ALL_OFFLINE":   "Semua provider sedang offline",
	"NETWORK_ERROR": "Gagal koneksi ke provider",
	"PARSE_ERR":     "Response provider tidak dapat dibaca",
}

// ErrorDescription menjelaskan kode last_error_code.
func ErrorDescription(code string) string {
	if d, ok := lookupCode(errorCodes, code); ok {
		return d
	}
	return "Kesalahan tidak diketahui"
}

// lookupCode mencari kode di peta, juga kode yang tersimpan terpotong 10
// karakter (kolom last_error_code VARCHAR(10), mis. "VIP_PENDIN").
func lookupCode(m map[string]string, code string) (string, bool) {
	if d, ok := m[code]; ok {
		return d, true
	}
	if len(code) == 10 {
		for k, d := range m {
			if len(k) > 10 && k[:10] == code {
				return d, true
			}
		}
	}
	return "", false
}

// rcDescriptions sama dengan RC_DESCRIPTIONS di lib/utils.ts.
var rcDescriptions = map[string]string{
	"00": "Transaksi berhasil", "03": "Transaksi sedang diproses", "40": "Nomor tujuan tidak valid",
	"43": "Saldo tidak mencukupi", "44": "Nomor sudah pernah diisi", "45": "Stok habis",
	"06": "Kesalahan internal, silakan coba lagi", "07": "Produk sedang gangguan", "08": "Timed out",
	"17": "Refill status transaksi", "39": "Transaksi dibatalkan", "54": "Sistem sedang sibuk",
	"VIP_ERR": "Terjadi kesalahan saat diproses provider",
}

// RCDescription menjelaskan kode RC provider.
func RCDescription(rc string) string {
	if d, ok := rcDescriptions[rc]; ok {
		return d
	}
	return "Kode error tidak dikenal"
}

// pageErrorDescriptions dipakai halaman detail transaksi (sama dengan
// ERROR_DESCRIPTIONS di app/(user)/history/[orderid]/page.jsx).
var pageErrorDescriptions = map[string]string{
	"00": "Transaksi Sukses", "01": "Timeout", "02": "Transaksi Gagal", "03": "Transaksi Pending",
	"40": "Payload Error", "41": "Signature tidak valid", "42": "Gagal memproses API Buyer",
	"43": "SKU tidak ditemukan atau Non-Aktif", "44": "Saldo tidak cukup", "45": "IP tidak dikenali",
	"47": "Transaksi terjadi di buyer lain", "54": "Nomor Tujuan Salah", "55": "Produk Sedang Gangguan",
	"58": "Sedang Cut Off", "99": "DF Router Issue", "201": "Transaksi Pending",
	"CUTOFF": "Produk sedang dalam masa cut off", "INSUFF": "Saldo tidak cukup",
	"NETWORK_ERROR": "Koneksi jaringan terputus", "TIMEOUT": "Request timeout",
	"VIP_ERROR":   "Gagal menghubungi server VIP-Reseller",
	"VIP_FAILED":  "Transaksi gagal dari VIP-Reseller",
	"VIP_PENDING": "Transaksi sedang diproses VIP-Reseller",
	"VIP_ERR":     "VIP-Reseller mengembalikan error",
	"VIP_UNKNOWN": "Status tidak dikenal dari VIP-Reseller",
	"VIP_CHECK":   "Pesanan sedang dicek admin ke provider",
}

// PageErrorDescription menjelaskan kode error untuk pembeli.
func PageErrorDescription(code string) string {
	if code == "" {
		return ""
	}
	if d, ok := lookupCode(pageErrorDescriptions, code); ok {
		return d
	}
	return "Error tidak dikenal"
}

// ---- cut off ----

func parseHM(s string) (int, bool) {
	h, m, ok := strings.Cut(strings.TrimSpace(s), ":")
	if !ok {
		return 0, false
	}
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return hh*60 + mm, true
}

// InCutoff memberi tahu apakah now (waktu toko) berada di jam cut off
// produk start-end ("23:00"-"00:30"). Sama dengan isWithinCutoff: jam
// sama berarti tidak ada cut off, 00:00-23:59 berarti cut off seharian.
func InCutoff(start, end string, now time.Time) bool {
	s, ok1 := parseHM(start)
	e, ok2 := parseHM(end)
	if !ok1 || !ok2 || s == e {
		return false
	}
	if s == 0 && e == 23*60+59 {
		return true
	}
	n := now.Hour()*60 + now.Minute()
	if s > e {
		return n >= s || n <= e
	}
	return n >= s && n <= e
}

// CutoffEnd adalah waktu produk bisa diproses lagi: akhir cut off + 5
// menit, atau nil jika sedang tidak cut off.
func CutoffEnd(start, end string, now time.Time) *time.Time {
	s, ok1 := parseHM(start)
	e, ok2 := parseHM(end)
	if !ok1 || !ok2 || s == e || !InCutoff(start, end, now) {
		return nil
	}
	next := time.Date(now.Year(), now.Month(), now.Day(), e/60, e%60, 0, 0, now.Location())
	if s > e && now.Hour()*60+now.Minute() >= s {
		next = next.AddDate(0, 0, 1)
	}
	next = next.Add(5 * time.Minute)
	return &next
}
