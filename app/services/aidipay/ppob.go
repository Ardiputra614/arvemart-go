// Package aidipay adalah klien PPOB AidiPay (pulsa, paket data, token PLN):
// https://member.aidipay.com/docs/ppob/overview. Kunci dan tanda tangan
// callback sama dengan pembayaran, dari paket payment ARVES GO.
package aidipay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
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

// Products mengambil semua produk PPOB aktif.
func (c Client) Products(ctx context.Context) ([]Product, error) {
	var out []Product
	_, err := c.call(ctx, http.MethodGet, "/v1.0/ppob/products", nil, &out)
	return out, err
}

// TopUp membeli produk. externalID yang sama mengembalikan transaksi yang
// sudah ada, jadi aman diulang dan dipakai untuk mengecek status.
func (c Client) TopUp(ctx context.Context, code, customerNo, externalID string) (Transaction, error) {
	var t Transaction
	raw, err := c.call(ctx, http.MethodPost, "/v1.0/ppob/topup",
		map[string]any{"product_code": code, "customer_no": customerNo, "external_id": externalID}, &t)
	t.Raw = raw
	if err == nil && t.UUID == "" {
		err = &Error{Status: 200, Message: "jawaban tanpa nomor transaksi"}
	}
	return t, err
}
