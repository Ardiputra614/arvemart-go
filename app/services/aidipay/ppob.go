// Package aidipay adalah klien PPOB AidiPay (pulsa, paket data, token PLN,
// tagihan PDAM dan BPJS, voucher game):
// https://member.aidipay.com/docs/ppob/overview. Kunci dan tanda tangan
// callback sama dengan pembayaran, dari paket payment ARVES GO.
package aidipay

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
	"strconv"
	"strings"

	"github.com/Ardiputra614/arves-go/packages/payment"
)

// Client memanggil API PPOB dengan kunci AidiPay.
type Client struct{ *payment.AidiPay }

// Product adalah satu baris GET /v1.0/ppob/products.
type Product struct {
	Code     string  `json:"provider_code"`
	Category string  `json:"category"`
	Operator string  `json:"operator"`
	Name     string  `json:"name"`
	Billing  string  `json:"billing_mode"`
	Price    float64 `json:"harga_jual"`
	Nominal  float64 `json:"nominal"`
	Status   string  `json:"status"`
	Active   bool    `json:"is_active"`
}

// Transaction adalah hasil TopUp dan isi callback PPOB.
type Transaction struct {
	UUID       string `json:"tx_uuid"`
	ExternalID string `json:"external_id"`
	Status     string `json:"status"` // PENDING, SUCCESS, FAILED, REFUND
	Serial     string `json:"serial_number"`
	Message    string `json:"status_message"`
	Event      string `json:"event_type"`
	Raw        []byte `json:"-"`
}

// Event adalah event_type callback PPOB.
const Event = "ppob.transaction.updated"

// Error adalah jawaban AidiPay yang menolak permintaan.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("AidiPay: HTTP %d", e.Status)
	}
	return "AidiPay: " + e.Message
}

// Rejected: AidiPay pasti tidak membuat transaksi (data atau produk salah).
func Rejected(err error) bool {
	var e *Error
	return errors.As(err, &e) && (e.Status == 400 || e.Status == 404)
}

// NoBalance: saldo merchant di AidiPay tidak cukup.
func NoBalance(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == 402
}

func (c Client) call(ctx context.Context, method, path string, body, out any) ([]byte, error) {
	var in io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		in = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, in)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("X-PROJECT-ID", c.ProjectID)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("AidiPay tidak dapat dihubungi")
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, errors.New("jawaban AidiPay terputus")
	}
	var a struct {
		Status  string          `json:"status"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	bad := json.Unmarshal(raw, &a) != nil
	if res.StatusCode >= 300 || bad || !strings.EqualFold(a.Status, "success") {
		return raw, &Error{Status: res.StatusCode, Message: a.Message}
	}
	if err := json.Unmarshal(a.Data, out); err != nil {
		return raw, &Error{Status: res.StatusCode, Message: "jawaban tidak terbaca"}
	}
	return raw, nil
}

// VerifyPPOB memeriksa tanda tangan callback PPOB menurut dokumentasi PPOB:
// HMAC-SHA256 dari isi saja (tanpa waktu). Aman diulang karena callback PPOB
// hanya mengubah pesanan dengan tx_uuid yang sama dan belum selesai.
func (c Client) VerifyPPOB(signature string, body []byte) bool {
	m := hmac.New(sha256.New, []byte(c.WebhookSecret))
	m.Write(body)
	return c.WebhookSecret != "" && hmac.Equal([]byte(strings.ToLower(strings.TrimSpace(signature))), []byte(hex.EncodeToString(m.Sum(nil))))
}

// PLNBillAmount adalah bill_amount yang wajib dikirim untuk token PLN bertipe
// charge; 0 bila produk itu tidak memerlukannya.
func (c Client) PLNBillAmount(ctx context.Context, code string) (int64, error) {
	var d struct {
		Items []struct {
			Code   string  `json:"product_code"`
			Amount float64 `json:"bill_amount"`
		} `json:"items"`
	}
	if _, err := c.call(ctx, http.MethodGet, "/v1.0/ppob/pln-token", nil, &d); err != nil {
		return 0, err
	}
	for _, i := range d.Items {
		if i.Code == code {
			return int64(math.Round(i.Amount)), nil
		}
	}
	return 0, nil
}

// Balance adalah saldo merchant di AidiPay. Bentuk jawabannya tidak
// didokumentasikan, jadi angka dicari di nama yang lazim.
func (c Client) Balance(ctx context.Context) (float64, error) {
	var d any
	if _, err := c.call(ctx, http.MethodGet, "/v1.0/ppob/balance", nil, &d); err != nil {
		return 0, err
	}
	if m, ok := d.(map[string]any); ok {
		for _, k := range []string{"balance", "saldo", "available_balance", "amount"} {
			if v, ok := m[k]; ok {
				d = v
				break
			}
		}
	}
	switch v := d.(type) {
	case float64:
		return v, nil
	case string:
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f, nil
		}
	}
	return 0, errors.New("jawaban saldo AidiPay tidak terbaca")
}

// Products mengambil semua produk PPOB aktif.
func (c Client) Products(ctx context.Context) ([]Product, error) {
	var out []Product
	_, err := c.call(ctx, http.MethodGet, "/v1.0/ppob/products", nil, &out)
	return out, err
}

// Bill adalah jawaban cek tagihan pascabayar.
type Bill struct {
	Ref    string  `json:"inquiry_ref"` // wajib dikirim saat membayar
	Name   string  `json:"customer_name"`
	Amount float64 `json:"bill_amount"`
	Admin  float64 `json:"admin_fee"`
	Total  float64 `json:"total_amount"` // dibayar pembeli
	Final  float64 `json:"final_price"`  // dipotong dari saldo merchant
	Period any     `json:"period"`
}

// Price adalah harga untuk pembeli, tidak pernah di bawah potongan saldo.
func (b Bill) Price() float64 {
	total := b.Total
	if total <= 0 {
		total = b.Amount + b.Admin
	}
	return math.Round(max(total, b.Final))
}

// PeriodText adalah periode tagihan, "" bila tidak dikirim.
func (b Bill) PeriodText() string {
	if b.Period == nil {
		return ""
	}
	return fmt.Sprint(b.Period)
}

// Inquiry mengecek tagihan pascabayar.
func (c Client) Inquiry(ctx context.Context, code, customerNo string) (Bill, error) {
	var b Bill
	_, err := c.call(ctx, http.MethodPost, "/v1.0/ppob/inquiry",
		map[string]any{"product_code": code, "customer_no": customerNo}, &b)
	if err == nil && (b.Ref == "" || b.Amount <= 0 || b.Final <= 0) {
		err = &Error{Status: 200, Message: "jawaban tagihan tidak lengkap"}
	}
	return b, err
}

// TopUp membeli produk. externalID yang sama mengembalikan transaksi yang
// sudah ada, jadi aman diulang dan dipakai untuk mengecek status. ref dan
// amount untuk tagihan (dari Inquiry); amount saja untuk token PLN bertipe
// charge (dari PLNBillAmount).
func (c Client) TopUp(ctx context.Context, code, customerNo, externalID, ref string, amount int64) (Transaction, error) {
	var t Transaction
	body := map[string]any{"product_code": code, "customer_no": customerNo, "external_id": externalID}
	if ref != "" {
		body["inquiry_ref"] = ref
	}
	if amount > 0 {
		body["bill_amount"] = amount
	}
	raw, err := c.call(ctx, http.MethodPost, "/v1.0/ppob/topup", body, &t)
	t.Raw = raw
	if err == nil && t.UUID == "" {
		err = &Error{Status: 200, Message: "jawaban tanpa nomor transaksi"}
	}
	return t, err
}
