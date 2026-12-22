package wa

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Fungsi di bawah dipakai halaman admin WhatsApp untuk mengelola
// wa-gateway: status koneksi, QR, pairing code, logout, kirim tes dan
// daftar pesan. API-nya: GET /api/status, GET /api/qr, POST
// /api/pairing-code, POST /api/logout, POST/GET /api/messages.

// ErrNotConfigured berarti WA_GATEWAY_URL atau WA_GATEWAY_KEY kosong.
var ErrNotConfigured = errors.New("WA_GATEWAY_URL atau WA_GATEWAY_KEY belum diisi")

// ErrNoQR berarti QR belum ada atau nomor sudah tertaut (404 dari gateway).
var ErrNoQR = errors.New("QR belum tersedia atau nomor sudah tertaut")

// Configured memberi tahu apakah gateway sudah diatur.
func (c *Client) Configured() bool { return c != nil && c.URL != "" && c.Key != "" }

func (c *Client) call(ctx context.Context, method, path string, body any) (int, []byte, error) {
	if !c.Configured() {
		return 0, nil, ErrNotConfigured
	}
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.URL+path, r)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	return res.StatusCode, raw, err
}

// gatewayError membaca {"error": "..."} dari jawaban gateway.
func gatewayError(status int, raw []byte) error {
	var e struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(raw, &e)
	if e.Error == "" {
		e.Error = strings.TrimSpace(string(raw))
	}
	if len(e.Error) > 200 {
		e.Error = e.Error[:200]
	}
	return fmt.Errorf("wa-gateway menjawab %d: %s", status, e.Error)
}

func (c *Client) getJSON(ctx context.Context, method, path string, body, out any) error {
	status, raw, err := c.call(ctx, method, path, body)
	if err != nil {
		return err
	}
	if status >= 300 {
		return gatewayError(status, raw)
	}
	return json.Unmarshal(raw, out)
}

// GatewayStatus adalah isi GET /api/status.
type GatewayStatus struct {
	WhatsApp struct {
		State string `json:"state"`
		Me    *struct {
			ID    string `json:"id"`
			Phone string `json:"phone"`
			Name  string `json:"name"`
		} `json:"me"`
		HasQR       bool   `json:"hasQr"`
		PairingCode string `json:"pairingCode"`
	} `json:"whatsapp"`
	Queue struct {
		PausedReason  string         `json:"pausedReason"`
		RatePerMinute int            `json:"ratePerMinute"`
		RatePerDay    int            `json:"ratePerDay"`
		SentLast24h   int            `json:"sentLast24h"`
		Counts        map[string]int `json:"counts"`
	} `json:"queue"`
}

// Status membaca status koneksi WhatsApp dan antrean.
func (c *Client) Status(ctx context.Context) (GatewayStatus, error) {
	var s GatewayStatus
	err := c.getJSON(ctx, http.MethodGet, "/api/status", nil, &s)
	return s, err
}

// QR mengambil QR penautan sebagai PNG.
func (c *Client) QR(ctx context.Context) ([]byte, error) {
	status, raw, err := c.call(ctx, http.MethodGet, "/api/qr", nil)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return nil, ErrNoQR
	}
	if status >= 300 {
		return nil, gatewayError(status, raw)
	}
	return raw, nil
}

// PairingCode meminta kode penautan untuk nomor phone.
func (c *Client) PairingCode(ctx context.Context, phone string) (string, error) {
	var out struct {
		Code string `json:"code"`
	}
	err := c.getJSON(ctx, http.MethodPost, "/api/pairing-code", map[string]string{"phone": phone}, &out)
	return out.Code, err
}

// Logout memutus nomor yang tertaut; gateway lalu menyiapkan QR baru.
func (c *Client) Logout(ctx context.Context) error {
	var out map[string]any
	return c.getJSON(ctx, http.MethodPost, "/api/logout", map[string]string{}, &out)
}

// Message adalah satu pesan di antrean gateway.
type Message struct {
	ID        string `json:"id"`
	Ref       string `json:"ref"`
	To        string `json:"to"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	Attempts  int    `json:"attempts"`
	Error     string `json:"error"`
	CreatedAt string `json:"createdAt"`
	SentAt    string `json:"sentAt"`
	Content   struct {
		Text string `json:"text"`
	} `json:"content"`
}

// Queue memasukkan pesan teks ke antrean dan mengembalikan pesannya
// (dipakai tombol kirim tes; notifikasi toko memakai Send).
func (c *Client) Queue(ctx context.Context, to, text string) (Message, error) {
	var out struct {
		Message Message `json:"message"`
	}
	target := CleanPhone(to)
	if target == "" {
		return Message{}, errors.New("nomor tujuan tidak valid")
	}
	err := c.getJSON(ctx, http.MethodPost, "/api/messages", map[string]string{"to": target, "text": text}, &out)
	return out.Message, err
}

// Messages membaca pesan terbaru; status kosong berarti semua.
func (c *Client) Messages(ctx context.Context, status string, limit int) ([]Message, error) {
	q := url.Values{}
	q.Set("limit", strconv.Itoa(limit))
	if status != "" {
		q.Set("status", status)
	}
	var out struct {
		Messages []Message `json:"messages"`
	}
	err := c.getJSON(ctx, http.MethodGet, "/api/messages?"+q.Encode(), nil, &out)
	return out.Messages, err
}
