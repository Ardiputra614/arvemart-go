// Package wa mengirim notifikasi WhatsApp lewat wa-gateway milik toko
// (github.com/Ardiputra614/wa-gateway) dan notifikasi Telegram untuk admin.
// Isi pesan sama dengan lib/wa.ts di arvemart-nextjs. Jika WA_GATEWAY_URL
// atau WA_GATEWAY_KEY kosong, pesan dilewati dan dicatat di log.
package wa

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/packages/wagateway"
)

// Client mengirim pesan lewat paket wagateway ARVES GO, dengan aturan toko:
// tanpa konfigurasi pesan dilewati, dan kegagalan dicatat di log.
type Client struct {
	*wagateway.Client
	Log *slog.Logger
}

// FromEnv membuat klien dari WA_GATEWAY_URL dan WA_GATEWAY_KEY.
func FromEnv(log *slog.Logger) *Client {
	if log == nil {
		log = slog.Default()
	}
	return &Client{Client: wagateway.FromEnv(), Log: log}
}

// Send memasukkan pesan ke antrean wa-gateway. ref membuat pesan yang sama
// tidak terkirim dua kali walau dipanggil ulang (job aman diulang).
// Gagal kirim hanya dicatat, tidak menggagalkan proses transaksi.
func (c *Client) Send(ctx context.Context, to, text, ref string) error {
	if !c.Configured() {
		c.Log.Info("[WA] WA_GATEWAY_URL atau WA_GATEWAY_KEY kosong, notifikasi dilewati", "ref", ref)
		return nil
	}
	_, err := c.Client.Send(ctx, to, text, ref)
	if errors.Is(err, wagateway.ErrPhone) {
		return nil
	}
	if err != nil {
		c.Log.Warn("[WA] gagal kirim notifikasi", "ref", ref, "error", err)
	}
	return err
}

// Tx adalah data transaksi yang dipakai di pesan.
type Tx struct {
	OrderID      string
	ProductName  string
	CustomerNo   string
	CustomerName string
	WaPembeli    string
	GrossAmount  float64
	// Store dan Link hanya dipakai pesan sukses: nama toko di atas judul dan
	// alamat riwayat pembelian.
	Store, Link string
	// Jenis menyesuaikan pesan cek tujuan: "game", "hp", "pln", "tagihan",
	// atau kosong untuk lainnya.
	Jenis string
}

// tujuan: apa yang diminta dicek, dan judul isiannya, menurut jenis produk.
func tujuan(jenis string) (minta, label, benar string) {
	switch jenis {
	case "game":
		return "ID akun (dan Zone/Server ID bila ada)", "ID akun", "ID/Server yang benar"
	case "hp":
		return "nomor HP tujuannya", "Nomor HP", "nomor HP yang benar"
	case "pln":
		return "nomor meter atau ID pelanggan PLN", "Nomor meter/ID", "nomor yang benar"
	case "tagihan":
		return "nomor atau ID pelanggannya", "ID pelanggan", "nomor yang benar"
	}
	return "data tujuannya", "Tujuan", "data yang benar"
}

func name(t Tx) string {
	if t.CustomerName == "" {
		return "Pelanggan"
	}
	return t.CustomerName
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// Rupiah memformat angka seperti Intl.NumberFormat("id-ID"): 15.000.
func Rupiah(n float64) string {
	v := int64(n + 0.5)
	if n < 0 {
		v = int64(n - 0.5)
	}
	neg := v < 0
	if neg {
		v = -v
	}
	s := fmt.Sprint(v)
	var out []byte
	for i := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, s[i])
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}

// SuccessText adalah pesan "TOPUP BERHASIL" untuk pembeli, dengan nama toko
// di atasnya dan tautan riwayat pembelian bila ada.
func SuccessText(t Tx, sn string) string {
	if sn == "" {
		sn = "N/A"
	}
	var lines []string
	if t.Store != "" {
		lines = append(lines, "*"+strings.ToUpper(t.Store)+"*")
	}
	lines = append(lines,
		"✅ *TOPUP BERHASIL*",
		"",
		"Halo *"+name(t)+"*!",
		"",
		"📋 *Detail Transaksi:*",
		"Order ID: "+t.OrderID,
		"Produk: "+dash(t.ProductName),
		"Target: "+t.CustomerNo,
		"Total: Rp "+Rupiah(t.GrossAmount),
		"",
		"🔑 *SN / Voucher:* "+sn,
		"",
	)
	if t.Link != "" {
		lines = append(lines, "🧾 *Riwayat pembelian:*", t.Link, "")
	}
	lines = append(lines, "Terima kasih telah menggunakan layanan kami.")
	return strings.Join(lines, "\n")
}

// Alasan penolakan provider yang urusan internal toko atau provider (saldo,
// batas permintaan, IP, API key, layanan, gangguan), yang menyebut nomor
// tujuan pembeli, dan yang menyatakan isian itu keliru. Alasan internal
// diperiksa lebih dulu, supaya "layanan tidak ditemukan" tidak dianggap
// nomor salah.
var (
	internalReason = regexp.MustCompile(`admin|duplikat|duplicate|saldo|balance|request|limit|\bip\b|\bapi\b|\bkey\b|signature|whitelist|layanan|service|produk|product|stok|stock|gangguan|maintenance|perbaikan|cut ?off|koneksi|connection|timeout|sistem|system|internal`)
	targetReason   = regexp.MustCompile(`tujuan|nomor|\bno\b|target|user ?id|\bid\b|player|\bzone\b|zona|server ?id|username|msisdn|\blink\b|akun game`)
	wrongReason    = regexp.MustCompile(`salah|tidak benar|digit kurang|kurang atau lebih|keliru|invalid|wrong|tidak valid|tidak ditemukan|not found|tidak terdaftar|tidak dikenal|tidak sesuai|tidak aktif|kurang digit|bukan`)
)

// AsksBuyer memberi tahu apakah pembeli perlu diminta mengecek tujuannya:
// hanya bila provider menolak pesanan (bukan gangguan koneksi sebelum
// terkirim) dan alasannya menyebut nomor atau isian tujuan yang keliru.
// Tanpa alasan, atau alasan yang tidak jelas, cukup ke admin.
func AsksBuyer(rc, msg string) bool {
	if rc != "VIP_FAILED" && rc != "VIP_ERR" && rc != "AP_FAILED" {
		return false
	}
	m := strings.ToLower(msg)
	return !internalReason.MatchString(m) && targetReason.MatchString(m) && wrongReason.MatchString(m)
}

// CheckTargetText adalah pesan netral untuk pembeli saat pesanannya ditolak
// provider: minta nomor/ID tujuan dicek, tanpa menyebut bahwa itu salah dan
// tanpa isi pesan dari provider. contact adalah tautan WhatsApp toko, boleh
// kosong.
func CheckTargetText(t Tx, contact string) string {
	var lines []string
	if t.Store != "" {
		lines = append(lines, "*"+strings.ToUpper(t.Store)+"*")
	}
	minta, label, benar := tujuan(t.Jenis)
	lines = append(lines,
		"⚠️ *PESANAN BELUM BERHASIL*",
		"",
		"Halo *"+name(t)+"*!",
		"",
		"Pesanan Anda belum berhasil diproses. Mohon cek kembali "+minta+":",
		"",
		"Order ID: "+t.OrderID,
		"Produk: "+dash(t.ProductName),
		label+": "+t.CustomerNo,
		"",
		"Kalau ada yang keliru, balas pesan ini dengan Order ID dan "+benar+".",
		"Kalau sudah benar, balas saja \"sudah benar\" supaya kami periksa.",
	)
	if contact != "" {
		lines = append(lines, "", "Customer Service: "+contact)
	}
	return strings.Join(lines, "\n")
}

// FailedAdminText adalah pesan internal untuk admin saat topup gagal.
func FailedAdminText(t Tx, rc, msg string) string {
	lines := []string{
		"⚠️ *[INTERNAL] ERROR TOPUP - " + rc + "*",
		"",
		"Detail Transaksi:",
		"Order ID: " + t.OrderID,
		"Produk: " + dash(t.ProductName),
		"Target: " + t.CustomerNo,
		"Total: Rp " + Rupiah(t.GrossAmount),
		"",
		"Kode Error: " + rc,
		"Pesan: " + msg,
		"",
		"Customer tetap melihat status pending.",
		"Tidak diulang otomatis: buka transaksinya, perbaiki data lalu proses ulang, atau tandai Gagal dan refund.",
	}
	if t.WaPembeli != "" {
		if AsksBuyer(rc, msg) {
			lines = append(lines, "Pembeli diminta mengecek nomor tujuan lewat WA (sekali per pesanan): "+t.WaPembeli)
		} else {
			lines = append(lines, "Pembeli tidak dikirimi WA. Kalau nomornya salah, kirim lewat tombol di detail transaksi. Nomor pembeli: "+t.WaPembeli)
		}
	}
	return strings.Join(lines, "\n")
}

// PendingText adalah pesan "PEMBAYARAN PENDING" setelah pesanan dibuat.
// expiry sudah diformat waktu Indonesia, atau kosong.
func PendingText(t Tx, paymentURL, expiry string) string {
	lines := []string{
		"💳 *PEMBAYARAN PENDING*",
		"",
		"Halo *" + name(t) + "*!",
		"",
		"Pesanan Anda dengan Order ID *" + t.OrderID + "* menunggu pembayaran.",
		"",
		"Total: Rp " + Rupiah(t.GrossAmount),
	}
	if paymentURL != "" {
		lines = append(lines, "\nLink pembayaran: "+paymentURL)
	} else {
		lines = append(lines, "")
	}
	if expiry != "" {
		lines = append(lines, "\nBerlaku sampai: "+expiry)
	} else {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

// AdminPhone adalah nomor WA admin (WA_ADMIN).
func AdminPhone() string {
	if v := strings.TrimSpace(os.Getenv("WA_ADMIN")); v != "" {
		return v
	}
	return DefaultAdminPhone
}

// DefaultAdminPhone dipakai bila WA_ADMIN kosong, sama dengan lib/wa.ts.
const DefaultAdminPhone = "6287864705664"

// Telegram mengirim pesan ke chat admin. chatEnv adalah nama env chat id,
// misalnya TELEGRAM_CHAT_GAGAL atau TELEGRAM_CHAT_GANGGUAN. Dilewati jika
// TELEGRAM_BOT_TOKEN atau chat id kosong.
func Telegram(ctx context.Context, chatEnv, text string, markdown bool) error {
	token := strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN"))
	chat := strings.TrimSpace(os.Getenv(chatEnv))
	if token == "" || chat == "" {
		return nil
	}
	base := strings.TrimRight(os.Getenv("TELEGRAM_API_URL"), "/")
	if base == "" {
		base = "https://api.telegram.org"
	}
	body := map[string]string{"chat_id": chat, "text": text}
	if markdown {
		body["parse_mode"] = "Markdown"
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/bot"+token+"/sendMessage", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		slog.Warn("[TG] gagal kirim", "error", strings.ReplaceAll(err.Error(), token, "***"))
		return err
	}
	res.Body.Close()
	return nil
}

// OrderFailedTelegram memberi tahu admin di Telegram bahwa pesanan gagal.
func OrderFailedTelegram(ctx context.Context, orderID, message string) error {
	return Telegram(ctx, "TELEGRAM_CHAT_GAGAL", "⚠️ Pesanan gagal: "+orderID+"\n"+message, false)
}

// ProductDownTelegram memberi tahu admin bahwa produk gangguan.
func ProductDownTelegram(ctx context.Context, productName, reason string) error {
	return Telegram(ctx, "TELEGRAM_CHAT_GANGGUAN", "⚠️ Produk gangguan: *"+productName+"*\n"+reason, true)
}
