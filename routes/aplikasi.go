package routes

import (
	"time"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/middleware"
	"github.com/Ardiputra614/arves-go/router"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/controllers/admin"
)

// aplikasi mendaftarkan API aplikasi Android admin di /api/app. Hanya token
// Bearer superadmin aktif yang diterima (cookie sesi ditolak), jadi CSRF
// tidak berlaku. Isinya sengaja sempit: urusan harian dan blog saja (margin
// hanya nilainya), bukan pengguna, metode bayar atau profil.
func aplikasi(app *foundation.App, r *router.Router, a *admin.Admin) {
	login := middleware.RateLimit(10, time.Minute, nil)
	// Login aplikasi belum punya token dan tidak membawa cookie, jadi tanpa
	// sesi dan CSRF.
	app.Stateless(foundation.StatelessOptions{Only: web.NoSession}, func(g *router.Router) {
		g.Use(middleware.BodyLimit(1<<20), jsonSaja(app), login)
		g.Post("/api/app/login", a.AppLogin)
	})

	r.Group("/api/app", func(all *router.Router) {
		all.Group("", func(g *router.Router) {
			g.Use(login)
			g.Post("/login", a.AppLogin).Name("app.login")
		})
		all.Group("", func(g *router.Router) {
			g.Use(auth.Bearer(app.DB), admin.TokenOnly, admin.Guard(true), auth.RequireScopes(admin.AppScope),
				middleware.RateLimit(120, time.Minute, auth.RateKey))
			aplikasiRoutes(g, a)
		})
	})
}

func aplikasiRoutes(g *router.Router, a *admin.Admin) {
	j := a.JSON
	g.Get("/saya", a.AppMe)
	g.Post("/logout", a.AppLogout)
	g.Get("/ringkasan", a.AppSummary)
	g.Get("/notifikasi", a.AppNotifications)
	g.Get("/push", a.AppPush)
	g.Post("/push", a.AppPushRegister)
	g.Post("/push/hapus", a.AppPushForget)
	g.Get("/laporan", a.AppReport)
	g.Get("/laporan/csv", a.AppReportCSV)
	g.Get("/margin", a.API("listMargins"))
	g.Post("/margin/{id}", j(a.Op("appUpdateMargin")))

	g.Get("/transaksi", a.API("listTransactions"))
	g.Get("/transaksi/{id}", a.API("showTransaction"))
	g.Post("/transaksi/{id}/ganti-nomor", j(a.Op("retryWithNumber")))
	g.Post("/transaksi/{id}/konfirmasi", j(a.Op("confirmProvider")))
	g.Post("/transaksi/{id}/status", j(a.Op("setOrderStatus")))
	g.Post("/transaksi/{id}/cek-bayar", j(a.Op("recheckPayment")))
	g.Post("/transaksi/{id}/refund", j(a.Op("markRefunded")))
	g.Post("/transaksi/{id}/wa-cek-nomor", j(a.Op("askBuyer")))
	g.Post("/transaksi/{id}/ganti-provider", j(a.Op("switchProvider")))
	g.Get("/monitor/antrean", a.API("listPendingJobs"))
	g.Get("/monitor/retry", a.API("listRetryJobs"))
	g.Post("/monitor/{orderId}/proses-ulang", j(a.Op("forceRetry")))

	g.Get("/produk", a.API("listProducts"))
	g.Post("/produk/sync", j(a.Op("syncProducts")))
	g.Post("/produk/{id}/aktif", j(a.Op("appToggleProduct")))
	g.Post("/saldo/sync", j(a.Op("syncSaldoVIP")))
	g.Post("/saldo/sync-aidipay", j(a.Op("syncSaldoAidiPay")))

	// Blog: baca, setujui (status), tulis, ubah dan hapus artikel dan cerita.
	g.Get("/blog/kategori", a.API("listBlogCats"))
	g.Get("/blog/artikel", a.API("appListArticles"))
	g.Get("/blog/artikel/{id}", a.API("appShowArticle"))
	g.Post("/blog/artikel", j(a.Op("createArticle")))
	g.Post("/blog/artikel/{id}", j(a.Op("updateArticle")))
	g.Post("/blog/artikel/{id}/hapus", j(a.Op("deleteArticle")))
	g.Get("/blog/cerita", a.API("listStories"))
	g.Get("/blog/cerita/{id}", a.API("showStory"))
	g.Post("/blog/cerita", j(a.Op("createStory")))
	g.Post("/blog/cerita/{id}", j(a.Op("updateStory")))
	g.Post("/blog/cerita/{id}/hapus", j(a.Op("deleteStory")))
	g.Post("/blog/cerita/{id}/halaman", j(a.Op("createPage")))
	g.Post("/blog/cerita/{id}/halaman/{pageId}", j(a.Op("updatePage")))
	g.Post("/blog/cerita/{id}/halaman/{pageId}/hapus", j(a.Op("deletePage")))

	g.Get("/topup", a.AppTopupServices)
	g.Get("/topup/{slug}", a.AppTopupService)
	g.Post("/topup/{slug}", a.AppTopup)
	g.Post("/topup/{slug}/cek", a.AppCekAkun)
}
