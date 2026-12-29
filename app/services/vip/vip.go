// Package vip adalah klien API VIP Reseller (vip-reseller.co.id), sama
// dengan lib/vipreseller.ts di arvemart-nextjs. Semua endpoint memakai POST
// form dengan parameter key (API KEY) dan sign = md5(API ID + API KEY).
package vip

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultBaseURL dipakai jika VIP_RESELLER_BASE_URL kosong.
const DefaultBaseURL = "https://vip-reseller.co.id/api"

// Client memanggil API VIP Reseller.
type Client struct {
	APIID   string
	APIKey  string
	Sign    string
	BaseURL string
	HTTP    *http.Client
}

var warnOnce sync.Once

// VIP memeriksa IP pengirim terhadap whitelist. Server yang punya IPv6
// memakainya lebih dulu, lalu ditolak "IP ... is not permitted", jadi koneksi
// ke VIP hanya lewat IPv4. Proxy, TLS dan batas waktu tetap bawaan Go. Satu
// transport dipakai bersama supaya koneksi tidak dibuka ulang tiap klien.
var transport = ipv4Transport()

// Transport hanya lewat IPv4, untuk penyedia lain yang juga memakai whitelist.
func Transport() *http.Transport { return transport }

func ipv4Transport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	d := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	t.DialContext = func(ctx context.Context, _, addr string) (net.Conn, error) {
		return d.DialContext(ctx, "tcp4", addr)
	}
	return t
}

// FromEnv membuat klien dari VIP_RESELLER_API_ID, VIP_RESELLER_API_KEY,
// VIP_RESELLER_SIGN (opsional) dan VIP_RESELLER_BASE_URL.
func FromEnv() *Client {
	id := strings.TrimSpace(os.Getenv("VIP_RESELLER_API_ID"))
	key := strings.TrimSpace(os.Getenv("VIP_RESELLER_API_KEY"))
	sign := strings.TrimSpace(os.Getenv("VIP_RESELLER_SIGN"))
	if sign == "" && id != "" && key != "" {
		sign = MD5(id + key)
	}
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("VIP_RESELLER_BASE_URL")), "/")
	if base == "" {
		base = DefaultBaseURL
	}
	warnOnce.Do(func() { warnCredentials(id, key, sign) })
	return &Client{APIID: id, APIKey: key, Sign: sign, BaseURL: base, HTTP: &http.Client{Timeout: 60 * time.Second, Transport: transport}}
}

// Salah isi di sini membuat VIP menjawab "API Key not registered.", sama
// persis dengan key yang belum terdaftar, jadi diberi peringatan sekali.
func warnCredentials(id, key, sign string) {
	switch {
	case id != "" && key != "" && id == key:
		slog.Warn("[VIP] API ID dan API KEY identik; parameter key harus berisi API KEY, bukan API ID")
	case id != "" && key != "" && len(key) < 20:
		slog.Warn("[VIP] API KEY terlalu pendek; pastikan API ID dan API KEY tidak tertukar", "panjang_key", len(key))
	case (id != "" || key != "") && sign == "":
		slog.Warn("[VIP] signature kosong karena API ID atau API KEY kosong")
	}
}

// MD5 mengembalikan hash md5 heksadesimal.
func MD5(s string) string {
	h := md5.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

// Configured memberi tahu apakah kredensial sudah diisi.
func (c *Client) Configured() bool { return c.APIID != "" && c.APIKey != "" && c.Sign != "" }

// Response adalah jawaban umum VIP: {result, data, message}.
type Response struct {
	Result  bool            `json:"result"`
	Data    json.RawMessage `json:"data"`
	Message string          `json:"message"`
	Raw     []byte          `json:"-"`
}

// OrderData adalah isi data jawaban order dan callback.
type OrderData struct {
	TrxID   string `json:"trxid"`
	Data    string `json:"data"`
	Code    string `json:"code"`
	Service string `json:"service"`
	Status  string `json:"status"`
	Note    string `json:"note"`
	Zone    string `json:"zone"`
	Count   *int64 `json:"count"`
	Remain  *int64 `json:"remain"`
}

// Order membaca data jawaban sebagai OrderData. Untuk jawaban status yang
// berupa daftar, elemen pertama dipakai.
func (r Response) Order() OrderData {
	var d OrderData
	raw := r.Data
	if len(raw) > 0 && raw[0] == '[' {
		var list []json.RawMessage
		if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
			raw = list[0]
		}
	}
	_ = json.Unmarshal(raw, &d)
	var loose map[string]any
	if json.Unmarshal(raw, &loose) == nil {
		d.TrxID = Str(loose["trxid"])
		d.Data = Str(loose["data"])
		d.Note = Str(loose["note"])
		d.Count = intPtr(loose["count"])
		d.Remain = intPtr(loose["remain"])
	}
	return d
}

// Str mengubah nilai JSON (teks atau angka) menjadi teks.
func Str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

func intPtr(v any) *int64 {
	switch x := v.(type) {
	case float64:
		n := int64(x)
		return &n
	case string:
		if n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64); err == nil {
			return &n
		}
	}
	return nil
}

// Post mengirim form ke endpoint (misalnya "/prepaid") dengan key dan sign.
// Jawaban JSON dengan result=false tidak dianggap error; cek Result.
func (c *Client) Post(ctx context.Context, endpoint string, form map[string]string) (Response, error) {
	v := url.Values{}
	v.Set("key", c.APIKey)
	v.Set("sign", c.Sign)
	for k, val := range form {
		v.Set(k, val)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+endpoint, strings.NewReader(v.Encode()))
	if err != nil {
		return Response{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return Response{}, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return Response{}, err
	}
	var out Response
	if err := json.Unmarshal(raw, &out); err != nil {
		return Response{}, fmt.Errorf("jawaban VIP-Reseller bukan JSON: %s", cut(string(raw), 300))
	}
	out.Raw = raw
	if res.StatusCode >= 300 && !out.Result {
		if out.Message == "" {
			out.Message = fmt.Sprintf("VIP-Reseller menjawab status %d", res.StatusCode)
		}
		return out, errors.New(out.Message)
	}
	return out, nil
}

// NotSent memberi tahu apakah permintaan pasti belum sampai ke VIP: koneksi
// belum terbentuk (server mati, alamat tidak ditemukan). Untuk galat lain,
// seperti batas waktu habis atau jawaban yang terputus, VIP mungkin sudah
// menerima pesanan, jadi jangan dikirim ulang tanpa dicek.
func NotSent(err error) bool {
	var dns *net.DNSError
	var op *net.OpError
	return errors.As(err, &dns) || errors.As(err, &op) && op.Op == "dial"
}

func cut(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// list memanggil endpoint katalog dan mengembalikan daftar item mentah.
func (c *Client) list(ctx context.Context, endpoint string, form map[string]string) ([]map[string]any, error) {
	res, err := c.Post(ctx, endpoint, form)
	if err != nil {
		return nil, err
	}
	if !res.Result {
		if res.Message == "" {
			res.Message = "VIP-Reseller API error"
		}
		return nil, errors.New(res.Message)
	}
	var items []map[string]any
	if len(res.Data) > 0 && string(res.Data) != "null" {
		if err := json.Unmarshal(res.Data, &items); err != nil {
			return nil, fmt.Errorf("data katalog VIP tidak terbaca: %w", err)
		}
	}
	return items, nil
}

// Services mengambil katalog prabayar.
func (c *Client) Services(ctx context.Context) ([]map[string]any, error) {
	return c.list(ctx, "/prepaid", map[string]string{"type": "services"})
}

// PostpaidServices mengambil katalog pascabayar.
func (c *Client) PostpaidServices(ctx context.Context) ([]map[string]any, error) {
	return c.list(ctx, "/postpaid", map[string]string{"type": "services"})
}

// GameFeatureServices mengambil katalog Game & Streaming.
func (c *Client) GameFeatureServices(ctx context.Context) ([]map[string]any, error) {
	return c.list(ctx, "/game-feature", map[string]string{"type": "services"})
}

// SocialMediaServices mengambil katalog Sosmed (type tunggal "service").
func (c *Client) SocialMediaServices(ctx context.Context) ([]map[string]any, error) {
	return c.list(ctx, "/social-media", map[string]string{"type": "service"})
}

// Order mengirim pesanan sesuai jenis produk: socialmedia butuh quantity,
// gamefeature boleh zone, postpaid memakai pay-pasca, lainnya prepaid.
func (c *Client) Order(ctx context.Context, productType, sku, customerNo, zone string, quantity int) (Response, error) {
	switch strings.ToLower(productType) {
	case "socialmedia":
		if quantity < 1 {
			quantity = 1
		}
		// Dokumentasi VIP meminta "data" untuk Sosmed; "data_no" (dipakai
		// aplikasi lama) tetap dikirim karena belum dipastikan mana yang dibaca VIP.
		return c.Post(ctx, "/social-media", map[string]string{"type": "order", "service": sku, "data": customerNo, "data_no": customerNo, "quantity": strconv.Itoa(quantity)})
	case "gamefeature":
		f := map[string]string{"type": "order", "service": sku, "data_no": customerNo}
		if zone != "" {
			f["data_zone"] = zone
		}
		return c.Post(ctx, "/game-feature", f)
	case "postpaid":
		return c.Post(ctx, "/postpaid", map[string]string{"type": "pay-pasca", "service": sku, "data_no": customerNo})
	}
	return c.Post(ctx, "/prepaid", map[string]string{"type": "order", "service": sku, "data_no": customerNo})
}

// Status mengecek status pesanan di endpoint yang sesuai jenis produk.
func (c *Client) Status(ctx context.Context, productType, trxID string) (Response, error) {
	endpoint := "/prepaid"
	switch strings.ToLower(productType) {
	case "socialmedia":
		endpoint = "/social-media"
	case "gamefeature":
		endpoint = "/game-feature"
	case "postpaid":
		endpoint = "/postpaid"
	}
	return c.Post(ctx, endpoint, map[string]string{"type": "status", "trxid": trxID})
}

// Nickname mengecek nama akun game (type=get-nickname). zone hanya diisi untuk
// game yang memintanya.
func (c *Client) Nickname(ctx context.Context, code, target, zone string) (Response, error) {
	f := map[string]string{"type": "get-nickname", "code": code, "target": target}
	if zone != "" {
		f["additional_target"] = zone
	}
	return c.Post(ctx, "/game-feature", f)
}

// InquiryPostpaid mengecek tagihan pascabayar (inq-pasca).
func (c *Client) InquiryPostpaid(ctx context.Context, sku, customerNo string) (Response, error) {
	return c.Post(ctx, "/postpaid", map[string]string{"type": "inq-pasca", "service": sku, "data_no": customerNo})
}

// Profile mengambil saldo akun. Endpoint /profile dipakai dulu; akun lama
// yang belum punya endpoint itu memakai type=deposit di /prepaid.
func (c *Client) Profile(ctx context.Context) (map[string]any, error) {
	res, err := c.Post(ctx, "/profile", nil)
	if err == nil && res.Result {
		return object(res.Data), nil
	}
	if err == nil {
		err = errors.New(orDefault(res.Message, "VIP-Reseller API error"))
	}
	legacy, lerr := c.Post(ctx, "/prepaid", map[string]string{"type": "deposit"})
	if lerr == nil && legacy.Result {
		return object(legacy.Data), nil
	}
	return nil, err
}

func object(raw json.RawMessage) map[string]any {
	m := map[string]any{}
	_ = json.Unmarshal(raw, &m)
	return m
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
