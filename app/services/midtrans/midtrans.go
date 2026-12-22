// Package midtrans adalah klien Midtrans: Core API (charge VA, QRIS, gerai
// retail), Snap (halaman bayar untuk metode lain), GET Status dan tanda
// tangan notifikasi. Status lunas hanya diambil dari GET Status.
package midtrans

import (
	"bytes"
	"context"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Alamat API Midtrans.
const (
	SandboxAPIURL     = "https://api.sandbox.midtrans.com"
	ProductionAPIURL  = "https://api.midtrans.com"
	SandboxSnapURL    = "https://app.sandbox.midtrans.com"
	ProductionSnapURL = "https://app.midtrans.com"
)

var (
	// ErrNotConfigured berarti MIDTRANS_SERVER_KEY kosong.
	ErrNotConfigured = errors.New("Midtrans credentials not configured")
	// ErrNotFound berarti transaksi belum ada di Midtrans (pembeli belum
	// membuka halaman bayar Snap atau charge belum dibuat).
	ErrNotFound = errors.New("transaksi tidak ditemukan di Midtrans")
)

// Client memanggil API Midtrans.
type Client struct {
	ServerKey string
	APIURL    string
	SnapURL   string
	HTTP      *http.Client
}

// FromEnv membuat klien dari MIDTRANS_SERVER_KEY. Alamat API: MIDTRANS_API_URL
// dan MIDTRANS_SNAP_URL jika diisi (dipakai tes); selain itu production bila
// MIDTRANS_IS_PRODUCTION=true, sandbox bila false. Bila kosong, server key
// sandbox (diawali "SB-") memakai sandbox dan lainnya production.
func FromEnv() *Client {
	key := strings.TrimSpace(os.Getenv("MIDTRANS_SERVER_KEY"))
	prod := !strings.HasPrefix(key, "SB-")
	switch strings.ToLower(strings.TrimSpace(os.Getenv("MIDTRANS_IS_PRODUCTION"))) {
	case "1", "true", "yes":
		prod = true
	case "0", "false", "no":
		prod = false
	}
	api, snap := SandboxAPIURL, SandboxSnapURL
	if prod {
		api, snap = ProductionAPIURL, ProductionSnapURL
	}
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv("MIDTRANS_API_URL")), "/"); v != "" {
		api = v
	}
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv("MIDTRANS_SNAP_URL")), "/"); v != "" {
		snap = v
	}
	return &Client{ServerKey: key, APIURL: api, SnapURL: snap, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// Configured memberi tahu apakah server key sudah diisi.
func (c *Client) Configured() bool { return c.ServerKey != "" }

// Signature menghitung signature_key notifikasi:
// SHA512(order_id + status_code + gross_amount + server key).
func Signature(orderID, statusCode, grossAmount, serverKey string) string {
	h := sha512.Sum512([]byte(orderID + statusCode + grossAmount + serverKey))
	return hex.EncodeToString(h[:])
}

// ValidSignature membandingkan signature_key dengan waktu konstan.
func (c *Client) ValidSignature(orderID, statusCode, grossAmount, got string) bool {
	if c.ServerKey == "" || got == "" {
		return false
	}
	want := Signature(orderID, statusCode, grossAmount, c.ServerKey)
	return subtle.ConstantTimeCompare([]byte(strings.ToLower(strings.TrimSpace(got))), []byte(want)) == 1
}

// do mengirim permintaan bertanda Basic auth (server key sebagai username).
func (c *Client) do(ctx context.Context, method, u string, payload any, notifyURL string) (int, []byte, error) {
	if !c.Configured() {
		return 0, nil, ErrNotConfigured
	}
	var body io.Reader
	if payload != nil {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(payload); err != nil {
			return 0, nil, err
		}
		body = &buf
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(c.ServerKey+":")))
	if notifyURL != "" {
		// URL notifikasi per transaksi (menggantikan Notification URL di
		// dashboard), supaya notifikasi selalu kembali ke webhook web ini.
		req.Header.Set("X-Override-Notification", notifyURL)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return res.StatusCode, raw, err
}

// Charge adalah permintaan pembayaran.
type Charge struct {
	OrderID   string
	Amount    int64
	Product   string
	Name      string
	Email     string
	Phone     string
	FinishURL string // halaman setelah bayar di Snap
	NotifyURL string // webhook notifikasi untuk transaksi ini
	// Method adalah kode metode bayar (bca, bni, bri, cimb, permata, qris,
	// alfamart, indomaret, gopay, ...) dan Type jenisnya (bank_transfer,
	// qris, cstore, lainnya).
	Method, Type string
	Expiry       time.Duration
	// Strict: Snap hanya menampilkan metode itu dan tidak dicoba ulang
	// dengan semua metode bila metode belum aktif (untuk kartu internasional).
	Strict bool
}

// Payment adalah hasil pembuatan pembayaran.
type Payment struct {
	Snap          bool // true = pembeli diarahkan ke halaman Snap (URL)
	TransactionID string
	PaymentType   string // payment_type Midtrans atau "snap"
	VA            string // nomor VA atau kode bayar gerai
	QR            string
	URL           string
	SnapToken     string
	Expiry        string // "2026-12-23 10:00:00" (WIB) bila ada
	Raw           json.RawMessage
}

// coreRequest menyusun body POST /v2/charge untuk metode yang tampil di
// halaman toko sendiri (nomor VA, QRIS, kode gerai). ok=false berarti metode
// ini memakai Snap.
func coreRequest(ch Charge) (map[string]any, bool) {
	body := map[string]any{}
	switch ch.Type {
	case "bank_transfer":
		switch ch.Method {
		case "bca", "bni", "bri", "cimb":
			body["payment_type"] = "bank_transfer"
			body["bank_transfer"] = map[string]any{"bank": ch.Method}
		case "permata":
			body["payment_type"] = "permata"
		default:
			return nil, false
		}
	case "qris":
		body["payment_type"] = "qris"
		body["qris"] = map[string]any{"acquirer": "gopay"}
	case "cstore":
		if ch.Method != "alfamart" && ch.Method != "indomaret" {
			return nil, false
		}
		body["payment_type"] = "cstore"
		body["cstore"] = map[string]any{"store": ch.Method, "message": truncRunes(ch.Product, 20)}
	default:
		return nil, false
	}
	body["transaction_details"] = map[string]any{"order_id": ch.OrderID, "gross_amount": ch.Amount}
	body["item_details"] = items(ch)
	body["customer_details"] = customer(ch)
	if m := int(ch.Expiry.Minutes()); m > 0 {
		body["custom_expiry"] = map[string]any{"expiry_duration": m, "unit": "minute"}
	}
	return body, true
}

func items(ch Charge) []map[string]any {
	name := truncRunes(ch.Product, 50)
	if name == "" {
		name = ch.OrderID
	}
	return []map[string]any{{"id": truncRunes(ch.OrderID, 50), "price": ch.Amount, "quantity": 1, "name": name}}
}

func customer(ch Charge) map[string]any {
	c := map[string]any{}
	if ch.Name != "" {
		c["first_name"] = truncRunes(ch.Name, 255)
	}
	if ch.Email != "" {
		c["email"] = ch.Email
	}
	if ch.Phone != "" {
		c["phone"] = ch.Phone
	}
	return c
}

func truncRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// snapPayments memetakan kode metode toko ke enabled_payments Snap. Kosong
// berarti semua metode yang aktif di akun Midtrans ditampilkan.
var snapPayments = map[string]string{
	"gopay": "gopay", "shopeepay": "shopeepay", "mandiri": "echannel", "bca": "bca_va", "bni": "bni_va",
	"bri": "bri_va", "permata": "permata_va", "cimb": "cimb_va", "alfamart": "alfamart", "indomaret": "indomaret",
	"kredivo": "kredivo", "akulaku": "akulaku", "qris": "other_qris", "credit_card": "credit_card",
}

// Create membuat pembayaran: Core API untuk VA (BCA, BNI, BRI, CIMB,
// Permata), QRIS dan Alfamart/Indomaret, Snap untuk metode lain.
func (c *Client) Create(ctx context.Context, ch Charge) (Payment, error) {
	if body, ok := coreRequest(ch); ok {
		return c.charge(ctx, body, ch.NotifyURL)
	}
	return c.snap(ctx, ch)
}

func (c *Client) charge(ctx context.Context, body map[string]any, notifyURL string) (Payment, error) {
	var p Payment
	code, raw, err := c.do(ctx, http.MethodPost, c.APIURL+"/v2/charge", body, notifyURL)
	if err != nil {
		return p, err
	}
	var r struct {
		StatusCode        string `json:"status_code"`
		StatusMessage     string `json:"status_message"`
		TransactionID     string `json:"transaction_id"`
		PaymentType       string `json:"payment_type"`
		TransactionStatus string `json:"transaction_status"`
		VANumbers         []struct {
			Bank     string `json:"bank"`
			VANumber string `json:"va_number"`
		} `json:"va_numbers"`
		PermataVA   string `json:"permata_va_number"`
		PaymentCode string `json:"payment_code"`
		QRString    string `json:"qr_string"`
		ExpiryTime  string `json:"expiry_time"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return p, fmt.Errorf("Midtrans charge: HTTP %d, jawaban tidak terbaca", code)
	}
	if code >= 300 || (r.StatusCode != "201" && r.StatusCode != "200") || r.TransactionID == "" {
		msg := r.StatusMessage
		if msg == "" {
			msg = strconv.Itoa(code)
		}
		return p, fmt.Errorf("Midtrans charge: %s %s", r.StatusCode, msg)
	}
	p.TransactionID, p.PaymentType, p.Expiry, p.Raw = r.TransactionID, r.PaymentType, r.ExpiryTime, raw
	switch {
	case len(r.VANumbers) > 0:
		p.VA = r.VANumbers[0].VANumber
	case r.PermataVA != "":
		p.VA = r.PermataVA
	case r.PaymentCode != "":
		p.VA = r.PaymentCode
	}
	// QRIS tampil di halaman toko dari qr_string; URL hanya untuk Snap.
	p.QR = r.QRString
	return p, nil
}

func (c *Client) snap(ctx context.Context, ch Charge) (Payment, error) {
	body := map[string]any{
		"transaction_details": map[string]any{"order_id": ch.OrderID, "gross_amount": ch.Amount},
		"item_details":        items(ch),
		"customer_details":    customer(ch),
	}
	if ch.FinishURL != "" {
		body["callbacks"] = map[string]any{"finish": ch.FinishURL}
	}
	if m := int(ch.Expiry.Minutes()); m > 0 {
		body["expiry"] = map[string]any{"unit": "minutes", "duration": m}
	}
	if ep := snapPayments[ch.Method]; ep != "" {
		body["enabled_payments"] = []string{ep}
	}
	if ch.Method == "credit_card" {
		body["credit_card"] = map[string]any{"secure": true} // 3D Secure
	}
	p, err := c.snapCall(ctx, body, ch.NotifyURL)
	if err != nil && body["enabled_payments"] != nil && !ch.Strict {
		// Metode itu belum aktif di akun Midtrans: tampilkan semua metode
		// yang aktif supaya pembeli tetap bisa membayar.
		delete(body, "enabled_payments")
		p, err = c.snapCall(ctx, body, ch.NotifyURL)
	}
	return p, err
}

func (c *Client) snapCall(ctx context.Context, body map[string]any, notifyURL string) (Payment, error) {
	var p Payment
	code, raw, err := c.do(ctx, http.MethodPost, c.SnapURL+"/snap/v1/transactions", body, notifyURL)
	if err != nil {
		return p, err
	}
	var r struct {
		Token         string   `json:"token"`
		RedirectURL   string   `json:"redirect_url"`
		ErrorMessages []string `json:"error_messages"`
	}
	_ = json.Unmarshal(raw, &r)
	if code >= 300 || r.Token == "" || r.RedirectURL == "" {
		return p, fmt.Errorf("Midtrans Snap: HTTP %d %s", code, strings.Join(r.ErrorMessages, "; "))
	}
	return Payment{Snap: true, PaymentType: "snap", URL: r.RedirectURL, SnapToken: r.Token, Raw: raw}, nil
}

// Status adalah hasil GET /v2/{order_id}/status.
type Status struct {
	OrderID           string
	TransactionID     string
	TransactionStatus string
	FraudStatus       string
	PaymentType       string
	GrossAmount       int64
	Raw               json.RawMessage
}

// Paid: settlement, atau capture dengan fraud_status accept. capture +
// challenge belum lunas (menunggu keputusan di dashboard Midtrans).
func (s Status) Paid() bool {
	switch s.TransactionStatus {
	case "settlement":
		return s.FraudStatus == "" || s.FraudStatus == "accept"
	case "capture":
		return s.FraudStatus == "accept"
	}
	return false
}

// GetStatus menanyakan status transaksi berdasarkan order id.
func (c *Client) GetStatus(ctx context.Context, orderID string) (Status, error) {
	var s Status
	code, raw, err := c.do(ctx, http.MethodGet, c.APIURL+"/v2/"+url.PathEscape(orderID)+"/status", nil, "")
	if err != nil {
		return s, err
	}
	var r struct {
		StatusCode        string `json:"status_code"`
		StatusMessage     string `json:"status_message"`
		OrderID           string `json:"order_id"`
		TransactionID     string `json:"transaction_id"`
		TransactionStatus string `json:"transaction_status"`
		FraudStatus       string `json:"fraud_status"`
		PaymentType       string `json:"payment_type"`
		GrossAmount       string `json:"gross_amount"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return s, fmt.Errorf("Midtrans status: HTTP %d, jawaban tidak terbaca", code)
	}
	if code == http.StatusNotFound || r.StatusCode == "404" {
		return s, ErrNotFound
	}
	if code >= 300 || r.TransactionStatus == "" {
		return s, fmt.Errorf("Midtrans status: %s %s", r.StatusCode, r.StatusMessage)
	}
	amt, err := strconv.ParseFloat(strings.TrimSpace(r.GrossAmount), 64)
	if err != nil {
		return s, fmt.Errorf("Midtrans status: gross_amount %q tidak valid", r.GrossAmount)
	}
	return Status{OrderID: r.OrderID, TransactionID: r.TransactionID, TransactionStatus: r.TransactionStatus, FraudStatus: r.FraudStatus,
		PaymentType: r.PaymentType, GrossAmount: int64(math.Round(amt)), Raw: raw}, nil
}

// MapStatus mengubah hasil GET Status menjadi payment_status toko. Status
// yang tidak dikenal (refund, authorize) mengembalikan "" (tidak diubah).
func MapStatus(s Status) string {
	switch {
	case s.Paid():
		return "settlement"
	case s.TransactionStatus == "pending" || s.TransactionStatus == "capture":
		return "pending"
	case s.TransactionStatus == "expire":
		return "expired"
	case s.TransactionStatus == "cancel":
		return "cancel"
	case s.TransactionStatus == "deny":
		return "deny"
	case s.TransactionStatus == "failure":
		return "failed"
	}
	return ""
}

// Notification adalah isi HTTP notification Midtrans. Hanya dipakai untuk
// tahu pesanan mana yang dicek ulang.
type Notification struct {
	OrderID           string `json:"order_id"`
	StatusCode        string `json:"status_code"`
	GrossAmount       string `json:"gross_amount"`
	SignatureKey      string `json:"signature_key"`
	TransactionID     string `json:"transaction_id"`
	TransactionStatus string `json:"transaction_status"`
	FraudStatus       string `json:"fraud_status"`
}
