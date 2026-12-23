// Package tripay adalah klien Tripay closed payment: membuat transaksi untuk
// satu metode, cek detail transaksi (satu-satunya sumber status lunas) dan
// tanda tangan callback.
package tripay

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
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

// Alamat API Tripay.
const (
	SandboxURL    = "https://tripay.co.id/api-sandbox"
	ProductionURL = "https://tripay.co.id/api"
)

var (
	// ErrNotConfigured berarti TRIPAY_API_KEY, TRIPAY_PRIVATE_KEY atau
	// TRIPAY_MERCHANT_CODE kosong.
	ErrNotConfigured = errors.New("Tripay credentials not configured")
	// ErrNotFound berarti reference tidak dikenal Tripay.
	ErrNotFound = errors.New("transaksi tidak ditemukan di Tripay")
)

// Client memanggil API Tripay.
type Client struct {
	APIKey       string
	PrivateKey   string
	MerchantCode string
	BaseURL      string
	HTTP         *http.Client
}

// FromEnv membuat klien dari TRIPAY_API_KEY, TRIPAY_PRIVATE_KEY dan
// TRIPAY_MERCHANT_CODE. Alamat API: TRIPAY_BASE_URL jika diisi (tes);
// selain itu production bila TRIPAY_IS_PRODUCTION=true, sandbox bila false.
// Bila kosong, API key sandbox (diawali "DEV-") memakai sandbox dan lainnya
// production.
func FromEnv() *Client {
	key := strings.TrimSpace(os.Getenv("TRIPAY_API_KEY"))
	prod := !strings.HasPrefix(key, "DEV-")
	switch strings.ToLower(strings.TrimSpace(os.Getenv("TRIPAY_IS_PRODUCTION"))) {
	case "1", "true", "yes":
		prod = true
	case "0", "false", "no":
		prod = false
	}
	base := SandboxURL
	if prod {
		base = ProductionURL
	}
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv("TRIPAY_BASE_URL")), "/"); v != "" {
		base = v
	}
	return &Client{APIKey: key, PrivateKey: strings.TrimSpace(os.Getenv("TRIPAY_PRIVATE_KEY")),
		MerchantCode: strings.TrimSpace(os.Getenv("TRIPAY_MERCHANT_CODE")), BaseURL: base, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// Configured memberi tahu apakah semua kunci sudah diisi.
func (c *Client) Configured() bool {
	return c.APIKey != "" && c.PrivateKey != "" && c.MerchantCode != ""
}

// Signature adalah tanda tangan permintaan transaksi:
// hex(HMAC-SHA256(merchant_code + merchant_ref + amount, private key)).
func Signature(merchantCode, merchantRef string, amount int64, privateKey string) string {
	m := hmac.New(sha256.New, []byte(privateKey))
	m.Write([]byte(merchantCode + merchantRef + strconv.FormatInt(amount, 10)))
	return hex.EncodeToString(m.Sum(nil))
}

// CallbackSignature adalah isi header X-Callback-Signature:
// hex(HMAC-SHA256(body mentah, private key)).
func CallbackSignature(raw []byte, privateKey string) string {
	m := hmac.New(sha256.New, []byte(privateKey))
	m.Write(raw)
	return hex.EncodeToString(m.Sum(nil))
}

// ValidCallback membandingkan X-Callback-Signature dengan waktu konstan.
func (c *Client) ValidCallback(raw []byte, got string) bool {
	if c.PrivateKey == "" || got == "" {
		return false
	}
	return hmac.Equal([]byte(strings.ToLower(strings.TrimSpace(got))), []byte(CallbackSignature(raw, c.PrivateKey)))
}

func (c *Client) do(ctx context.Context, method, path string, payload any) (int, []byte, error) {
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
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return res.StatusCode, raw, err
}

// channels memetakan kode metode toko (seperti kode iPaymu) ke kode channel
// Tripay. Kode lain dikirim dalam huruf besar apa adanya, jadi admin juga bisa
// langsung memakai kode channel Tripay (mis. "BRIVA", "QRISC").
var channels = map[string]string{
	"bca": "BCAVA", "bni": "BNIVA", "bri": "BRIVA", "mandiri": "MANDIRIVA", "permata": "PERMATAVA",
	"cimb": "CIMBVA", "bsi": "BSIVA", "danamon": "DANAMONVA", "muamalat": "MUAMALATVA", "bmi": "MUAMALATVA",
	"ocbc": "OCBCVA", "maybank": "MYBVA", "qris": "QRIS", "alfamart": "ALFAMART", "indomaret": "INDOMARET",
	"alfamidi": "ALFAMIDI", "ovo": "OVO", "dana": "DANA", "shopeepay": "SHOPEEPAY",
}

// Channel mengembalikan kode channel Tripay untuk kode metode toko.
func Channel(code string) string {
	code = strings.TrimSpace(code)
	if ch, ok := channels[strings.ToLower(code)]; ok {
		return ch
	}
	return strings.ToUpper(code)
}

// expiryLimits: batas bayar minimum dan maksimum (menit) per channel, dari tabel
// "Daftar Channel & Biaya" (kolom Min Expired dan Max Expired) di
// https://tripay.co.id/developer. Tripay menolak expired_time di luar rentang ini.
var expiryLimits = map[string][2]int{
	"QRIS": {10, 60}, "QRISC": {10, 1440}, "QRIS2": {10, 1440}, "QRIS_SHOPEEPAY": {10, 60},
	"PERMATAVA": {60, 4320}, "MANDIRIVA": {60, 4320},
	"BNIVA": {15, 1440}, "OTHERBANKVA": {15, 1440},
	"BCAVA": {15, 4320}, "CIMBVA": {15, 4320}, "OCBCVA": {15, 4320}, "DANAMONVA": {15, 4320}, "BCASVA": {15, 4320}, "JATIMVA": {15, 4320},
	"MUAMALATVA": {60, 180}, "BSIVA": {60, 180},
	"ALFAMART": {60, 1440}, "ALFAMIDI": {60, 1440}, "INDOMARET": {15, 4320},
	"OVO": {15, 4320}, "DANA": {15, 60}, "SHOPEEPAY": {15, 60},
}

// Expiry memotong batas bayar yang diinginkan ke rentang channel metode itu
// (kode metode toko atau kode channel Tripay). Channel yang tidak ada di tabel
// (mis. BRIVA) memakai want, paling lama 24 jam, batas bawaan Tripay.
func Expiry(method string, want time.Duration) time.Duration {
	if want <= 0 {
		want = 24 * time.Hour
	}
	lim, ok := expiryLimits[Channel(method)]
	if !ok {
		lim = [2]int{1, 1440}
	}
	lo, hi := time.Duration(lim[0])*time.Minute, time.Duration(lim[1])*time.Minute
	if want > hi {
		return hi
	}
	if want < lo {
		return lo
	}
	return want
}

// Request adalah permintaan transaksi closed payment.
type Request struct {
	Method      string // kode metode toko atau kode channel Tripay
	MerchantRef string // order id toko
	Amount      int64
	Product     string
	Name        string
	Email       string
	Phone       string
	CallbackURL string
	ReturnURL   string
	Expiry      time.Duration // dipotong ke rentang channel (lihat Expiry)
	Now         time.Time
}

// Transaction adalah transaksi Tripay (hasil create atau detail).
type Transaction struct {
	Reference   string
	MerchantRef string
	Method      string
	Status      string // UNPAID | PAID | EXPIRED | FAILED | REFUND
	Amount      int64  // total tagihan Tripay (bisa termasuk biaya yang dibebankan ke pembeli)
	FeeCustomer int64
	PayCode     string // nomor VA atau kode bayar gerai
	PayURL      string // halaman bayar e-wallet (bila ada)
	CheckoutURL string
	QRString    string
	ExpiredAt   *time.Time
	PaidAt      *time.Time
	Raw         json.RawMessage
}

// Paid: status PAID.
func (t Transaction) Paid() bool { return t.Status == "PAID" }

// Covers: nominal Tripay sama dengan tagihan toko, dengan atau tanpa biaya
// yang dibebankan ke pembeli.
func (t Transaction) Covers(want int64) bool {
	return t.Amount == want || (t.FeeCustomer > 0 && t.Amount-t.FeeCustomer == want)
}

type item struct {
	SKU      string `json:"sku"`
	Name     string `json:"name"`
	Price    int64  `json:"price"`
	Quantity int    `json:"quantity"`
}

// Create membuat transaksi closed payment (POST /transaction/create).
func (c *Client) Create(ctx context.Context, r Request) (Transaction, error) {
	now := r.Now
	if now.IsZero() {
		now = time.Now()
	}
	exp := Expiry(r.Method, r.Expiry)
	name := strings.TrimSpace(r.Name)
	if name == "" {
		name = "Pelanggan"
	}
	email := strings.TrimSpace(r.Email)
	if email == "" {
		email = "pelanggan@arvemart.com"
	}
	product := r.Product
	if product == "" {
		product = r.MerchantRef
	}
	payload := map[string]any{
		"method": Channel(r.Method), "merchant_ref": r.MerchantRef, "amount": r.Amount,
		"customer_name": name, "customer_email": email,
		"order_items":  []item{{SKU: r.MerchantRef, Name: product, Price: r.Amount, Quantity: 1}},
		"expired_time": now.Add(exp).Unix(),
		"signature":    Signature(c.MerchantCode, r.MerchantRef, r.Amount, c.PrivateKey),
	}
	if r.Phone != "" {
		payload["customer_phone"] = r.Phone
	}
	if r.CallbackURL != "" {
		payload["callback_url"] = r.CallbackURL
	}
	if r.ReturnURL != "" {
		payload["return_url"] = r.ReturnURL
	}
	code, raw, err := c.do(ctx, http.MethodPost, "/transaction/create", payload)
	if err != nil {
		return Transaction{}, err
	}
	t, msg, err := parse(raw)
	if err != nil || code >= 300 || t.Reference == "" {
		if msg == "" {
			msg = strconv.Itoa(code)
		}
		return Transaction{}, fmt.Errorf("Tripay: %s", msg)
	}
	return t, nil
}

// Detail menanyakan transaksi berdasarkan reference Tripay (GET
// /transaction/detail).
func (c *Client) Detail(ctx context.Context, reference string) (Transaction, error) {
	code, raw, err := c.do(ctx, http.MethodGet, "/transaction/detail?reference="+url.QueryEscape(reference), nil)
	if err != nil {
		return Transaction{}, err
	}
	t, msg, perr := parse(raw)
	if code == http.StatusNotFound {
		return Transaction{}, ErrNotFound
	}
	if perr != nil || code >= 300 || t.Status == "" {
		if msg == "" {
			msg = strconv.Itoa(code)
		}
		return Transaction{}, fmt.Errorf("Tripay detail: %s", msg)
	}
	return t, nil
}

func num(n json.Number) int64 {
	f, _ := n.Float64()
	return int64(math.Round(f))
}

func unix(n json.Number) *time.Time {
	v, err := n.Int64()
	if err != nil || v <= 0 {
		return nil
	}
	t := time.Unix(v, 0).UTC()
	return &t
}

// parse membaca jawaban {success, message, data}. msg adalah pesan Tripay.
func parse(raw []byte) (Transaction, string, error) {
	var r struct {
		Success bool            `json:"success"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return Transaction{}, "", errors.New("jawaban Tripay tidak terbaca")
	}
	if !r.Success {
		return Transaction{}, r.Message, errors.New(r.Message)
	}
	var d struct {
		Reference   string      `json:"reference"`
		MerchantRef string      `json:"merchant_ref"`
		Method      string      `json:"payment_method"`
		Status      string      `json:"status"`
		Amount      json.Number `json:"amount"`
		FeeCustomer json.Number `json:"fee_customer"`
		PayCode     string      `json:"pay_code"`
		PayURL      string      `json:"pay_url"`
		CheckoutURL string      `json:"checkout_url"`
		QRString    string      `json:"qr_string"`
		ExpiredTime json.Number `json:"expired_time"`
		PaidAt      json.Number `json:"paid_at"`
	}
	if err := json.Unmarshal(r.Data, &d); err != nil {
		return Transaction{}, r.Message, errors.New("data Tripay tidak terbaca")
	}
	return Transaction{Reference: d.Reference, MerchantRef: d.MerchantRef, Method: d.Method, Status: strings.ToUpper(d.Status),
		Amount: num(d.Amount), FeeCustomer: num(d.FeeCustomer), PayCode: d.PayCode, PayURL: d.PayURL, CheckoutURL: d.CheckoutURL,
		QRString: d.QRString, ExpiredAt: unix(d.ExpiredTime), PaidAt: unix(d.PaidAt), Raw: r.Data}, r.Message, nil
}

// MapStatus mengubah status Tripay menjadi payment_status toko. REFUND dan
// status lain mengembalikan "" (tidak diubah).
func MapStatus(t Transaction) string {
	switch t.Status {
	case "PAID":
		return "settlement"
	case "UNPAID":
		return "pending"
	case "EXPIRED":
		return "expired"
	case "FAILED":
		return "failed"
	}
	return ""
}

// Fee adalah biaya channel: rupiah tetap (flat) dan persen.
type Fee struct {
	Flat    json.Number `json:"flat"`
	Percent json.Number `json:"percent"` // di total_fee dikirim sebagai teks
}

// Values mengembalikan biaya sebagai angka.
func (f Fee) Values() (flat, percent float64) {
	flat, _ = f.Flat.Float64()
	percent, _ = f.Percent.Float64()
	return flat, percent
}

// PaymentChannel adalah satu channel yang tersedia untuk merchant.
type PaymentChannel struct {
	Group       string `json:"group"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	FeeMerchant Fee    `json:"fee_merchant"`
	FeeCustomer Fee    `json:"fee_customer"`
	IconURL     string `json:"icon_url"`
	Active      bool   `json:"active"`
}

// PaymentChannels membaca channel merchant (GET /merchant/payment-channel).
func (c *Client) PaymentChannels(ctx context.Context) ([]PaymentChannel, error) {
	code, raw, err := c.do(ctx, http.MethodGet, "/merchant/payment-channel", nil)
	if err != nil {
		return nil, err
	}
	var r struct {
		Success bool             `json:"success"`
		Message string           `json:"message"`
		Data    []PaymentChannel `json:"data"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, errors.New("jawaban Tripay tidak terbaca")
	}
	if code >= 300 || !r.Success {
		if r.Message == "" {
			r.Message = strconv.Itoa(code)
		}
		return nil, fmt.Errorf("Tripay: %s", r.Message)
	}
	return r.Data, nil
}

// Callback adalah isi callback Tripay. Hanya dipakai untuk tahu transaksi
// mana yang dicek ulang.
type Callback struct {
	Reference   string `json:"reference"`
	MerchantRef string `json:"merchant_ref"`
	Status      string `json:"status"`
}
