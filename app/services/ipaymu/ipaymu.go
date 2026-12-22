// Package ipaymu adalah klien API iPaymu v2, sama dengan lib/ipaymu.ts di
// arvemart-nextjs: body JSON ditandatangani HMAC-SHA256 dengan API key.
package ipaymu

import (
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
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Alamat API iPaymu.
const (
	ProductionURL = "https://my.ipaymu.com/api/v2"
	SandboxURL    = "https://sandbox.ipaymu.com/api/v2"
)

// ErrNotConfigured berarti IPAYMU_VA atau IPAYMU_API_KEY kosong.
var ErrNotConfigured = errors.New("iPaymu credentials not configured")

// Client memanggil API iPaymu.
type Client struct {
	VA      string
	APIKey  string
	BaseURL string
	HTTP    *http.Client
}

// FromEnv membuat klien dari IPAYMU_VA dan IPAYMU_API_KEY. Alamat API:
// IPAYMU_BASE_URL jika diisi, selain itu production saat IPAYMU_SANDBOX=false
// atau (IPAYMU_SANDBOX kosong dan APP_ENV=production), sisanya sandbox.
func FromEnv() *Client {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("IPAYMU_BASE_URL")), "/")
	if base == "" {
		base = SandboxURL
		sandbox := strings.ToLower(strings.TrimSpace(os.Getenv("IPAYMU_SANDBOX")))
		prod := strings.EqualFold(os.Getenv("APP_ENV"), "production")
		if sandbox == "false" || sandbox == "0" || (sandbox == "" && prod) {
			base = ProductionURL
		}
	}
	return &Client{
		VA:      strings.TrimSpace(os.Getenv("IPAYMU_VA")),
		APIKey:  strings.TrimSpace(os.Getenv("IPAYMU_API_KEY")),
		BaseURL: base,
		HTTP:    &http.Client{Timeout: 30 * time.Second},
	}
}

// Configured memberi tahu apakah VA dan API key sudah diisi.
func (c *Client) Configured() bool { return c.VA != "" && c.APIKey != "" }

// Sign menghitung tanda tangan permintaan ke iPaymu:
// HMAC-SHA256(apiKey, "POST:" + va + ":" + sha256(body) + ":" + apiKey).
func Sign(va, apiKey string, body []byte) string {
	sum := sha256.Sum256(body)
	raw := "POST:" + va + ":" + hex.EncodeToString(sum[:]) + ":" + apiKey
	m := hmac.New(sha256.New, []byte(apiKey))
	m.Write([]byte(raw))
	return hex.EncodeToString(m.Sum(nil))
}

// CallbackSignature adalah tanda tangan callback seperti di arvemart-nextjs:
// HMAC-SHA256(apiKey, method + ":" + va + ":" + rawBody + ":" + apiKey).
func CallbackSignature(method, va, apiKey string, raw []byte) string {
	m := hmac.New(sha256.New, []byte(apiKey))
	m.Write([]byte(method + ":" + va + ":" + string(raw) + ":" + apiKey))
	return hex.EncodeToString(m.Sum(nil))
}

// VerifyCallback membandingkan tanda tangan dengan waktu konstan.
func VerifyCallback(va, apiKey string, raw []byte, got string) bool {
	if got == "" || va == "" || apiKey == "" {
		return false
	}
	want := CallbackSignature("POST", va, apiKey, raw)
	return hmac.Equal([]byte(strings.ToLower(strings.TrimSpace(got))), []byte(want))
}

// Data adalah isi "Data" dari jawaban iPaymu.
type Data map[string]any

// String mengambil nilai teks; angka dibulatkan seperti ipaymuGetString.
func (d Data) String(key string) string {
	switch v := d[key].(type) {
	case string:
		return v
	case float64:
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return ""
}

// Call mengirim payload ke path (misalnya "/payment/direct") dan
// mengembalikan Data. Status selain 200 menjadi error berisi pesan iPaymu.
func (c *Client) Call(ctx context.Context, path string, payload any) (Data, error) {
	if !c.Configured() {
		return nil, ErrNotConfigured
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+path, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("va", c.VA)
	req.Header.Set("signature", Sign(c.VA, c.APIKey, body))
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var out struct {
		Data    Data   `json:"Data"`
		Message string `json:"Message"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		s := string(raw)
		if len(s) > 200 {
			s = s[:200]
		}
		return nil, fmt.Errorf("iPaymu %s returned invalid JSON: %s", path, s)
	}
	if res.StatusCode != http.StatusOK {
		msg := out.Message
		if msg == "" {
			msg = strconv.Itoa(res.StatusCode)
		}
		return nil, fmt.Errorf("iPaymu %s: %s", path, msg)
	}
	if out.Data == nil {
		out.Data = Data{}
	}
	return out.Data, nil
}

// CheckStatus menanyakan status transaksi ke iPaymu (sumber kebenaran
// untuk callback). Kode: 1 berhasil, 2 pending, 3 gagal.
func (c *Client) CheckStatus(ctx context.Context, transactionID string) (int, string, Data, error) {
	d, err := c.Call(ctx, "/payment/", map[string]any{
		"transactionId": transactionID,
		"product":       []string{"Payment Check"},
		"qty":           []int{1},
		"price":         []int{0},
	})
	if err != nil {
		return 0, "", nil, err
	}
	status, _ := strconv.Atoi(d.String("Status"))
	desc, ok := d["StatusDesc"].(string)
	if !ok {
		desc = "Unknown"
	}
	return status, desc, d, nil
}

// MapStatus mengubah kode status iPaymu menjadi payment_status transaksi.
func MapStatus(verified int, fallback string) string {
	switch verified {
	case 1:
		return "settlement"
	case 2:
		return "pending"
	case 3:
		return "failed"
	}
	switch fallback {
	case "berhasil":
		return "settlement"
	case "gagal":
		return "failed"
	}
	return "pending"
}

var channels = []string{
	"bag", "bca", "bni", "bpd_bali", "bri", "bmi", "bsi", "mandiri", "permata",
	"cimb", "danamon", "qris", "gopay", "shopeepay", "dana", "ovo", "alfamart",
	"indomaret", "kredivo", "akulaku",
}

// Channel mengembalikan kode channel yang dikenal iPaymu, atau "".
func Channel(code string) string {
	if slices.Contains(channels, code) {
		return code
	}
	return ""
}

// Phone menormalkan nomor ke format 62xxx seperti formatPhone di Next.
func Phone(phone string) string {
	p := strings.TrimSpace(phone)
	switch {
	case p == "":
		return "6281234567890"
	case strings.HasPrefix(p, "0"):
		return "62" + p[1:]
	case strings.HasPrefix(p, "62"):
		return p
	case strings.HasPrefix(p, "+"):
		return p[1:]
	}
	return "62" + p
}

// ParseExpiry membaca waktu "2026-12-20 10:00:00" dari iPaymu. iPaymu
// memakai WIB; hasilnya dalam UTC.
func ParseExpiry(v string, loc *time.Location) *time.Time {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		u := t.UTC()
		return &u
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(layout, v, loc); err == nil {
			u := t.UTC()
			return &u
		}
	}
	return nil
}
