package laporan

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Ardiputra614/arves-go/config"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/middleware"
	"github.com/Ardiputra614/arves-go/router"
	"github.com/Ardiputra614/arves-go/web"
)

// Variabel lingkungan:
//
//	ARVE_AGENT_READ_TOKEN    token baca-saja untuk GET /api/agent/v1/reports/* (kosong = mati)
//	ARVE_AGENT_REPORT_URL    alamat penerima laporan agent, .../api/v1/reports/ingest (kosong = tidak kirim)
//	ARVE_AGENT_REPORT_TOKEN  token arvr_... dari `arve laporan add arvemart "ARVEMART"`
const (
	EnvTokenBaca  = "ARVE_AGENT_READ_TOKEN"
	EnvURLKirim   = "ARVE_AGENT_REPORT_URL"
	EnvTokenKirim = "ARVE_AGENT_REPORT_TOKEN"
)

// MaksHari adalah rentang laporan terpanjang (sesuai kontrak agent).
const MaksHari = 366

// Daftarkan memasang rute baca-saja, jadwal kiriman harian dan perintah
// `go run . arve:laporan [--tanggal=YYYY-MM-DD]`.
func Daftarkan(app *foundation.App) {
	app.Router.Group("", func(g *router.Router) {
		g.Use(middleware.RateLimit(60, time.Minute, nil))
		g.Get("/api/agent/v1/reports/{laporan}", Handler(app.DB)).Name("api.agent.reports")
	})
	if app.Schedule != nil {
		app.Schedule.Call("arve-agent:laporan", func(ctx context.Context) error {
			return KirimHarian(ctx, app.DB, time.Now())
		}).Cron("*/30 * * * *").OnOneServer()
	}
	app.Command("arve:laporan", func(a *foundation.App, args []string) error {
		c := ConfigDariEnv()
		if !c.Aktif() {
			fmt.Println("ARVE_AGENT_REPORT_URL atau ARVE_AGENT_REPORT_TOKEN kosong: tidak ada yang dikirim")
			return nil
		}
		hari := time.Now().In(WIB).AddDate(0, 0, -1)
		for _, arg := range args {
			if v, ok := strings.CutPrefix(arg, "--tanggal="); ok {
				t, err := time.ParseInLocation(time.DateOnly, v, WIB)
				if err != nil {
					return fmt.Errorf("format --tanggal harus YYYY-MM-DD")
				}
				hari = t
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := KirimSatuHari(ctx, a.DB, c, hari); err != nil {
			return err
		}
		fmt.Println("laporan", hari.Format(time.DateOnly), "terkirim")
		return nil
	})
}

// ---- Arah tarik: GET /api/agent/v1/reports/{laporan} ----

func galat(c *web.Context, status int, pesan string) error {
	return c.JSON(status, web.Map{"error": pesan})
}

// tokenSama membandingkan token tanpa membocorkan panjang/isi lewat waktu.
func tokenSama(dikirim, benar string) bool {
	a := sha256.Sum256([]byte(dikirim))
	b := sha256.Sum256([]byte(benar))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

// Handler melayani laporan baca-saja. Kontrak: Authorization: Bearer <token>,
// ?start=YYYY-MM-DD&end=YYYY-MM-DD (bawaan 7 hari terakhir, maks 366 hari).
// 401 token salah, 404 laporan tidak ada atau fitur mati, 422 parameter salah.
func Handler(db *database.DB) web.Handler {
	return func(c *web.Context) error {
		benar := strings.TrimSpace(config.Env(EnvTokenBaca, ""))
		if benar == "" {
			return galat(c, 404, "laporan untuk ARVE Agent tidak aktif")
		}
		h := strings.TrimSpace(c.Header("Authorization"))
		ok := len(h) > 7 && strings.EqualFold(h[:7], "bearer ")
		if !ok || !tokenSama(strings.TrimSpace(h[7:]), benar) {
			c.SetHeader("WWW-Authenticate", `Bearer realm="arvemart-agent"`)
			return galat(c, 401, "token salah")
		}
		jenis := c.Param("laporan")
		buat, ada := laporanTarik[jenis]
		if !ada {
			return galat(c, 404, "laporan belum ada: "+jenis)
		}
		start, end, err := rentangQuery(c.Query("start"), c.Query("end"), time.Now())
		if err != nil {
			return galat(c, 422, err.Error())
		}
		ctx := c.Context()
		r, err := Hitung(ctx, db, start, end)
		if err != nil {
			return err
		}
		isi, err := buat(ctx, db, r)
		if err != nil {
			return err
		}
		isi["source"] = "arvemart"
		isi["report"] = jenis
		isi["start"] = r.Start
		isi["end"] = r.End
		isi["currency"] = "IDR"
		isi["timezone"] = "Asia/Jakarta"
		c.SetHeader("Cache-Control", "no-store")
		return c.JSON(200, isi)
	}
}

// rentangQuery membaca start dan end (WIB). Kosong: 7 hari terakhir.
func rentangQuery(s, e string, now time.Time) (time.Time, time.Time, error) {
	today := now.In(WIB)
	end := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, WIB)
	if e != "" {
		t, err := time.ParseInLocation(time.DateOnly, e, WIB)
		if err != nil {
			return time.Time{}, time.Time{}, errors.New("end harus YYYY-MM-DD")
		}
		end = t
	}
	start := end.AddDate(0, 0, -6)
	if s != "" {
		t, err := time.ParseInLocation(time.DateOnly, s, WIB)
		if err != nil {
			return time.Time{}, time.Time{}, errors.New("start harus YYYY-MM-DD")
		}
		start = t
	}
	if start.After(end) {
		return time.Time{}, time.Time{}, errors.New("start tidak boleh setelah end")
	}
	if end.Sub(start) > (MaksHari-1)*24*time.Hour+time.Hour {
		return time.Time{}, time.Time{}, fmt.Errorf("rentang maksimal %d hari", MaksHari)
	}
	return start, end, nil
}

type pembuat func(ctx context.Context, db *database.DB, r *Ringkasan) (map[string]any, error)

// laporanTarik: sales, transactions, products, revenue (kontrak agent) dan
// tambahan status (alasan gagal) serta balance (saldo provider).
var laporanTarik = map[string]pembuat{
	"sales": func(_ context.Context, _ *database.DB, r *Ringkasan) (map[string]any, error) {
		rows := []map[string]any{}
		a, _ := time.ParseInLocation(time.DateOnly, r.Start, WIB)
		b, _ := time.ParseInLocation(time.DateOnly, r.End, WIB)
		for d := a; !d.After(b); d = d.AddDate(0, 0, 1) {
			k := d.Format(time.DateOnly)
			v := r.Harian[k]
			if v == nil {
				v = &Baris{}
			}
			rows = append(rows, map[string]any{"date": k, "orders": v.Orders, "gross": v.Gross, "net": v.Net, "profit": v.Profit})
		}
		return map[string]any{"rows": rows, "total": map[string]any{
			"orders": r.Success, "gross": r.Gross, "net": r.Net, "profit": r.Profit}}, nil
	},
	"transactions": func(_ context.Context, _ *database.DB, r *Ringkasan) (map[string]any, error) {
		return map[string]any{
			"orders": r.Orders, "paid": r.Paid, "pending": r.Pending, "cancelled": r.Cancelled,
			"success": r.Success, "processing": r.Processing, "failed": r.Failed,
			"avg_order_value": r.RataRata(),
		}, nil
	},
	"products": func(_ context.Context, _ *database.DB, r *Ringkasan) (map[string]any, error) {
		return map[string]any{"rows": r.ProdukTerlaris(100), "categories": Urut(r.Kategori)}, nil
	},
	"revenue": func(ctx context.Context, db *database.DB, r *Ringkasan) (map[string]any, error) {
		a, _ := time.ParseInLocation(time.DateOnly, r.Start, WIB)
		b, _ := time.ParseInLocation(time.DateOnly, r.End, WIB)
		hari := int(b.Sub(a).Hours()/24+0.5) + 1
		lalu, err := Hitung(ctx, db, a.AddDate(0, 0, -hari), a.AddDate(0, 0, -1))
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"gross": r.Gross, "discount": r.Discount, "fees": r.Fees, "net": r.Net, "profit": r.Profit,
			"orders": r.Success, "payment_methods": Urut(r.Metode),
			"previous_period": map[string]any{"start": lalu.Start, "end": lalu.End, "orders": lalu.Success,
				"gross": lalu.Gross, "discount": lalu.Discount, "fees": lalu.Fees, "net": lalu.Net, "profit": lalu.Profit},
		}, nil
	},
	"status": func(_ context.Context, _ *database.DB, r *Ringkasan) (map[string]any, error) {
		return map[string]any{"payment_status": r.StatusBayar, "provider_status": r.StatusProvider,
			"failed": r.Failed, "failed_reasons": r.AlasanGagal(20)}, nil
	},
	"balance": func(ctx context.Context, db *database.DB, _ *Ringkasan) (map[string]any, error) {
		s, err := SaldoProvider(ctx, db)
		if err != nil {
			return nil, err
		}
		return map[string]any{"saldo": s.Saldo, "saldo_vip": s.SaldoVip, "saldo_aidipay": s.AidiPay, "updated_at": s.UpdatedAt}, nil
	},
}

// ---- Arah dorong: kiriman harian ke penerima laporan agent ----

// Config adalah alamat dan token penerima laporan.
type Config struct {
	URL   string
	Token string
}

// ConfigDariEnv membaca ARVE_AGENT_REPORT_URL dan ARVE_AGENT_REPORT_TOKEN.
func ConfigDariEnv() Config {
	return Config{URL: strings.TrimSpace(config.Env(EnvURLKirim, "")), Token: strings.TrimSpace(config.Env(EnvTokenKirim, ""))}
}

// Aktif bila alamat dan token diisi.
func (c Config) Aktif() bool { return c.URL != "" && c.Token != "" }

// Valid: wajib https, kecuali ke mesin sendiri (localhost/127.0.0.1/::1).
func (c Config) Valid() error {
	u, err := url.Parse(c.URL)
	if err != nil || u.Host == "" {
		return errors.New("ARVE_AGENT_REPORT_URL tidak valid")
	}
	if u.Scheme == "https" {
		return nil
	}
	h := u.Hostname()
	if u.Scheme == "http" && (h == "localhost" || net.ParseIP(h) != nil && net.ParseIP(h).IsLoopback()) {
		return nil
	}
	return errors.New("ARVE_AGENT_REPORT_URL harus https (http hanya untuk localhost)")
}

// Muatan menyusun kiriman daily_summary untuk satu tanggal WIB.
func Muatan(ctx context.Context, db *database.DB, hari time.Time) (map[string]any, error) {
	r, err := Hitung(ctx, db, hari, hari)
	if err != nil {
		return nil, err
	}
	saldo, err := SaldoProvider(ctx, db)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"kind":         "daily_summary",
		"period":       map[string]string{"start": r.Start, "end": r.End},
		"schema":       1,
		"currency":     "IDR",
		"timezone":     "Asia/Jakarta",
		"generated_at": time.Now().In(WIB).Format(time.RFC3339),
		"data": map[string]any{
			"orders": r.Orders, "paid": r.Paid, "pending": r.Pending, "cancelled": r.Cancelled,
			"success": r.Success, "processing": r.Processing, "failed": r.Failed,
			"gross": r.Gross, "discount": r.Discount, "fees": r.Fees, "net": r.Net, "profit": r.Profit,
			"avg_order_value": r.RataRata(),
			"payment_methods": Urut(r.Metode),
			"categories":      Urut(r.Kategori),
			"top_products":    r.ProdukTerlaris(10),
			"failed_reasons":  r.AlasanGagal(10),
			"balance":         map[string]int64{"saldo": saldo.Saldo, "saldo_vip": saldo.SaldoVip, "saldo_aidipay": saldo.AidiPay},
		},
	}, nil
}

var klienAgent = &http.Client{Timeout: 20 * time.Second}

// Kirim mengirim satu laporan dengan Bearer token dan tanda tangan HMAC
// (X-Arve-Timestamp, X-Arve-Signature: sha256=HMAC(token, ts + "." + badan)).
func Kirim(ctx context.Context, c Config, muatan map[string]any) error {
	body, err := json.Marshal(muatan)
	if err != nil {
		return err
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(c.Token))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("X-Arve-Timestamp", ts)
	req.Header.Set("X-Arve-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	res, err := klienAgent.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("ARVE Agent menjawab %d: %s", res.StatusCode, strings.TrimSpace(string(msg)))
	}
	return nil
}

// KirimSatuHari menyusun dan mengirim laporan satu tanggal.
func KirimSatuHari(ctx context.Context, db *database.DB, c Config, hari time.Time) error {
	if err := c.Valid(); err != nil {
		return err
	}
	m, err := Muatan(ctx, db, hari)
	if err != nil {
		return err
	}
	return Kirim(ctx, c, m)
}

var terkirim struct {
	sync.Mutex
	tanggal string
}

// KirimHarian mengirim laporan kemarin dan lusa (WIB), sekali sehari.
// Dipanggil jadwal tiap 30 menit; bila gagal dicoba lagi di putaran
// berikutnya. Penerima menimpa laporan bertanggal sama, jadi kiriman ulang
// aman (data lusa ikut dikirim karena pembayaran/refund bisa terlambat).
// Tanpa ARVE_AGENT_REPORT_URL/TOKEN tidak melakukan apa-apa.
func KirimHarian(ctx context.Context, db *database.DB, now time.Time) error {
	c := ConfigDariEnv()
	if !c.Aktif() {
		return nil
	}
	if err := c.Valid(); err != nil {
		return err
	}
	kemarin := now.In(WIB).AddDate(0, 0, -1)
	kunci := kemarin.Format(time.DateOnly)
	terkirim.Lock()
	defer terkirim.Unlock()
	if terkirim.tanggal == kunci {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	for _, hari := range []time.Time{kemarin.AddDate(0, 0, -1), kemarin} {
		if err := KirimSatuHari(ctx, db, c, hari); err != nil {
			return err
		}
	}
	terkirim.tanggal = kunci
	return nil
}

// LupakanKiriman mengosongkan catatan kiriman (untuk tes).
func LupakanKiriman() {
	terkirim.Lock()
	terkirim.tanggal = ""
	terkirim.Unlock()
}
