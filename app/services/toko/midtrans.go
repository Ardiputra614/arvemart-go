package toko

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	"arvemart-go/app/models"
	"arvemart-go/app/services/ipaymu"
	"arvemart-go/app/services/midtrans"
)

// Gateway pembayaran untuk pesanan baru (PAYMENT_GATEWAY). Pesanan lama tetap
// diselesaikan lewat gateway yang membuatnya: pesanan Midtrans dikenali dari
// kolom midtrans_order_id, sisanya iPaymu.
const (
	GatewayIPaymu   = "ipaymu"
	GatewayMidtrans = "midtrans"
	GatewayTripay   = "tripay"
)

var (
	// ErrMidtransMismatch berarti hasil GET Status bukan milik pesanan ini.
	ErrMidtransMismatch = errors.New("Midtrans: order id tidak cocok")
	// ErrMidtransAmount berarti nominal lunas di Midtrans berbeda dari tagihan.
	ErrMidtransAmount = errors.New("Midtrans: nominal tidak cocok")
	// ErrNotMidtrans berarti pesanan dibuat lewat iPaymu.
	ErrNotMidtrans = errors.New("pesanan tidak dibuat lewat Midtrans")
)

// TypeCardIntl adalah jenis metode bayar untuk pembeli luar negeri: kartu
// kredit/debit internasional (Visa, Mastercard, JCB, Amex) lewat halaman
// Snap Midtrans, apa pun PAYMENT_GATEWAY. Harga tetap dalam rupiah; jaringan
// kartu mengonversi ke mata uang kartu pembeli.
const TypeCardIntl = "kartu_internasional"

// ActiveGateway adalah gateway untuk pesanan baru. PAYMENT_GATEWAY yang
// diisi (tripay, midtrans, ipaymu) selalu dipakai. Bila kosong: Tripay bila
// kuncinya lengkap, lalu Midtrans bila server key ada, selain itu iPaymu,
// supaya server yang belum punya kunci Tripay tetap bisa menerima bayaran.
func (s *Service) ActiveGateway() string {
	switch g := strings.ToLower(strings.TrimSpace(os.Getenv("PAYMENT_GATEWAY"))); g {
	case GatewayMidtrans, GatewayTripay, GatewayIPaymu:
		return g
	}
	switch {
	case s.Tripay().Configured():
		return GatewayTripay
	case s.Midtrans().Configured():
		return GatewayMidtrans
	}
	return GatewayIPaymu
}

// CardIntlAvailable: kartu internasional tersedia bila Midtrans dikonfigurasi.
func CardIntlAvailable() bool { return midtrans.FromEnv().Configured() }

// VisibleMethods menyembunyikan metode kartu internasional bila Midtrans
// belum dikonfigurasi.
func VisibleMethods(rows []models.PaymentMethod) []models.PaymentMethod {
	if CardIntlAvailable() {
		return rows
	}
	out := make([]models.PaymentMethod, 0, len(rows))
	for _, m := range rows {
		if m.Type != TypeCardIntl {
			out = append(out, m)
		}
	}
	return out
}

// IsMidtrans memberi tahu apakah pesanan dibuat lewat Midtrans.
func IsMidtrans(t models.Transaction) bool { return deref(t.MidtransOrderID) != "" }

// PayVA adalah nomor VA (atau kode bayar gerai Midtrans/Tripay) pesanan.
func PayVA(t models.Transaction) string {
	if IsTripay(t) {
		return deref(t.TripayPayCode)
	}
	if IsMidtrans(t) {
		return deref(t.MidtransVa)
	}
	return deref(t.IpaymuVa)
}

// PayURL adalah halaman bayar (checkout Tripay, Snap atau iPaymu redirect).
func PayURL(t models.Transaction) string {
	if IsTripay(t) {
		return deref(t.TripayPaymentURL)
	}
	if IsMidtrans(t) {
		return deref(t.MidtransPaymentURL)
	}
	return deref(t.IpaymuPaymentURL)
}

// PayExpiry adalah batas waktu bayar yang tercatat di kolom gateway.
func PayExpiry(t models.Transaction) *time.Time {
	if IsTripay(t) {
		return t.TripayExpiry
	}
	if IsMidtrans(t) {
		return t.MidtransExpiry
	}
	return t.IpaymuExpiry
}

// midtransQR membaca string QRIS dari kolom, atau dari jawaban charge bila
// lebih panjang dari 255 karakter.
func midtransQR(t models.Transaction) string {
	if v := deref(t.MidtransQRString); v != "" {
		return v
	}
	if t.MidtransResponse == nil {
		return ""
	}
	var r struct {
		QR     string `json:"qr_string"`
		Charge struct {
			QR string `json:"qr_string"`
		} `json:"charge"`
	}
	_ = json.Unmarshal([]byte(*t.MidtransResponse), &r)
	if r.Charge.QR != "" {
		return r.Charge.QR
	}
	return r.QR
}

// createMidtransPayment: Core API untuk VA/QRIS/gerai (nomor tampil di
// halaman toko), Snap untuk metode lain (pembeli diarahkan ke halaman bayar).
func (s *Service) createMidtransPayment(ctx context.Context, c *midtrans.Client, q Quote, b Body, orderID, baseURL string) (payment, error) {
	expiry := 24 * time.Hour
	if q.Method.Type == "qris" {
		expiry = time.Hour
	}
	ch := midtrans.Charge{
		OrderID: orderID, Amount: int64(math.Round(q.Gross)), Product: q.Product.ProductName,
		Name: b.Str("customer_name"), Email: b.Str("email"), Phone: ipaymu.Phone(b.Str("wa_pembeli")),
		FinishURL: baseURL + "/history/" + orderID, NotifyURL: baseURL + "/api/webhook/midtrans", Method: strings.ToLower(q.Method.Code), Type: q.Method.Type, Expiry: expiry,
	}
	if q.Method.Type == TypeCardIntl {
		// Hanya kartu, dengan 3D Secure; tidak jatuh ke metode lain.
		ch.Method, ch.Strict = "credit_card", true
	}
	mp, err := c.Create(ctx, ch)
	if err != nil {
		return payment{}, err
	}
	p := payment{url: mp.URL, session: mp.TransactionID, va: mp.VA, qr: mp.QR, ref: orderID, mtType: mp.PaymentType, snapToken: mp.SnapToken, raw: mp.Raw}
	p.expiry = ipaymu.ParseExpiry(mp.Expiry, s.Loc)
	if p.expiry == nil {
		e := s.Now().UTC().Add(expiry)
		p.expiry = &e
	}
	return p, nil
}

// fillMidtrans menyimpan hasil pembayaran Midtrans ke kolom midtrans_*.
// Metode yang biasanya tampil di halaman toko (VA, QRIS, gerai) tetapi
// dibayar lewat Snap dicatat sebagai "snap" supaya halaman menampilkan
// tombol Bayar Sekarang.
func (p payment) fillMidtrans(t *models.Transaction, orderID string) {
	t.MidtransOrderID = strPtr(orderID)
	t.MidtransTransactionID = fit255(p.session)
	t.MidtransPaymentType = fit255(p.mtType)
	t.MidtransPaymentURL = fit255(p.url)
	t.MidtransSnapToken = fit255(p.snapToken)
	t.MidtransVa = fit255(p.va)
	t.MidtransQRString = fit255(p.qr)
	t.MidtransExpiry = p.expiry
	raw, _ := json.Marshal(map[string]any{"charge": p.raw})
	t.MidtransResponse = strPtr(string(raw))
	if p.mtType == "snap" && slices.Contains([]string{"bank_transfer", "qris", "cstore"}, deref(t.PaymentType)) {
		t.PaymentType = strPtr("snap")
	}
}

// closedStatuses adalah payment_status pesanan yang ditutup tanpa bayar.
var closedStatuses = []any{"expired", "failed", "cancel", "deny"}

// Settle menandai pesanan lunas. Pesanan yang sudah ditutup (kedaluwarsa
// atau gagal bayar) tetapi ternyata dibayar, misalnya VA masih berlaku,
// dibuka lagi supaya tetap dikirim, asalkan belum pernah dikirim ke provider
// dan saldo belum dipotong. Pembukaan dijaga di klausa WHERE, jadi dua
// callback bersamaan tidak mengembalikan pesanan yang sudah diproses ke
// "pending" (yang bisa membuat order dikirim dua kali).
func (s *Service) Settle(ctx context.Context, t models.Transaction, vals map[string]any, trxID string) error {
	now := s.Now().UTC()
	if trxID != "" {
		vals["transaction_id"] = trxID
	}
	if t.PaidAt == nil {
		vals["paid_at"] = now
	}
	if t.PaymentStatus != "settlement" && !Done(t.DigiflazzStatus) {
		vals["next_retry_at"] = now.Add(SafetyRetry)
	}
	if slices.Contains(closedStatuses, any(t.PaymentStatus)) {
		reopen := map[string]any{"digiflazz_status": "pending", "status_message": "Pembayaran diterima"}
		for k, v := range vals {
			reopen[k] = v
		}
		reopen["next_retry_at"] = now.Add(SafetyRetry)
		n, err := s.Transactions().Where("id", t.ID).WhereIn("payment_status", closedStatuses...).
			WhereIn("digiflazz_status", "Gagal", "failed").WhereNull("provider_trx_id").WhereNull("saldo_debited_at").
			Update(ctx, reopen)
		if err != nil || n > 0 {
			return err
		}
		s.Log.Warn("callback pembayaran: pesanan tertutup dibayar tetapi tidak dibuka lagi", "order", t.OrderID)
		delete(vals, "next_retry_at")
	}
	_, err := s.Transactions().Where("id", t.ID).Update(ctx, vals)
	return err
}

// MidtransVerify mengecek status pesanan Midtrans lewat GET Status (satu-
// satunya sumber kebenaran) lalu memperbarui pesanan: lunas hanya bila
// settlement (atau capture + accept), order id sama dan nominal sama persis
// dengan gross_amount pesanan. Mengembalikan payment_status sesudahnya.
func (s *Service) MidtransVerify(ctx context.Context, t models.Transaction) (string, error) {
	if !IsMidtrans(t) {
		return "", ErrNotMidtrans
	}
	st, err := s.Midtrans().GetStatus(ctx, t.OrderID)
	if errors.Is(err, midtrans.ErrNotFound) {
		return t.PaymentStatus, nil // pembeli belum membuka halaman bayar
	}
	if err != nil {
		return "", err
	}
	if st.OrderID != t.OrderID {
		return "", ErrMidtransMismatch
	}
	status := midtrans.MapStatus(st)
	if status == "" {
		return t.PaymentStatus, nil // refund/authorize: tidak mengubah status toko
	}
	if status == "settlement" && st.GrossAmount != int64(math.Round(t.GrossAmount)) {
		s.Log.Warn("Midtrans: nominal lunas berbeda dari tagihan", "order", t.OrderID, "gross", st.GrossAmount, "tagihan", t.GrossAmount)
		return "", ErrMidtransAmount
	}
	// Pesanan yang sudah lunas tidak turun status karena notifikasi terlambat.
	if t.PaymentStatus == "settlement" {
		status = "settlement"
	}
	if status == t.PaymentStatus && status != "settlement" {
		return status, nil
	}
	vals := map[string]any{"payment_status": status, "midtrans_response": mergeResponse(t.MidtransResponse, st.Raw)}
	if st.TransactionID != "" {
		vals["midtrans_transaction_id"] = st.TransactionID
	}
	if st.PaymentType != "" {
		vals["midtrans_payment_type"] = st.PaymentType
	}
	return s.applyStatus(ctx, t, status, vals, st.TransactionID)
}

// applyStatus menyimpan payment_status hasil cek ulang ke gateway (Midtrans
// atau Tripay): lunas lewat Settle (bisa membuka lagi pesanan tertutup),
// pending dan tertutup hanya untuk pesanan yang masih pending. Pesanan yang
// baru lunas langsung diproses.
func (s *Service) applyStatus(ctx context.Context, t models.Transaction, status string, vals map[string]any, trxID string) (string, error) {
	switch status {
	case "settlement":
		if err := s.Settle(ctx, t, vals, trxID); err != nil {
			return "", err
		}
	case "pending":
		if _, err := s.Transactions().Where("id", t.ID).Where("payment_status", "pending").Update(ctx, vals); err != nil {
			return "", err
		}
	default:
		// Ditutup gateway (kedaluwarsa, dibatalkan, ditolak, gagal): sama
		// dengan ExpireOrder, dan hanya untuk pesanan yang masih pending.
		vals["digiflazz_status"] = "Gagal"
		vals["status_message"] = "Pembayaran " + map[string]string{"expired": "kadaluarsa", "cancel": "dibatalkan", "deny": "ditolak", "failed": "gagal"}[status]
		if _, err := s.Transactions().Where("id", t.ID).Where("payment_status", "pending").Update(ctx, vals); err != nil {
			return "", err
		}
	}
	s.PublishID(ctx, t.ID)
	if status == "settlement" && t.PaymentStatus != "settlement" {
		s.Dispatch(ctx, t.ID, 0)
	}
	return status, nil
}

// mergeResponse menyimpan hasil cek status di samping jawaban charge (yang
// memuat QRIS dan nomor VA), karena midtrans_response adalah kolom JSON.
func mergeResponse(old *string, status json.RawMessage) string {
	m := map[string]json.RawMessage{}
	if old != nil {
		_ = json.Unmarshal([]byte(*old), &m)
	}
	if len(status) > 0 && json.Valid(status) {
		m["status"] = status
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// ReconcileMidtrans: cadangan bila notifikasi Midtrans terlambat atau hilang.
// Pesanan Midtrans yang masih pending dari 2 hari terakhir dicek ulang.
func (s *Service) ReconcileMidtrans(ctx context.Context) error {
	if !s.Midtrans().Configured() {
		return nil
	}
	since := s.Now().UTC().Add(-48 * time.Hour)
	rows, err := s.Transactions().Where("payment_status", "pending").WhereNotNull("midtrans_order_id").
		Where("created_at", ">", since).OrderBy("id").Limit(100).Get(ctx)
	if err != nil {
		return err
	}
	for _, t := range rows {
		if _, err := s.MidtransVerify(ctx, t); err != nil {
			s.Log.Warn("cek ulang Midtrans gagal", "order", t.OrderID, "error", err)
		}
	}
	return nil
}
