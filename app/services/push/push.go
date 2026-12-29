// Package push mengirim notifikasi ke aplikasi admin lewat Firebase Cloud
// Messaging. Berkas Firebase diunggah admin di /admin/notifikasi-hp.
package push

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/packages/fcm"
	"github.com/Ardiputra614/arves-go/secure"

	"arvemart-go/app/models"
	"arvemart-go/app/services/payment"
	"arvemart-go/app/services/toko"
)

// PackageName adalah applicationId aplikasi admin; google-services.json
// harus dibuat untuk nama paket ini.
const PackageName = "id.arve.arvemart_admin"

// AndroidChannel sama dengan kanal notifikasi yang dibuat aplikasi.
const AndroidChannel = "arvemart"

// minTopup: saldo naik minimal segini dianggap isi saldo, bukan
// pengembalian kecil.
const minTopup = 10000

// Jenis notifikasi yang bisa dimatikan per HP.
const (
	KindOrder  = "pesanan"
	KindFailed = "gagal"
	KindSaldo  = "saldo"
)

// Settings adalah satu baris pengaturan Firebase.
type Settings struct {
	database.Model
	ProjectID    string  `db:"project_id"`
	ClientConfig string  `db:"client_config"`
	Credentials  string  `db:"credentials"`
	SaldoMin     int64   `db:"saldo_min"`
	LastSaldo    float64 `db:"last_saldo"`
	LowSent      bool    `db:"low_sent"`
	// AidiPay: nil berarti saldonya belum pernah dilihat.
	LastSaldoAidiPay *float64  `db:"last_saldo_aidipay"`
	LowSentAidiPay   bool      `db:"low_sent_aidipay"`
	EnabledAt        time.Time `db:"enabled_at"`
}

// TableName tabel pengaturan.
func (Settings) TableName() string { return "push_settings" }

// Android mengembalikan konfigurasi klien untuk aplikasi.
func (s Settings) Android() (cfg fcm.Android) {
	_ = json.Unmarshal([]byte(s.ClientConfig), &cfg)
	return cfg
}

// Device adalah satu HP; terikat pada token API-nya, jadi ikut mati saat
// token dicabut.
type Device struct {
	database.Model
	UserID     int64  `db:"user_id"`
	APITokenID int64  `db:"api_token_id"`
	FCMToken   string `db:"fcm_token"`
	Pesanan    bool   `db:"pesanan"`
	Gagal      bool   `db:"gagal"`
	Saldo      bool   `db:"saldo"`
}

// TableName tabel HP.
func (Device) TableName() string { return "push_devices" }

func (d Device) wants(kind string) bool {
	switch kind {
	case KindOrder:
		return d.Pesanan
	case KindFailed:
		return d.Gagal
	case KindSaldo:
		return d.Saldo
	}
	return true
}

type sent struct {
	ID        int64     `db:"id"`
	EventKey  string    `db:"event_key"`
	CreatedAt time.Time `db:"created_at"`
}

func (sent) TableName() string { return "push_sent" }

// Service mengelola pengaturan, HP dan pengiriman.
type Service struct {
	DB   *database.DB
	Keys *secure.Keyring
	Log  *slog.Logger
}

// New membuat Service untuk app.
func New(app *foundation.App) *Service {
	return &Service{DB: app.DB, Keys: app.Keys, Log: app.Logger}
}

// Setup menjadwalkan pemeriksaan kejadian tiap menit.
func Setup(app *foundation.App) {
	app.Schedule.Call("push:kirim", New(app).Run).EveryMinute().OnOneServer()
}

func (s *Service) settingsQuery() *database.Query[Settings] { return database.For[Settings](s.DB) }
func (s *Service) devices() *database.Query[Device]         { return database.For[Device](s.DB) }

// Settings mengembalikan pengaturan; false bila Firebase belum diunggah.
func (s *Service) Settings(ctx context.Context) (Settings, bool, error) {
	row, err := s.settingsQuery().OrderBy("id").First(ctx)
	if database.IsNotFound(err) {
		return Settings{}, false, nil
	}
	return row, err == nil, err
}

var (
	clientMu sync.Mutex
	clients  = map[string]*fcm.Client{}
)

// client membuat klien FCM dari kredensial terenkripsi, dipakai ulang supaya
// token akses Google tidak diminta tiap menit.
func (s *Service) client(st Settings) (*fcm.Client, error) {
	clientMu.Lock()
	defer clientMu.Unlock()
	if c := clients[st.Credentials]; c != nil {
		return c, nil
	}
	raw, err := s.Keys.Decrypt(st.Credentials)
	if err != nil {
		return nil, errors.New("kredensial Firebase tidak bisa dibuka (APP_KEY berubah?), unggah ulang")
	}
	c, err := fcm.New(raw)
	if err != nil {
		return nil, err
	}
	clear(clients)
	clients[st.Credentials] = c
	return c, nil
}

// Save memeriksa kedua berkas Firebase, mencoba kuncinya ke Google, lalu
// menyimpannya. Kredensial disimpan terenkripsi dan tidak pernah
// ditampilkan lagi.
func (s *Service) Save(ctx context.Context, googleServices, credentials []byte, saldoMin int64, saldo float64) (Settings, error) {
	cfg, err := fcm.AndroidConfig(googleServices, PackageName)
	if err != nil {
		return Settings{}, fmt.Errorf("google-services.json tidak cocok: pastikan aplikasi Android di Firebase memakai nama paket %s", PackageName)
	}
	c, err := fcm.New(credentials)
	if err != nil {
		return Settings{}, errors.New("berkas service account tidak bisa dibaca; unduh lagi lewat Project settings, Service accounts, Generate new private key")
	}
	if c.ProjectID() != cfg.ProjectID {
		return Settings{}, errors.New("kedua berkas berasal dari project Firebase yang berbeda")
	}
	if err := c.Check(ctx); err != nil {
		s.Log.Warn("push: Google menolak service account", "error", err)
		return Settings{}, errors.New("Google menolak service account ini; buat kunci baru lalu unggah lagi")
	}
	sealed, err := s.Keys.Encrypt(credentials)
	if err != nil {
		return Settings{}, err
	}
	client, err := json.Marshal(cfg)
	if err != nil {
		return Settings{}, err
	}
	old, exists, err := s.Settings(ctx)
	if err != nil {
		return Settings{}, err
	}
	now := time.Now().UTC()
	row := Settings{ProjectID: cfg.ProjectID, ClientConfig: string(client), Credentials: sealed, SaldoMin: saldoMin,
		LastSaldo: saldo, LowSent: false, EnabledAt: now}
	if !exists {
		err = s.settingsQuery().Create(ctx, &row)
		return row, err
	}
	// Ganti project: token HP lama tidak berlaku lagi.
	if old.ProjectID != cfg.ProjectID {
		if _, err := s.devices().Where("id", ">", 0).Delete(ctx); err != nil {
			return Settings{}, err
		}
	}
	_, err = s.settingsQuery().Where("id", old.ID).Update(ctx, map[string]any{"project_id": row.ProjectID, "client_config": row.ClientConfig,
		"credentials": sealed, "saldo_min": saldoMin, "last_saldo": saldo, "low_sent": false, "enabled_at": now,
		"last_saldo_aidipay": nil, "low_sent_aidipay": false})
	row.ID = old.ID
	return row, err
}

// SetSaldoMin mengubah batas "saldo menipis" (0 = mati).
func (s *Service) SetSaldoMin(ctx context.Context, st Settings, min int64) error {
	_, err := s.settingsQuery().Where("id", st.ID).Update(ctx, map[string]any{"saldo_min": min, "low_sent": false, "low_sent_aidipay": false})
	return err
}

// Delete menghapus berkas Firebase dan semua HP terdaftar.
func (s *Service) Delete(ctx context.Context) error {
	if _, err := s.devices().Where("id", ">", 0).Delete(ctx); err != nil {
		return err
	}
	_, err := s.settingsQuery().Where("id", ">", 0).Delete(ctx)
	clientMu.Lock()
	clear(clients)
	clientMu.Unlock()
	return err
}

// Register menyimpan token FCM HP untuk token API yang sedang dipakai.
func (s *Service) Register(ctx context.Context, d Device) error {
	if len(d.FCMToken) < 20 || len(d.FCMToken) > 4096 || strings.ContainsAny(d.FCMToken, " \n\t") {
		return errors.New("token HP tidak valid")
	}
	// HP yang sama setelah login ulang: buang pendaftaran lama.
	if _, err := s.devices().Where("fcm_token", d.FCMToken).Delete(ctx); err != nil {
		return err
	}
	if _, err := s.devices().Where("api_token_id", d.APITokenID).Delete(ctx); err != nil {
		return err
	}
	return s.devices().Create(ctx, &d)
}

// Device mengembalikan pendaftaran milik token API.
func (s *Service) Device(ctx context.Context, apiTokenID int64) (Device, bool, error) {
	d, err := s.devices().Where("api_token_id", apiTokenID).First(ctx)
	if database.IsNotFound(err) {
		return Device{}, false, nil
	}
	return d, err == nil, err
}

// Forget menghapus pendaftaran HP (logout).
func (s *Service) Forget(ctx context.Context, apiTokenID int64) error {
	_, err := s.devices().Where("api_token_id", apiTokenID).Delete(ctx)
	return err
}

// live adalah HP yang tokennya masih berlaku dan pemiliknya masih
// superadmin aktif.
func (s *Service) live(ctx context.Context) ([]Device, error) {
	all, err := s.devices().Get(ctx)
	if err != nil {
		return nil, err
	}
	out := all[:0]
	for _, d := range all {
		t, err := database.For[auth.Token](s.DB).Where("id", d.APITokenID).Where("user_id", d.UserID).First(ctx)
		if database.IsNotFound(err) || (err == nil && t.ExpiresAt != nil && time.Now().After(*t.ExpiresAt)) {
			if err := s.Forget(ctx, d.APITokenID); err != nil {
				return nil, err
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		u, err := models.Users().Where("id", d.UserID).First(ctx)
		if database.IsNotFound(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		if u.IsAdmin() && u.IsActive && u.EmailVerified {
			out = append(out, d)
		}
	}
	return out, nil
}

// Count adalah jumlah HP yang akan menerima notifikasi.
func (s *Service) Count(ctx context.Context) (int, error) {
	d, err := s.live(ctx)
	return len(d), err
}

// Note adalah satu notifikasi yang akan dikirim.
type Note struct {
	Kind, Title, Body, OrderID string
}

// Send mengirim n ke semua HP yang menyalakan jenisnya.
func (s *Service) Send(ctx context.Context, st Settings, devices []Device, n Note) (delivered int, err error) {
	c, err := s.client(st)
	if err != nil {
		return 0, err
	}
	msg := fcm.Message{Title: n.Title, Body: n.Body, AndroidChannel: AndroidChannel, Data: map[string]string{"jenis": n.Kind}}
	if n.OrderID != "" {
		msg.Data["order_id"] = n.OrderID
	}
	var errs []error
	for _, d := range devices {
		if !d.wants(n.Kind) {
			continue
		}
		switch err := c.Send(ctx, d.FCMToken, msg); {
		case errors.Is(err, fcm.ErrUnregistered):
			errs = append(errs, s.Forget(ctx, d.APITokenID))
		case err != nil:
			errs = append(errs, err)
		default:
			delivered++
		}
	}
	return delivered, errors.Join(errs...)
}

// Test mengirim notifikasi percobaan ke semua HP.
func (s *Service) Test(ctx context.Context, st Settings) (int, error) {
	devices, err := s.live(ctx)
	if err != nil {
		return 0, err
	}
	return s.Send(ctx, st, devices, Note{Kind: "tes", Title: "Tes notifikasi", Body: "Kalau ini muncul, notifikasi HP sudah jalan."})
}

// claim menandai kejadian supaya hanya dikirim sekali.
func (s *Service) claim(ctx context.Context, key string) (bool, error) {
	n, err := database.For[sent](s.DB).Where("event_key", key).Count(ctx)
	if err != nil || n > 0 {
		return false, err
	}
	return true, database.For[sent](s.DB).Create(ctx, &sent{EventKey: key, CreatedAt: time.Now().UTC()})
}

// Run mencari kejadian baru dan mengirimnya (jadwal tiap menit).
func (s *Service) Run(ctx context.Context) error {
	st, ok, err := s.Settings(ctx)
	if err != nil || !ok {
		return err
	}
	devices, err := s.live(ctx)
	if err != nil || len(devices) == 0 {
		return err
	}
	since := time.Now().UTC().Add(-time.Hour)
	if st.EnabledAt.After(since) {
		since = st.EnabledAt.UTC().Truncate(time.Second)
	}
	var notes []Note
	var keys []string

	txs := database.For[models.Transaction](s.DB)
	paid, err := txs.WhereIn("payment_status", "settlement", "success").Where("paid_at", ">=", since).Where("is_admin", false).
		OrderBy("paid_at").Limit(50).Get(ctx)
	if err != nil {
		return err
	}
	for _, t := range paid {
		keys = append(keys, "paid:"+t.OrderID)
		notes = append(notes, Note{Kind: KindOrder, OrderID: t.OrderID, Title: "Pesanan baru dibayar " + rupiah(t.GrossAmount), Body: describe(t)})
	}
	bad, err := database.For[models.Transaction](s.DB).WhereIn("payment_status", "settlement", "success").
		WhereRaw("digiflazz_status IN (?, ?) OR last_error_code = ?", "failed", "Gagal", toko.CodeVIPCheck).
		Where("updated_at", ">=", since).OrderBy("updated_at").Limit(50).Get(ctx)
	if err != nil {
		return err
	}
	for _, t := range bad {
		keys = append(keys, "gagal:"+t.OrderID)
		notes = append(notes, Note{Kind: KindFailed, OrderID: t.OrderID, Title: "Pesanan perlu tindakan", Body: describe(t)})
	}

	profil, err := database.For[models.ProfilAplikasi](s.DB).OrderBy("id").First(ctx)
	if err == nil {
		saldo, now := profil.SaldoVip, time.Now().UTC().UnixNano()
		low := st.SaldoMin > 0 && saldo < float64(st.SaldoMin)
		if saldo >= st.LastSaldo+minTopup {
			keys = append(keys, fmt.Sprintf("saldo-naik:%d", now))
			notes = append(notes, Note{Kind: KindSaldo, Title: "Saldo VIP bertambah", Body: "Sekarang " + rupiah(saldo)})
		}
		if low && !st.LowSent {
			keys = append(keys, fmt.Sprintf("saldo-tipis:%d", now))
			notes = append(notes, Note{Kind: KindSaldo, Title: "Saldo VIP menipis", Body: "Tinggal " + rupiah(saldo) + ", isi sebelum pesanan gagal."})
		}
		if saldo != st.LastSaldo || low != st.LowSent {
			if _, err := s.settingsQuery().Where("id", st.ID).Update(ctx, map[string]any{"last_saldo": saldo, "low_sent": low}); err != nil {
				return err
			}
		}
		// Saldo AidiPay hanya dipantau selama provider-nya dipakai.
		if toko.ProviderActive(ctx, s.DB, toko.ProviderAidiPay) && payment.AidiPayFromEnv().Configured() {
			saldo, low := profil.SaldoAidiPay, st.SaldoMin > 0 && profil.SaldoAidiPay < float64(st.SaldoMin)
			if st.LastSaldoAidiPay != nil && saldo >= *st.LastSaldoAidiPay+minTopup {
				keys = append(keys, fmt.Sprintf("saldo-ap-naik:%d", now))
				notes = append(notes, Note{Kind: KindSaldo, Title: "Saldo AidiPay bertambah", Body: "Sekarang " + rupiah(saldo)})
			}
			if low && !st.LowSentAidiPay {
				keys = append(keys, fmt.Sprintf("saldo-ap-tipis:%d", now))
				notes = append(notes, Note{Kind: KindSaldo, Title: "Saldo AidiPay menipis", Body: "Tinggal " + rupiah(saldo) + ", isi sebelum pesanan gagal."})
			}
			if st.LastSaldoAidiPay == nil || saldo != *st.LastSaldoAidiPay || low != st.LowSentAidiPay {
				if _, err := s.settingsQuery().Where("id", st.ID).Update(ctx, map[string]any{"last_saldo_aidipay": saldo, "low_sent_aidipay": low}); err != nil {
					return err
				}
			}
		}
	} else if !database.IsNotFound(err) {
		return err
	}

	var errs []error
	for i, n := range notes {
		first, err := s.claim(ctx, keys[i])
		if err != nil {
			return err
		}
		if !first {
			continue
		}
		if _, err := s.Send(ctx, st, devices, n); err != nil {
			errs = append(errs, err)
		}
	}
	if _, err := database.For[sent](s.DB).Where("created_at", "<", time.Now().UTC().Add(-7*24*time.Hour)).Delete(ctx); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func describe(t models.Transaction) string {
	name := "Pesanan"
	if t.ProductName != nil && *t.ProductName != "" {
		name = *t.ProductName
	}
	return name + " · " + t.CustomerNo
}

func rupiah(v float64) string {
	s := fmt.Sprintf("%.0f", v)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	if neg {
		return "-Rp" + s
	}
	return "Rp" + s
}
