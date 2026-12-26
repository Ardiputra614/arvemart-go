// Package digiflazz mengecek nama pelanggan PLN prabayar ke Digiflazz
// (POST /inquiry-pln). Hanya dipakai untuk cek nama; produk dan pesanan tetap
// lewat VIP Reseller, yang tidak punya cek nama PLN prabayar.
package digiflazz

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"arvemart-go/app/services/vip"
)

const defaultBaseURL = "https://api.digiflazz.com/v1"

// Client memanggil API Digiflazz.
type Client struct {
	Username, APIKey, BaseURL string
	HTTP                      *http.Client
}

// FromEnv membaca DIGIFLAZZ_USERNAME, DIGIFLAZZ_API_KEY dan
// DIGIFLAZZ_BASE_URL. Koneksi hanya lewat IPv4, supaya cukup satu alamat yang
// didaftarkan di whitelist IP.
func FromEnv() *Client {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("DIGIFLAZZ_BASE_URL")), "/")
	if base == "" {
		base = defaultBaseURL
	}
	return &Client{Username: strings.TrimSpace(os.Getenv("DIGIFLAZZ_USERNAME")), APIKey: strings.TrimSpace(os.Getenv("DIGIFLAZZ_API_KEY")),
		BaseURL: base, HTTP: &http.Client{Timeout: 30 * time.Second, Transport: vip.Transport()}}
}

// Configured memberi tahu apakah kredensial sudah diisi.
func (c *Client) Configured() bool { return c.Username != "" && c.APIKey != "" }

// Pelanggan adalah data pelanggan PLN.
type Pelanggan struct {
	Name, CustomerNo, MeterNo, SubscriberID, SegmentPower string
}

// Rejected: Digiflazz menjawab tetapi menolak (nomor salah, IP belum
// didaftarkan, dan sebagainya). Pesannya dari Digiflazz.
type Rejected struct{ Message string }

func (e *Rejected) Error() string { return "digiflazz: " + e.Message }

// CekPLN mengecek nama pelanggan dari nomor meter atau ID pelanggan.
func (c *Client) CekPLN(ctx context.Context, customerNo string) (Pelanggan, error) {
	sum := md5.Sum([]byte(c.Username + c.APIKey + customerNo))
	body, err := json.Marshal(map[string]string{"username": c.Username, "customer_no": customerNo, "sign": hex.EncodeToString(sum[:])})
	if err != nil {
		return Pelanggan{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/inquiry-pln", bytes.NewReader(body))
	if err != nil {
		return Pelanggan{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return Pelanggan{}, err
	}
	defer res.Body.Close()
	var out struct {
		Data map[string]any `json:"data"`
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return Pelanggan{}, err
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Data == nil {
		return Pelanggan{}, fmt.Errorf("digiflazz: jawaban tidak dikenali (status %d)", res.StatusCode)
	}
	str := func(k string) string {
		if v, ok := out.Data[k]; ok && v != nil {
			return strings.TrimSpace(fmt.Sprint(v))
		}
		return ""
	}
	p := Pelanggan{Name: str("name"), CustomerNo: str("customer_no"), MeterNo: str("meter_no"),
		SubscriberID: str("subscriber_id"), SegmentPower: str("segment_power")}
	if p.Name == "" || str("status") != "Sukses" && str("rc") != "00" {
		return Pelanggan{}, &Rejected{Message: str("message")}
	}
	return p, nil
}
