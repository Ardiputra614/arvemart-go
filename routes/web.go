// Package routes berisi semua URL aplikasi. URL halaman sama dengan
// arvemart-nextjs supaya link lama dan peringkat SEO tidak hilang.
package routes

import (
	"time"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/middleware"
	"github.com/Ardiputra614/arves-go/router"

	"arvemart-go/app/controllers"
)

// Web mendaftarkan halaman.
func Web(app *foundation.App) {
	r := app.Router
	home := controllers.HomeController{App: app}
	a := controllers.AuthController{App: app}
	p := controllers.ProfileController{App: app}

	r.Get("/", home.Index).Name("home")
	r.Get("/sitemap.xml", home.Sitemap).Name("sitemap")
	r.Get("/robots.txt", home.Robots).Name("robots")

	r.Group("", func(g *router.Router) {
		g.Use(auth.Guest("/"))
		g.Get("/login", a.ShowLogin).Name("login")
		g.Get("/register", a.ShowRegister).Name("register")
		g.Get("/forgot-password", a.ShowForgot).Name("password.request")
		g.Group("", func(l *router.Router) {
			l.Use(middleware.RateLimit(10, time.Minute, nil))
			l.Post("/login", a.Login).Name("login.store")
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

	Toko(app)
	Admin(app)
	Konten(app)

	r.Group("", func(g *router.Router) {
		g.Use(auth.Required("/login"))
		g.Post("/logout", a.Logout).Name("logout")
		g.Get("/profile", p.Show).Name("profile")
		g.Post("/profile", p.Update).Name("profile.update")
	})
}
