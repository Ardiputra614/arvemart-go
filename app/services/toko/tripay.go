package toko

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"arvemart-go/app/models"
	"arvemart-go/app/services/ipaymu"
	"arvemart-go/app/services/tripay"
)

var (
	// ErrTripayMismatch berarti transaksi Tripay bukan milik pesanan ini.
	ErrTripayMismatch = errors.New("Tripay: reference tidak cocok")
	// ErrTripayAmount berarti nominal Tripay berbeda dari tagihan.
	ErrTripayAmount = errors.New("Tripay: nominal tidak cocok")
	// ErrNotTripay berarti pesanan tidak dibuat lewat Tripay.
	ErrNotTripay = errors.New("pesanan tidak dibuat lewat Tripay")
)

// IsTripay memberi tahu apakah pesanan dibuat lewat Tripay.
func IsTripay(t models.Transaction) bool { return deref(t.TripayReference) != "" }

// tripayPayment adalah hasil pembuatan transaksi Tripay.
type tripayPayment struct {
	tx     tripay.Transaction
	expiry *time.Time
}

// createTripayPayment membuat transaksi closed payment untuk metode yang
// dipilih pembeli. VA dan gerai menampilkan kode bayar, QRIS menampilkan QR
// di halaman toko; metode lain lewat halaman checkout Tripay.
func (s *Service) createTripayPayment(ctx context.Context, c *tripay.Client, q Quote, b Body, orderID, baseURL string) (tripayPayment, error) {
	// Batas bayar mengikuti channel Tripay: QRIS, DANA dan ShopeePay paling lama
	// 60 menit, VA BSI/Muamalat 3 jam, VA lain dan gerai 24 jam.
	exp := tripay.Expiry(q.Method.Code, 24*time.Hour)
	now := s.Now().UTC()
	tx, err := c.Create(ctx, tripay.Request{
		Method: q.Method.Code, MerchantRef: orderID, Amount: int64(math.Round(q.Gross)), Product: q.Product.ProductName,
		Name: b.Str("customer_name"), Email: b.Str("email"), Phone: ipaymu.Phone(b.Str("wa_pembeli")),
		CallbackURL: baseURL + "/api/webhook/tripay", ReturnURL: baseURL + "/history/" + orderID, Expiry: exp, Now: now,
	})
	if err != nil {
		return tripayPayment{}, err
	}
	if tx.MerchantRef != "" && tx.MerchantRef != orderID {
		return tripayPayment{}, ErrTripayMismatch
	}
	p := tripayPayment{tx: tx, expiry: tx.ExpiredAt}
	if p.expiry == nil {
		e := now.Add(exp)
		p.expiry = &e
	}
	return p, nil
}

// paymentURL adalah halaman bayar pesanan Tripay: pay_url (e-wallet) atau
// checkout_url.
func (p tripayPayment) paymentURL() string {
	if p.tx.PayURL != "" {
		return p.tx.PayURL
	}
	return p.tx.CheckoutURL
}

// fill menyimpan hasil transaksi Tripay ke kolom tripay_*. Metode yang
// biasanya tampil di halaman toko (VA, QRIS, gerai) tetapi tidak mendapat
// kode bayar atau QR dicatat sebagai "redirect" supaya halaman menampilkan
// tombol Bayar Sekarang.
func (p tripayPayment) fill(t *models.Transaction) {
	t.TripayReference = strPtr(p.tx.Reference)
	t.TripayMethod = fit255(p.tx.Method)
	t.TripayPaymentURL = strPtr(p.paymentURL())
	t.TripayPayCode = fit255(p.tx.PayCode)
	t.TripayQRString = strPtr(p.tx.QRString)
	t.TripayExpiry = p.expiry
	raw, _ := json.Marshal(map[string]any{"create": p.tx.Raw})
	t.TripayResponse = strPtr(string(raw))
	switch deref(t.PaymentType) {
	case "bank_transfer", "cstore":
		if p.tx.PayCode == "" {
			t.PaymentType = strPtr("redirect")
		}
	case "qris":
		if p.tx.QRString == "" {
			t.PaymentType = strPtr("redirect")
		}
	}
}

// TripayVerify mengecek pesanan Tripay lewat transaction/detail (satu-
// satunya sumber kebenaran) lalu memperbarui pesanan. Reference yang dicek
// selalu milik pesanan (dicatat saat checkout); lunas hanya bila PAID,
// merchant_ref sama dan nominal sama dengan gross_amount pesanan.
func (s *Service) TripayVerify(ctx context.Context, t models.Transaction) (string, error) {
	if !IsTripay(t) {
		return "", ErrNotTripay
	}
	tx, err := s.Tripay().Detail(ctx, deref(t.TripayReference))
	if errors.Is(err, tripay.ErrNotFound) {
		return t.PaymentStatus, nil
	}
	if err != nil {
		return "", err
	}
	if tx.MerchantRef != t.OrderID || (tx.Reference != "" && !strings.EqualFold(tx.Reference, deref(t.TripayReference))) {
		return "", ErrTripayMismatch
	}
	status := tripay.MapStatus(tx)
	if status == "" {
		return t.PaymentStatus, nil // REFUND: tidak mengubah status toko
	}
	if status == "settlement" && !tx.Covers(int64(math.Round(t.GrossAmount))) {
		s.Log.Warn("Tripay: nominal lunas berbeda dari tagihan", "order", t.OrderID, "amount", tx.Amount, "fee_customer", tx.FeeCustomer, "tagihan", t.GrossAmount)
		return "", ErrTripayAmount
	}
	if t.PaymentStatus == "settlement" {
		status = "settlement"
	}
	if status == t.PaymentStatus && status != "settlement" {
		return status, nil
	}
	vals := map[string]any{"payment_status": status, "tripay_response": mergeTripay(t.TripayResponse, tx.Raw)}
	if status == "settlement" && tx.PaidAt != nil && t.PaidAt == nil {
		vals["paid_at"] = *tx.PaidAt
	}
	return s.applyStatus(ctx, t, status, vals, tx.Reference)
}

// mergeTripay menyimpan hasil cek detail di samping jawaban create.
func mergeTripay(old *string, detail json.RawMessage) string {
	m := map[string]json.RawMessage{}
	if old != nil {
		_ = json.Unmarshal([]byte(*old), &m)
	}
	if len(detail) > 0 && json.Valid(detail) {
		m["detail"] = detail
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// ReconcileTripay: cadangan bila callback Tripay terlambat atau hilang.
// Pesanan Tripay yang masih pending dari 2 hari terakhir dicek ulang.
func (s *Service) ReconcileTripay(ctx context.Context) error {
	if !s.Tripay().Configured() {
		return nil
	}
	since := s.Now().UTC().Add(-48 * time.Hour)
	rows, err := s.Transactions().Where("payment_status", "pending").WhereNotNull("tripay_reference").
		Where("created_at", ">", since).OrderBy("id").Limit(100).Get(ctx)
	if err != nil {
		return err
	}
	for _, t := range rows {
		if _, err := s.TripayVerify(ctx, t); err != nil {
			s.Log.Warn("cek ulang Tripay gagal", "order", t.OrderID, "error", err)
		}
	}
	return nil
}
