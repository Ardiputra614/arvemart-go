// Package routes berisi semua URL aplikasi. URL halaman sama dengan
// arvemart-nextjs supaya link lama dan peringkat SEO tidak hilang.
package routes

import (
	"net/http"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/middleware"
	"github.com/Ardiputra614/arves-go/router"

	"arvemart-go/app/controllers"
)

// Web mendaftarkan halaman.
func Web(app *foundation.App) {
	// Semua halaman: perangkat yang masuk dicatat (tabel user_sessions) supaya
	// bisa dikeluarkan dari server, dan akun nonaktif langsung keluar.
	app.Router.Group("", func(r *router.Router) {
		r.Use(auth.Track(app.DB), pageOnly(auth.Active("/login", controllers.UserAktif)))
		halaman(app, r)
	})
}

// pageOnly memasang mw hanya untuk halaman toko. API menjawab akun nonaktif
// seperti tamu (JSON 401 dari currentUser), dan admin dijaga admin.Guard.
func pageOnly(mw func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		page := mw(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/admin") {
				next.ServeHTTP(w, r)
				return
			}
			page.ServeHTTP(w, r)
		})
	}
}

func halaman(app *foundation.App, r *router.Router) {
	home := controllers.HomeController{App: app}
	// Satu penjaga untuk semua tempat yang memeriksa password.
	guard := auth.NewGuard(auth.GuardOptions{})
	a := controllers.AuthController{App: app, Guard: guard}
	p := controllers.ProfileController{App: app, Guard: guard}

	r.Get("/", home.Index).Name("home")
	r.Get("/sitemap.xml", home.Sitemap).Name("sitemap")
	r.Get("/robots.txt", home.Robots).Name("robots")

	r.Group("", func(g *router.Router) {
		g.Use(auth.Guest("/"))
		g.Get("/login", a.ShowLogin).Name("login")
		g.Get("/login/kode", a.ShowCode).Name("login.code")
		g.Get("/register", a.ShowRegister).Name("register")
		g.Get("/forgot-password", a.ShowForgot).Name("password.request")
		g.Group("", func(l *router.Router) {
			l.Use(middleware.RateLimit(10, time.Minute, nil))
			l.Post("/login", a.Login).Name("login.store")
			l.Post("/login/kode", a.Code).Name("login.code.store")
			l.Post("/register", a.Register).Name("register.store")
			l.Post("/forgot-password", a.SendReset).Name("password.email")
		})
	})

	r.Get("/verify-email", a.VerifyNotice).Name("verification.notice")
	r.Get("/verify", a.Verify).Name("verification.verify")
	r.Get("/reset-password", a.ShowReset).Name("password.reset")
	r.Group("", func(l *router.Router) {
		l.Use(middleware.RateLimit(6, time.Minute, nil))
		l.Post("/verify-email", a.Resend).Name("verification.send")
		l.Post("/reset-password", a.Reset).Name("password.update")
	})

	Toko(app, r, guard)
	Admin(app, r, guard)
	Konten(app, r)

	r.Group("", func(g *router.Router) {
		g.Use(auth.Required("/login"))
		g.Post("/logout", a.Logout).Name("logout")
		g.Get("/profile", p.Show).Name("profile")
		g.Post("/profile", p.Update).Name("profile.update")
	})
}
