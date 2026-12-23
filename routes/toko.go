package routes

import (
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/middleware"
	"github.com/Ardiputra614/arves-go/realtime"
	"github.com/Ardiputra614/arves-go/router"
	"github.com/Ardiputra614/arves-go/web"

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
	f := frontFor(app)

	strict := middleware.RateLimit(20, time.Minute, nil) // inquiry, checkout, voucher
	normal := middleware.RateLimit(120, time.Minute, nil)

	// Webhook selalu tanpa CSRF (dipanggil server iPaymu, Midtrans, Tripay dan VIP Reseller).
	r.Post("/api/webhook/ipaymu", api.WebhookIpaymu).Name("webhook.ipaymu")
	r.Post("/api/webhook/midtrans", api.WebhookMidtrans).Name("webhook.midtrans")
	r.Post("/api/webhook/tripay", api.WebhookTripay).Name("webhook.tripay")
	r.Post("/api/webhook/vipreseller", api.WebhookVIP).Name("webhook.vipreseller")
	f.always("/api/webhook/ipaymu", app.Kernel.Serve(api.WebhookIpaymu))
	f.always("/api/webhook/midtrans", app.Kernel.Serve(api.WebhookMidtrans))
	f.always("/api/webhook/tripay", app.Kernel.Serve(api.WebhookTripay))
	f.always("/api/webhook/vipreseller", app.Kernel.Serve(api.WebhookVIP))

	// API publik. POST dari klien lain (tanpa cookie sesi) tidak butuh
	// token CSRF; dari halaman toko sendiri token dikirim lewat header.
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
		g.Post("/payment-status/update", api.UpdatePaymentStatus).Name("api.payment-status.update")
		g.Get("/transactions/recent", api.RecentTransactions).Name("api.transactions.recent")
		g.Get("/history", api.History).Name("api.history")
		g.Get("/history/{order_id}", api.HistoryDetail).Name("api.history.show")
		g.Post("/transaction/{order_id}/retry-with-number", api.RetryWithNumber).Name("api.transaction.retry")
		g.Get("/me", api.Me).Name("api.me")
		g.Put("/me", api.UpdateMe).Name("api.me.update")
		g.Group("", func(s *router.Router) {
			s.Use(strict)
			s.Post("/inquiry", api.Inquiry).Name("api.inquiry")
			s.Post("/inquiry-pln", api.InquiryPLNAPI).Name("api.inquiry-pln")
			s.Post("/create-transaction", api.CreateTransaction).Name("api.create-transaction")
			s.Post("/vouchers/validate", api.ValidateVoucher).Name("api.vouchers.validate")
		})
	})
	for path, h := range map[string]web.Handler{
		"/api/inquiry":            api.Inquiry,
		"/api/inquiry-pln":        api.InquiryPLNAPI,
		"/api/create-transaction": api.CreateTransaction,
		"/api/vouchers/validate":  api.ValidateVoucher,
	} {
		f.withoutCookie(path, strict(app.Kernel.Serve(h)))
	}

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
		g.Post("/transaction/{orderid}/expire", api.Expire).Name("transaction.expire")
		g.Post("/{slug}", pages.Order).Name("service.order")
		g.Post("/{slug}/pascabayar", pages.Order).Name("service.pasca.order")
	})
	r.Get("/{slug}", pages.Service).Name("service.show")
	r.Get("/{slug}/pascabayar", pages.Pasca).Name("service.pasca")
}

// front menyalurkan beberapa POST langsung ke handler-nya tanpa sesi dan
// CSRF: webhook, dan API publik yang dipanggil tanpa cookie sesi (klien
// lain). ARVES GO memasang CSRF untuk semua rute, jadi jalur ini dibuat di
// depan app.Router. Rute lain tetap lewat app.Router seperti biasa.
type front struct {
	hooks  map[string]http.Handler // selalu
	public map[string]http.Handler // hanya tanpa cookie sesi
}

var (
	frontsMu sync.Mutex
	fronts   = map[*foundation.App]*front{}
)

func frontFor(app *foundation.App) *front {
	frontsMu.Lock()
	defer frontsMu.Unlock()
	f := fronts[app]
	if f == nil {
		f = &front{hooks: map[string]http.Handler{}, public: map[string]http.Handler{}}
		fronts[app] = f
	}
	return f
}

func (f *front) always(path string, h http.Handler)        { f.hooks[path] = h }
func (f *front) withoutCookie(path string, h http.Handler) { f.public[path] = h }

// trustedProxies sama dengan bawaan ARVES GO: TRUSTED_PROXIES, atau proxy
// di mesin yang sama.
func trustedProxies() []string {
	v, ok := os.LookupEnv("TRUSTED_PROXIES")
	if !ok {
		v = "127.0.0.1/8,::1/128"
	}
	return strings.Split(v, ",")
}

// Handler adalah http.Handler aplikasi, dipakai main.go dan tes: app.Router
// ditambah jalur tanpa CSRF di atas (dengan IP asli, request id, log dan
// batas body yang sama).
func Handler(app *foundation.App) http.Handler {
	f := frontFor(app)
	prod := app.Config.IsProduction()
	wrap := func(h http.Handler) http.Handler {
		h = middleware.BodyLimit(1 << 20)(h)
		// Jawaban JSON tidak memuat apa pun yang perlu dimuat browser.
		h = middleware.SecureHeaders(prod, "default-src 'none'; frame-ancestors 'none'")(h)
		h = middleware.Logger(app.Logger)(h)
		h = middleware.RequestID(h)
		return middleware.TrustProxies(trustedProxies()...)(h)
	}
	hooks := map[string]http.Handler{}
	for p, h := range f.hooks {
		// Webhook tetap diterima saat mode perawatan (arves down) supaya
		// pembayaran yang masuk tidak hilang.
		hooks[p] = wrap(h)
	}
	public := map[string]http.Handler{}
	for p, h := range f.public {
		public[p] = wrap(middleware.Maintenance(foundation.MaintenanceFile)(h))
	}
	h := http.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if trailingSlash(w, r) {
			return
		}
		blogHost(r)
		if r.Method == http.MethodPost {
			if h, ok := hooks[r.URL.Path]; ok {
				h.ServeHTTP(w, r)
				return
			}
			if h, ok := public[r.URL.Path]; ok && !hasSessionCookie(r) {
				h.ServeHTTP(w, r)
				return
			}
		}
		if r.URL.Path == "/realtime" {
			// SSE berjalan lama: lepas batas WriteTimeout server untuk
			// koneksi ini (koneksi lain tetap dibatasi).
			_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		}
		app.Router.ServeHTTP(w, r)
	}))
	if kompresAktif() {
		h = gzipHandler(h)
	}
	return h
}

// trailingSlash meniru Next (trailingSlash: false): /path/ dialihkan
// permanen (308) ke /path supaya satu halaman hanya punya satu URL.
func trailingSlash(w http.ResponseWriter, r *http.Request) bool {
	p := r.URL.Path
	if (r.Method != http.MethodGet && r.Method != http.MethodHead) || len(p) < 2 || !strings.HasSuffix(p, "/") || strings.HasPrefix(p, "//") {
		return false
	}
	for _, skip := range []string{"/admin", "/api/", "/assets/", "/uploads/"} {
		if strings.HasPrefix(p, skip) {
			return false // admin, API dan folder berkas memakai aturannya sendiri
		}
	}
	to := strings.TrimRight(p, "/")
	if to == "" {
		to = "/"
	}
	if !web.IsLocalPath(to) {
		return false // "/\\situs-lain" dan "/<tab>/situs-lain" dibaca browser sebagai situs lain
	}
	if r.URL.RawQuery != "" {
		to += "?" + r.URL.RawQuery
	}
	http.Redirect(w, r, to, http.StatusPermanentRedirect)
	return true
}

// blogHost meniru middleware.ts Next: situs yang dibuka lewat subdomain
// blog.* (misalnya blog.arvemart.com) menampilkan halaman /blog. Aset,
// unggahan, API dan file situs tidak diubah. Canonical halaman blog tetap
// ke domain utama, jadi tidak ada konten ganda di mesin pencari.
func blogHost(r *http.Request) {
	host := strings.ToLower(r.Host)
	if !strings.HasPrefix(host, "blog.") {
		return
	}
	p := r.URL.Path
	if p == "/blog" || strings.HasPrefix(p, "/blog/") {
		return
	}
	for _, skip := range []string{"/assets/", "/uploads/", "/api/", "/realtime", "/healthz", "/readyz", "/robots.txt", "/sitemap.xml", "/favicon.ico", "/logout", "/login"} {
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

func hasSessionCookie(r *http.Request) bool {
	_, err := r.Cookie("arves_session")
	return err == nil
}
