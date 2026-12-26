// ARVEMART versi ARVES GO: toko top up game, pulsa dan tagihan.
package main

import (
	"context"
	"embed"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/config"
	"github.com/Ardiputra614/arves-go/errs"
	"github.com/Ardiputra614/arves-go/foundation"
	_ "github.com/go-sql-driver/mysql" // DB_CONNECTION=mysql atau mariadb
	_ "github.com/jackc/pgx/v5/stdlib" // DB_CONNECTION=postgres

	"arvemart-go/app/console"
	"arvemart-go/app/controllers"
	"arvemart-go/app/controllers/admin"
	"arvemart-go/app/providers"
	"arvemart-go/app/services/gambar"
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
	errs.Exit(app.Start())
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
	// Berkas di akar domain, sama dengan Next: app/favicon.ico dan
	// public/ads.txt (verifikasi penerbit iklan).
	for _, name := range []string{"favicon.ico", "ads.txt"} {
		app.Router.File("/"+name, publicFS, name).Name("root." + name)
	}
	if kurang := gambar.Kurang(); kurang != nil {
		app.Logger.Warn("R2 belum dipakai karena variabelnya belum lengkap", "kurang", strings.Join(kurang, ", "))
	}
	admin.ViewFS = viewFS
	routes.Web(app)
	routes.Bungkus(app)
	providers.Register(app)
	console.Register(app)
	// Jadwal (retry, cek status, kedaluwarsa, sync produk) berjalan di proses
	// web, seperti instrumentation.ts di arvemart-nextjs. SCHEDULE_IN_WEB=false
	// bila dijalankan terpisah dengan "arves schedule:work".
	app.ScheduleInWeb = true
	// Order yang sedang dikirim ke provider dan notifikasi selesai dulu
	// sebelum database ditutup.
	app.OnStop(func(context.Context) error {
		if svc := toko.Of(app); svc != nil {
			svc.Drain(30 * time.Second)
		}
		return nil
	})
	return app, nil
}

// normalizeEnv menerima APP_ENV=PRODUCTION dari .env arvemart-nextjs
// (Next memeriksa "PRODUCTION"), karena ARVES GO hanya mengenal
// "production". Tanpa ini .env lama membuat situs berjalan sebagai
// development: pesan galat rinci tampil, robots.txt menutup situs dan
// webhook VIP menerima IP mana pun. Toko memakai WIB, jadi APP_TIMEZONE yang
// kosong berarti Asia/Jakarta (tanggal voucher di panel admin).
func normalizeEnv() {
	// ARVEDEPLOY tidak punya release command, jadi migrasi jalan saat
	// server start kecuali DB_MIGRATE_ON_START=false diisi.
	if strings.TrimSpace(os.Getenv("DB_MIGRATE_ON_START")) == "" {
		_ = os.Setenv("DB_MIGRATE_ON_START", "true")
	}
	if os.Getenv("APP_TIMEZONE") == "" {
		_ = os.Setenv("APP_TIMEZONE", "Asia/Jakarta")
	}
	if v := os.Getenv("APP_ENV"); v != "production" && strings.EqualFold(strings.TrimSpace(v), "production") {
		_ = os.Setenv("APP_ENV", "production")
	}
}
