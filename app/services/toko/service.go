// Package toko berisi logika toko yang dipakai halaman pembeli, webhook,
// job latar belakang dan nanti halaman admin: margin, voucher, cut off,
// sync produk, saldo, proses order ke VIP Reseller, retry dan status.
// Padanan lib/jobs.ts, lib/margin.ts, lib/voucher.ts, lib/product-sync.ts
// dan lib/utils.ts di arvemart-nextjs.
package toko

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/queue"
	"github.com/Ardiputra614/arves-go/realtime"
	"github.com/Ardiputra614/arves-go/schedule"

	"arvemart-go/app/services/ipaymu"
	"arvemart-go/app/services/midtrans"
	"arvemart-go/app/services/tripay"
	"arvemart-go/app/services/vip"
	"arvemart-go/app/services/wa"
)

// JobTopup adalah nama job queue yang memproses satu transaksi ke provider.
const JobTopup = "toko:topup"

// Service menyatukan dependensi logika toko. Buat dengan New.
type Service struct {
	DB  *database.DB
	Log *slog.Logger
	// Loc adalah zona waktu toko (WIB), dipakai untuk cut off, kedaluwarsa
	// iPaymu dan tampilan waktu.
	Loc *time.Location
	Hub *realtime.Hub
	WA  *wa.Client
	// VIP, IPaymu dan Midtrans membuat klien dari env; tes bisa menggantinya.
	VIP      func() *vip.Client
	IPaymu   func() *ipaymu.Client
	Midtrans func() *midtrans.Client
	Tripay   func() *tripay.Client
	Now      func() time.Time
	// Dispatch menjadwalkan proses transaksi id setelah delay. Bawaannya
	// lewat app.Queue; tes bisa menggantinya supaya berjalan langsung.
	Dispatch func(ctx context.Context, id int64, delay time.Duration)

	syncing atomic.Bool
	locks   sync.Map
	bg      sync.WaitGroup
	// running dipegang (baca) selama ProcessTopup berjalan; Drain
	// menguncinya untuk menunggu proses yang sedang berjalan dan menolak
	// proses baru saat aplikasi berhenti.
	running sync.RWMutex
}

var (
	regMu    sync.Mutex
	services = map[*foundation.App]*Service{}
)

// Of mengembalikan Service milik app (dibuat oleh Setup).
func Of(app *foundation.App) *Service {
	regMu.Lock()
	defer regMu.Unlock()
	return services[app]
}

// New membuat Service untuk app tanpa mendaftarkan job dan jadwal.
func New(app *foundation.App) *Service {
	s := &Service{
		DB: app.DB, Log: app.Logger, Loc: Jakarta, Hub: app.Hub,
		WA: wa.FromEnv(app.Logger), VIP: vip.FromEnv, IPaymu: ipaymu.FromEnv, Midtrans: midtrans.FromEnv, Tripay: tripay.FromEnv,
		Now: time.Now,
	}
	if s.Loc == nil {
		s.Loc = time.UTC
	}
	s.Dispatch = func(ctx context.Context, id int64, delay time.Duration) {
		if err := app.Queue.Push(context.WithoutCancel(ctx), JobTopup, id, delay); err != nil {
			s.Log.Warn("[JOB] gagal antre topup", "id", id, "error", err)
		}
	}
	return s
}

// Setup membuat Service, mendaftarkan job queue dan jadwal latar belakang:
// proses retry tiap menit, cek status VIP tiap 5 menit, cek ulang pembayaran
// Midtrans dan Tripay yang masih pending tiap 5 menit, transaksi kedaluwarsa tiap menit,
// dan sync katalog VIP tiap 10 menit.
func Setup(app *foundation.App) *Service {
	s := New(app)
	regMu.Lock()
	services[app] = s
	regMu.Unlock()

	queue.Register(JobTopup, func(ctx context.Context, payload []byte) error {
		var id int64
		if err := json.Unmarshal(payload, &id); err != nil {
			return nil // payload rusak tidak perlu diulang
		}
		return s.ProcessTopup(ctx, id)
	})
	// Kunci jadwal di database: saat dua rilis berjalan bersamaan (deploy
	// tanpa downtime), setiap tugas hanya jalan di satu proses.
	schedule.RegisterMigrations()
	app.Schedule.UseLock(schedule.DatabaseLock{DB: app.DB})
	app.Schedule.Call("toko:retry", s.RunDueRetries).EveryMinute().OnOneServer()
	app.Schedule.Call("toko:kedaluwarsa", s.ExpireOverdue).EveryMinute().OnOneServer()
	app.Schedule.Call("toko:cek-status", s.CheckPendingStatus).EveryFiveMinutes().OnOneServer()
	app.Schedule.Call("toko:cek-midtrans", s.ReconcileMidtrans).EveryFiveMinutes().OnOneServer()
	app.Schedule.Call("toko:cek-tripay", s.ReconcileTripay).EveryFiveMinutes().OnOneServer()
	app.Schedule.Call("toko:sync-produk", s.SyncAll).Cron("*/10 * * * *").OnOneServer().LockFor(30 * time.Minute)
	return s
}

// Go menjalankan fn di latar belakang (notifikasi). Wait menunggu semuanya,
// dipakai tes dan saat berhenti.
func (s *Service) Go(fn func(ctx context.Context)) {
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		fn(ctx)
	}()
}

// Wait menunggu semua pekerjaan latar belakang selesai.
func (s *Service) Wait() { s.bg.Wait() }

// Drain dipanggil saat aplikasi berhenti, sebelum database ditutup:
// menolak proses topup baru lalu menunggu proses yang sedang berjalan
// (misalnya order yang sedang dikirim ke VIP) dan notifikasi selesai,
// paling lama timeout. Tanpa ini order yang sudah diterima VIP bisa gagal
// dicatat lalu dipesan ulang setelah restart. Pesanan yang ditolak saat
// berhenti tetap diproses jadwal retry (next_retry_at) setelah start lagi.
func (s *Service) Drain(timeout time.Duration) bool {
	done := make(chan struct{})
	go func() {
		s.running.Lock()
		s.bg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		s.Log.Warn("[JOB] berhenti sebelum semua proses selesai", "tunggu", timeout)
		return false
	}
}

// rebind mengganti tanda ? dengan penanda milik database (misalnya $1).
func (s *Service) rebind(q string) string { return Rebind(s.DB, q) }

// Rebind mengganti tanda ? di q dengan penanda milik database db.
func Rebind(db *database.DB, q string) string {
	if db.Dialect.Placeholder(1) == "?" {
		return q
	}
	out := make([]byte, 0, len(q)+8)
	n := 0
	for i := 0; i < len(q); i++ {
		if q[i] == '?' {
			n++
			out = append(out, db.Dialect.Placeholder(n)...)
			continue
		}
		out = append(out, q[i])
	}
	return string(out)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
