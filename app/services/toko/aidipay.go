package toko

import (
	"arvemart-go/app/services/aidipay"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/packages/payment"

	"arvemart-go/app/models"
	"arvemart-go/app/services/vip"
)

var (
	// ErrAidiPayMismatch berarti jawaban AidiPay bukan milik pesanan ini.
	ErrAidiPayMismatch = errors.New("AidiPay: reference tidak cocok")
	// ErrAidiPayAmount berarti nominal AidiPay berbeda dari tagihan.
	ErrAidiPayAmount = errors.New("AidiPay: nominal tidak cocok")
	// ErrNotAidiPay berarti pesanan tidak dibuat lewat AidiPay.
	ErrNotAidiPay = errors.New("pesanan tidak dibuat lewat AidiPay")
)

// IsAidiPay memberi tahu apakah pesanan dibayar lewat AidiPay.
func IsAidiPay(t models.Transaction) bool { return deref(t.AidiPayReference) != "" }

// aidipayFromEnv membaca kunci AidiPay. Sama seperti VIP, koneksinya hanya
// lewat IPv4 supaya IP server yang dikenali tidak berubah-ubah.
func aidipayFromEnv() *aidipay.Gateway {
	a := aidipay.FromEnv()
	a.HTTP = &http.Client{Timeout: 30 * time.Second, Transport: vip.Transport()}
	return a
}

// createAidiPayPayment membuat VA, QRIS atau pembayaran e-wallet AidiPay
// sesuai metode pilihan pembeli.
func (s *Service) createAidiPayPayment(ctx context.Context, c *aidipay.Gateway, q Quote, b Body, orderID, baseURL string) (payment.Payment, error) {
	o := gatewayOrder(q, b, orderID, baseURL, "aidipay")
	// OVO mengirim notifikasi ke nomor ini, jadi harus nomor pembeli.
	if aidipay.Code(o.Method) == "ovo" && b.Str("wa_pembeli") == "" {
		return payment.Payment{}, bad("Isi nomor WhatsApp yang terdaftar di OVO")
	}
	p, err := c.Create(ctx, o)
	if errors.Is(err, payment.ErrMethod) {
		return p, bad("Metode pembayaran tidak tersedia")
	}
	return p, err
}

// fillAidiPay menyimpan hasil pembuatan pembayaran ke kolom aidipay_*. VA
// atau QRIS tanpa kode dicatat sebagai "redirect".
func fillAidiPay(t *models.Transaction, p payment.Payment) {
	t.AidiPayReference = strPtr(p.ID)
	t.AidiPayPaymentURL = strPtr(p.URL)
	t.AidiPayPayCode = fit255(p.Code)
	t.AidiPayQRString = strPtr(p.QR)
	t.AidiPayExpiry = p.ExpiresAt
	raw, _ := json.Marshal(map[string]any{"create": p.Raw})
	t.AidiPayResponse = strPtr(string(raw))
	switch deref(t.PaymentType) {
	case "bank_transfer":
		if p.Code == "" {
			t.PaymentType = strPtr("redirect")
		}
	case "qris":
		if p.QR == "" {
			t.PaymentType = strPtr("redirect")
		}
	}
}

// SameAidiPayPayment membandingkan reference di notifikasi dengan reference
// pesanan: nomor VA atau nomor referensi (bagian terakhir) harus sama.
func SameAidiPayPayment(stored, notice string) bool {
	last := func(s string) string {
		return strings.TrimSpace(s[strings.LastIndexByte(s, '|')+1:])
	}
	return last(stored) != "" && last(stored) == last(notice)
}

// AidiPayVerify menanyakan status pembayaran ke AidiPay (satu-satunya sumber
// kebenaran) dengan reference milik pesanan, lalu memperbarui pesanan.
func (s *Service) AidiPayVerify(ctx context.Context, t models.Transaction) (string, error) {
	if !IsAidiPay(t) {
		return "", ErrNotAidiPay
	}
	tx, err := s.AidiPay().Status(ctx, payment.Ref{OrderID: t.OrderID, ID: deref(t.AidiPayReference)})
	if errors.Is(err, payment.ErrNotFound) {
		return t.PaymentStatus, nil
	}
	if err != nil {
		return "", err
	}
	if tx.OrderID != t.OrderID {
		return "", ErrAidiPayMismatch
	}
	status := paymentStatus(tx)
	if status == "" {
		return t.PaymentStatus, nil // refund atau status tak dikenal
	}
	// Tagihan dibuat dengan nominal tetap (VA tertutup, QRIS dinamis), jadi
	// jawaban tanpa nominal diterima; nominal yang berbeda ditolak.
	if status == "settlement" && tx.Amount != 0 && !tx.Covers(int64(math.Round(t.GrossAmount))) {
		s.Log.Warn("AidiPay: nominal lunas berbeda dari tagihan", "order", t.OrderID, "amount", tx.Amount, "tagihan", t.GrossAmount)
		return "", ErrAidiPayAmount
	}
	if t.PaymentStatus == "settlement" {
		status = "settlement"
	}
	if status == t.PaymentStatus && status != "settlement" {
		return status, nil
	}
	vals := map[string]any{"payment_status": status, "aidipay_response": mergeTripay(t.AidiPayResponse, tx.Raw)}
	if status == "settlement" && tx.PaidAt != nil && t.PaidAt == nil {
		vals["paid_at"] = *tx.PaidAt
	}
	return s.applyStatus(ctx, t, status, vals, tx.ID)
}

// ReconcileAidiPay: cadangan bila callback AidiPay terlambat atau hilang.
func (s *Service) ReconcileAidiPay(ctx context.Context) error {
	if !s.AidiPay().Configured() {
		return nil
	}
	since := s.Now().UTC().Add(-48 * time.Hour)
	rows, err := s.Transactions().Where("payment_status", "pending").WhereNotNull("aidipay_reference").
		Where("created_at", ">", since).OrderBy("id").Limit(100).Get(ctx)
	if err != nil {
		return err
	}
	for _, t := range rows {
		if _, err := s.AidiPayVerify(ctx, t); err != nil {
			s.Log.Warn("cek ulang AidiPay gagal", "order", t.OrderID, "error", err)
		}
	}
	return nil
}
