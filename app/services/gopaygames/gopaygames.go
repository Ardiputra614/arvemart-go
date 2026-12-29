// Package gopaygames mengecek nama akun game lewat situs GoPay Games
// (gopay.co.id/games). Ini bukan API resmi untuk toko lain: bisa berubah atau
// ditutup kapan saja, jadi pemakaiannya dibuat hemat (hasil disimpan sehari,
// dibatasi per menit, dan berhenti sejenak bila ditolak) dan pemanggil harus
// punya cadangan. Tanpa proxy dan tanpa menyamar sebagai browser.
package gopaygames

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultBaseURL dipakai bila GOPAY_GAMES_URL kosong.
	DefaultBaseURL = "https://gopay.co.id"
	accountPath    = "/games/v1/order/user-account"

	timeout     = 4 * time.Second
	simpanLama  = 24 * time.Hour
	simpanMaks  = 5000
	perMenit    = 30
	jedaDitolak = 10 * time.Minute // sesudah 429 atau 403
	jedaEror    = 5 * time.Minute  // sesudah tigaKali gagal berturut-turut
	tigaKali    = 3
)

var (
	// ErrNotFound: GoPay Games tidak mengenali akunnya.
	ErrNotFound = errors.New("akun tidak ditemukan")
	// ErrPaused: sedang tidak dipanggil (dimatikan, dijeda atau kena batas).
	ErrPaused = errors.New("GoPay Games sedang tidak dipakai")
)

// Account adalah jawaban cek akun.
type Account struct{ Name, Country string }

// Checker menyimpan hasil dan keadaan pemakaian; satu untuk seluruh aplikasi.
type Checker struct {
	Now  func() time.Time
	HTTP *http.Client

	mu     sync.Mutex
	hasil  map[string]simpanan
	kirim  []time.Time // permintaan dalam satu menit terakhir
	gagal  int         // gagal berturut-turut
	jedaTo time.Time
}

type simpanan struct {
	akun   Account
	sampai time.Time
}

// New membuat Checker dengan batas waktu pendek.
func New() *Checker { return &Checker{Now: time.Now, HTTP: &http.Client{Timeout: timeout}} }

// Check menanyakan nama akun. code adalah kode game di GoPay Games, zone
// kosong untuk game tanpa zona. Dimatikan dengan GOPAY_GAMES=off.
func (c *Checker) Check(ctx context.Context, code, userID, zone string) (Account, error) {
	if strings.EqualFold(os.Getenv("GOPAY_GAMES"), "off") {
		return Account{}, ErrPaused
	}
	key := code + "\x00" + userID + "\x00" + zone
	now := c.Now()
	c.mu.Lock()
	if s, ok := c.hasil[key]; ok && now.Before(s.sampai) {
		c.mu.Unlock()
		return s.akun, nil
	}
	for len(c.kirim) > 0 && now.Sub(c.kirim[0]) >= time.Minute {
		c.kirim = c.kirim[1:]
	}
	if now.Before(c.jedaTo) || len(c.kirim) >= perMenit {
		c.mu.Unlock()
		return Account{}, ErrPaused
	}
	c.kirim = append(c.kirim, now)
	c.mu.Unlock()

	akun, status, err := c.ask(ctx, code, userID, zone)
	// Pembeli yang pergi di tengah jalan bukan kesalahan GoPay.
	if ctx.Err() != nil {
		return Account{}, ctx.Err()
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case status == http.StatusTooManyRequests || status == http.StatusForbidden:
		c.jedaTo = c.Now().Add(jedaDitolak)
	case err != nil && !errors.Is(err, ErrNotFound):
		if c.gagal++; c.gagal >= tigaKali {
			c.gagal, c.jedaTo = 0, c.Now().Add(jedaEror)
		}
	default:
		c.gagal = 0
	}
	if err == nil {
		if c.hasil == nil || len(c.hasil) >= simpanMaks {
			c.hasil = map[string]simpanan{}
		}
		c.hasil[key] = simpanan{akun, c.Now().Add(simpanLama)}
	}
	return akun, err
}

func (c *Checker) ask(ctx context.Context, code, userID, zone string) (Account, int, error) {
	base := strings.TrimRight(os.Getenv("GOPAY_GAMES_URL"), "/")
	if base == "" {
		base = DefaultBaseURL
	}
	data := map[string]string{"userId": userID}
	if zone != "" {
		data["zoneId"] = zone
	}
	body, _ := json.Marshal(map[string]any{"code": code, "data": data})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+accountPath, bytes.NewReader(body))
	if err != nil {
		return Account{}, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return Account{}, 0, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		return Account{}, res.StatusCode, err
	}
	var out struct {
		Message string `json:"message"`
		Data    struct {
			Username string `json:"username"`
			Country  string `json:"countryOrigin"`
		} `json:"data"`
	}
	jsonErr := json.Unmarshal(raw, &out)
	switch {
	case res.StatusCode == http.StatusNotFound && jsonErr == nil && strings.Contains(out.Message, "User Account"):
		return Account{}, res.StatusCode, ErrNotFound
	case res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated, jsonErr != nil:
		return Account{}, res.StatusCode, fmt.Errorf("GoPay Games HTTP %d: %.150s", res.StatusCode, raw)
	}
	// Nama dikirim dalam bentuk URL ("Nama+Akun").
	name := out.Data.Username
	if v, err := url.QueryUnescape(name); err == nil {
		name = v
	}
	if name = strings.TrimSpace(name); name == "" || name == userID {
		return Account{}, res.StatusCode, ErrNotFound
	}
	return Account{Name: name, Country: strings.ToUpper(out.Data.Country)}, res.StatusCode, nil
}
