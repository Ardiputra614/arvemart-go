package routes

import (
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/config"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/middleware"
	"github.com/Ardiputra614/arves-go/realtime"
	"github.com/Ardiputra614/arves-go/router"

	"arvemart-go/app/controllers"
	"arvemart-go/app/services/push"
	"arvemart-go/app/services/toko"
)

// Toko mendaftarkan halaman dan API pembeli: katalog, checkout, transaksi,
// riwayat, webhook pembayaran/provider dan status realtime (tahap 2).
// URL dan bentuk JSON sama dengan arvemart-nextjs.
func Toko(app *foundation.App, r *router.Router, guard *auth.Guard) {
	svc := toko.Setup(app)
	push.Setup(app)
	api := controllers.TokoAPI{App: app, Svc: svc, Guard: guard}
	pages := controllers.TokoPages{App: app, Svc: svc, API: api}

	strict := middleware.RateLimit(20, time.Minute, nil) // inquiry, checkout, voucher
	normal := middleware.RateLimit(120, time.Minute, nil)

	// Webhook dipanggil server iPaymu, Midtrans, Tripay, AidiPay dan VIP Reseller, jadi
	// tanpa sesi dan CSRF. Tetap diterima saat mode perawatan (arves down)
	// supaya pembayaran yang masuk tidak hilang.
	app.Stateless(foundation.StatelessOptions{InMaintenance: true}, func(g *router.Router) {
		g.Use(middleware.BodyLimit(1<<20), jsonSaja(app))
		g.Post("/api/webhook/ipaymu", api.WebhookIpaymu).Name("webhook.ipaymu")
		g.Post("/api/webhook/midtrans", api.WebhookMidtrans).Name("webhook.midtrans")
		g.Post("/api/webhook/tripay", api.WebhookTripay).Name("webhook.tripay")
		g.Post("/api/webhook/aidipay", api.WebhookAidiPay).Name("webhook.aidipay")
		for _, p := range []string{"transfer-va/payment", "qr/qr-mpm-notify", "emoney/notify", "credit-card/notify"} {
			g.Post("/api/webhook/aidipay/v1.0/"+p, api.WebhookAidiPay)
		}
		g.Post("/api/webhook/vipreseller", api.WebhookVIP).Name("webhook.vipreseller")
	})

	// API yang dipakai halaman toko. Semua POST wajib membawa cookie sesi dan
	// token CSRF (header X-CSRF-Token), jadi tidak bisa dipanggil langsung dari
	// aplikasi atau script lain.
	r.Group("/api", func(g *router.Router) {
		g.Use(normal)
		g.Get("/categories", api.Categories).Name("api.categories")
		g.Get("/services", api.Services).Name("api.services")
		g.Get("/services/search", api.Search).Name("api.services.search")
		g.Get("/services/popular", api.Popular).Name("api.services.popular")
		g.Get("/service/{slug}", api.Service).Name("api.service")
		g.Get("/products/{slug}", api.Products).Name("api.products")
		g.Get("/pasca/{slug}", api.Pasca).Name("api.pasca")
		g.Get("/payment-method", api.PaymentMethods).Name("api.payment-method")
		g.Get("/payment-status/{order_id}", api.PaymentStatus).Name("api.payment-status")
		g.Get("/transactions/recent", api.RecentTransactions).Name("api.transactions.recent")
		g.Get("/history", api.History).Name("api.history")
		g.Get("/history/{order_id}", api.HistoryDetail).Name("api.history.show")
		g.Post("/transaction/{order_id}/retry-with-number", api.RetryWithNumber).Name("api.transaction.retry")
		g.Get("/me", api.Me).Name("api.me")
		g.Put("/me", api.UpdateMe).Name("api.me.update")
		// Cek nickname punya batas sendiri supaya tidak menghabiskan jatah
		// cek tagihan dan checkout.
		g.Group("", func(s *router.Router) {
			s.Use(middleware.RateLimit(30, time.Minute, nil))
			s.Post("/cek-nickname", api.NicknameAPI).Name("api.cek-nickname")
		})
		g.Group("", func(s *router.Router) {
			s.Use(strict)
			s.Post("/inquiry", api.Inquiry).Name("api.inquiry")
			s.Post("/inquiry-pln", api.InquiryPLNAPI).Name("api.inquiry-pln")
			s.Post("/tagihan", api.Tagihan).Name("api.tagihan")
			s.Post("/create-transaction", api.CreateTransaction).Name("api.create-transaction")
			s.Post("/vouchers/validate", api.ValidateVoucher).Name("api.vouchers.validate")
		})
	})

	// Status realtime lewat Server-Sent Events: channel "order.{order_id}"
	// (status satu transaksi) dan "transactions" (transaksi terbaru yang
	// disamarkan). Isinya hanya status, tanpa data pribadi.
	allow := realtime.Channels{
		"order.{id}":       realtime.Public,
		toko.ChannelPublic: realtime.Public,
	}.Allow
	r.Get("/realtime", app.Hub.Handler(allow)).Name("realtime")

	// Halaman pembeli.
	// Halaman per order id dibatasi supaya order id tidak bisa ditebak
	// beruntun (polling halaman detail hanya ~9 permintaan per menit).
	r.Group("", func(g *router.Router) {
		g.Use(middleware.RateLimit(300, time.Minute, nil))
		g.Get("/cek-transaksi", pages.CekTransaksi).Name("cek-transaksi")
		g.Get("/daftar-harga", pages.PriceList).Name("daftar-harga")
		g.Get("/daftar-harga/saran", pages.PriceSuggest).Name("daftar-harga.saran")
		g.Get("/daftar-harga/layanan/{slug}", pages.PriceProducts).Name("daftar-harga.layanan")
		g.Get("/history/{orderid}", pages.Detail).Name("history.show")
		g.Get("/history/{orderid}/qr.png", pages.QR).Name("history.qr")
		g.Get("/history/{orderid}/invoice", pages.Invoice).Name("history.invoice")
	})
	r.Group("", func(g *router.Router) {
		g.Use(auth.Required("/login"))
		g.Get("/history", pages.History).Name("history")
	})
	r.Group("", func(g *router.Router) {
		g.Use(strict)
		g.Post("/history/{orderid}/retry", pages.Retry).Name("history.retry")
		g.Post("/history/{orderid}/review", pages.Review).Name("history.review")
		g.Post("/transaction/{orderid}/expire", api.Expire).Name("transaction.expire")
		g.Post("/{slug}", pages.Order).Name("service.order")
		g.Post("/{slug}/pascabayar", pages.Order).Name("service.pasca.order")
	})
	r.Get("/{slug}", pages.Service).Name("service.show")
	r.Get("/{slug}/pascabayar", pages.Pasca).Name("service.pasca")
}

// jsonSaja: jawaban JSON tidak memuat apa pun yang perlu dimuat browser.
func jsonSaja(app *foundation.App) func(http.Handler) http.Handler {
	return middleware.SecureHeaders(app.Config.IsProduction(), "default-src 'none'; frame-ancestors 'none'")
}

// Bungkus memasang middleware yang melihat setiap permintaan sebelum rutenya
// dicari: gzip, satu URL per halaman, dan subdomain blog.
func Bungkus(app *foundation.App) {
	if config.Bool("COMPRESS", true) { // false bila reverse proxy sudah mengompres
		app.Wrap(middleware.Compress)
	}
	// Seperti Next (trailingSlash: false). Admin, API dan folder berkas
	// memakai aturannya sendiri.
	app.Wrap(middleware.TrimSlash("/admin", "/api/", "/assets/", "/uploads/"), webhookRapi, blogHost)
}

// webhookRapi merapikan alamat webhook. Callback URL yang disimpan dengan
// garis miring di ujung menghasilkan "/api/webhook/aidipay/" atau "//v1.0/...",
// yang tanpa ini ditolak (419), sehingga callback gateway dianggap gagal.
func webhookRapi(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/webhook/") {
			r.URL.Path, r.URL.RawPath = path.Clean(r.URL.Path), ""
		}
		next.ServeHTTP(w, r)
	})
}

// blogHost meniru middleware.ts Next: situs yang dibuka lewat subdomain
// blog.* (misalnya blog.arvemart.com) menampilkan halaman /blog. Aset,
// unggahan, API dan file situs tidak diubah. Canonical halaman blog tetap
// ke domain utama, jadi tidak ada konten ganda di mesin pencari.
func blogHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		keBlog(r)
		next.ServeHTTP(w, r)
	})
}

func keBlog(r *http.Request) {
	host := strings.ToLower(r.Host)
	if !strings.HasPrefix(host, "blog.") {
		return
	}
	p := r.URL.Path
	if p == "/blog" || strings.HasPrefix(p, "/blog/") {
		return
	}
	// Cek kesehatan bawaan ARVES GO dicocokkan persis, supaya artikel seperti
	// /health-tips tetap dibuka.
	switch p {
	case "/health", "/healthz", "/livez", "/readyz", "/metrics":
		return
	}
	for _, skip := range []string{"/assets/", "/uploads/", "/api/", "/realtime", "/robots.txt", "/sitemap.xml", "/favicon.ico", "/logout", "/login"} {
		if p == skip || strings.HasPrefix(p, skip) {
			return
		}
	}
	if p == "/" {
		p = ""
	}
	r.URL.Path = "/blog" + p
	r.URL.RawPath = ""
}
