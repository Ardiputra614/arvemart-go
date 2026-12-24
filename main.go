// ARVEMART versi ARVES GO: toko top up game, pulsa dan tagihan.
package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Ardiputra614/arves-go/config"
	"github.com/Ardiputra614/arves-go/errs"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/web"
	_ "github.com/go-sql-driver/mysql" // DB_CONNECTION=mysql atau mariadb
	_ "github.com/jackc/pgx/v5/stdlib" // DB_CONNECTION=postgres

	"arvemart-go/app/console"
	"arvemart-go/app/controllers"
	"arvemart-go/app/providers"
	"arvemart-go/app/services/toko"
	_ "arvemart-go/database/migrations"
	_ "arvemart-go/database/seeders"
	"arvemart-go/routes"
)

//go:embed resources/views
var views embed.FS

//go:embed public
var public embed.FS

// csp sama dengan bawaan ARVES GO, tetapi gambar boleh dari https (logo,
// banner dan ikon disimpan di Cloudinary).
const csp = "default-src 'self'; img-src 'self' data: https:; object-src 'none'; base-uri 'self'; frame-ancestors 'self'; form-action 'self'"

func main() {
	app, err := newApp()
	if err != nil {
		errs.Exit(err)
	}
	errs.Exit(run(app, os.Args[1:]))
}

// run menjalankan server (tanpa argumen atau "serve") atau perintah konsol.
// Setelah server berhenti dengan bersih (SIGTERM dari ARVEDEPLOY atau
// systemd), proses harus selesai. Dulu main memanggil app.Start() setelah
// serve selesai, sehingga server kedua menyala lagi di port yang sama dengan
// database sudah ditutup: proses lama tidak pernah keluar sendiri dan setiap
// request yang sampai ke sana dijawab 500.
func run(app *foundation.App, args []string) error {
	if len(args) == 0 || args[0] == "serve" {
		return serve(app)
	}
	return app.Start()
}

// newApp merakit aplikasi; dipakai juga oleh tes.
func newApp() (*foundation.App, error) {
	normalizeEnv()
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	viewFS, _ := fs.Sub(views, "resources/views")
	publicFS, _ := fs.Sub(public, "public")
	app, err := foundation.New(cfg, foundation.Options{Views: viewFS, Public: publicFS, CSP: csp,
		Funcs: controllers.Funcs(toko.Jakarta)})
	if err != nil {
		return nil, err
	}
	routes.RootFiles(app, publicFS)
	routes.Web(app)
	providers.Register(app)
	console.Register(app)
	return app, nil
}

// normalizeEnv menerima APP_ENV=PRODUCTION dari .env arvemart-nextjs
// (Next memeriksa "PRODUCTION"), karena ARVES GO hanya mengenal
// "production". Tanpa ini .env lama membuat situs berjalan sebagai
// development: pesan galat rinci tampil, robots.txt menutup situs dan
// webhook VIP menerima IP mana pun.
func normalizeEnv() {
	// ARVEDEPLOY tidak punya release command, jadi migrasi jalan saat
	// server start kecuali DB_MIGRATE_ON_START=false diisi.
	if strings.TrimSpace(os.Getenv("DB_MIGRATE_ON_START")) == "" {
		_ = os.Setenv("DB_MIGRATE_ON_START", "true")
	}
	if v := os.Getenv("APP_ENV"); v != "production" && strings.EqualFold(strings.TrimSpace(v), "production") {
		_ = os.Setenv("APP_ENV", "production")
	}
	if dsn := os.Getenv("DB_DSN"); dsn != "" {
		_ = os.Setenv("DB_DSN", utcDSN(os.Getenv("DB_CONNECTION"), dsn))
	}
}

// utcDSN memaksa sesi database memakai UTC, sama dengan cara ARVES GO
// menyimpan waktu. Tanpa ini trigger set_updated_at PostgreSQL dan ON
// UPDATE CURRENT_TIMESTAMP MySQL mengisi updated_at dengan jam server
// (misalnya WIB), sehingga cek status VIP ("updated_at lebih dari 5 menit")
// tertunda berjam-jam. DSN yang sudah mengatur zona waktu tidak diubah.
func utcDSN(conn, dsn string) string {
	sep := func(s, keyword string) string {
		if strings.Contains(s, "?") {
			return s + "&" + keyword
		}
		return s + "?" + keyword
	}
	switch strings.ToLower(strings.TrimSpace(conn)) {
	case "postgres", "pgsql", "postgresql":
		if strings.Contains(strings.ToLower(dsn), "timezone=") {
			return dsn
		}
		if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
			return sep(dsn, "timezone=UTC")
		}
		return dsn + " timezone=UTC"
	case "mysql", "mariadb":
		if strings.Contains(dsn, "time_zone=") {
			return dsn
		}
		return sep(dsn, "time_zone=%27%2B00%3A00%27")
	}
	return dsn
}

// serve menjalankan server seperti app.Run, dengan dua tambahan: handler
// dari routes.Handler (webhook tanpa CSRF) dan jadwal latar belakang
// (proses retry, cek status, kedaluwarsa, sync produk) di proses yang sama,
// seperti instrumentation.ts di arvemart-nextjs. Isi SCHEDULE_IN_WEB=false
// jika jadwal dijalankan terpisah dengan "arves schedule:work".
func serve(app *foundation.App) error {
	if err := app.Router.Err(); err != nil {
		return err
	}
	addr := net.JoinHostPort("", strconv.Itoa(app.Config.Port))
	srv := &http.Server{
		Addr: addr, Handler: routes.Handler(app),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second,
		WriteTimeout: 60 * time.Second, IdleTimeout: 120 * time.Second, MaxHeaderBytes: 1 << 20,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Migrasi yang belum jalan dijalankan sebelum server menyala (fitur ARVES
	// GO, aktif bila DB_MIGRATE_ON_START=true, bawaan ARVEMART). Kalau gagal,
	// proses berhenti dengan galat sehingga health check ARVEDEPLOY gagal dan
	// release lama tetap melayani.
	if err := app.MigrateOnStart(ctx); err != nil {
		return err
	}
	closing := make(chan struct{})
	srv.BaseContext = func(net.Listener) context.Context { return web.WithClosing(context.Background(), closing) }
	srv.RegisterOnShutdown(func() { close(closing) })

	scheduled := make(chan struct{})
	if strings.EqualFold(strings.TrimSpace(os.Getenv("SCHEDULE_IN_WEB")), "false") {
		close(scheduled)
	} else {
		go func() {
			defer close(scheduled)
			if err := app.Schedule.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
				app.Logger.Error("jadwal berhenti", "error", err)
			}
		}()
	}

	failed := make(chan error, 1)
	go func() {
		app.Logger.Info(fmt.Sprintf("%s running at http://localhost%s", app.Config.Name, addr), "env", app.Config.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			failed <- errs.New("ARV-HTTP-001", addr).Wrap(err)
		}
	}()
	select {
	case err := <-failed:
		stop()
		<-scheduled
		return err
	case <-ctx.Done():
	}
	app.Logger.Info("stopping")
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := srv.Shutdown(shutdown)
	<-scheduled
	// Tunggu order yang sedang dikirim ke provider dan notifikasi selesai
	// sebelum database ditutup.
	if svc := toko.Of(app); svc != nil {
		svc.Drain(30 * time.Second)
	}
	if app.DB != nil {
		if cerr := app.DB.Close(); err == nil {
			err = cerr
		}
	}
	return err
}
