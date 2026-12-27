package routes

import (
	"time"

	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/middleware"
	"github.com/Ardiputra614/arves-go/router"

	"arvemart-go/app/controllers"
	"arvemart-go/app/laporan"
)

// Konten mendaftarkan blog, FAQ, banner, halaman kebijakan dan laporan
// untuk ARVE Agent (tahap 4). URL dan bentuk JSON sama dengan arvemart-nextjs.
func Konten(app *foundation.App, r *router.Router) {
	iklan := controllers.IklanDariEnv()
	adsense := controllers.AdsenseDariEnv()
	blog := controllers.BlogController{App: app, Iklan: iklan, Adsense: adsense}
	hal := controllers.HalamanController{App: app}
	api := controllers.KontenAPIController{App: app}

	// Satu pembatas dipakai bersama oleh form halaman dan API, jadi
	// batasnya berlaku per IP untuk keduanya sekaligus.
	batasKomentar := middleware.RateLimit(5, 10*time.Minute, nil)
	batasRating := middleware.RateLimit(20, time.Minute, nil)
	batasView := middleware.RateLimit(60, time.Minute, nil)

	r.Group("", func(g *router.Router) {
		if iklan != nil || adsense != "" { // skrip iklan memuat skrip dan iframe dari domain lain
			g.Use(middleware.AllowCSP("script-src https:", "frame-src https:", "connect-src https:"))
		}
		if adsense != "" { // AdSense tidak mendukung daftar domain; butuh skrip dan gaya inline
			g.Use(middleware.AllowCSP("script-src 'unsafe-inline' 'unsafe-eval'", "style-src 'unsafe-inline' https:", "font-src https: data:"))
		}
		g.Get("/blog", blog.Index).Name("blog.index")
		g.Get("/blog/story", blog.Stories).Name("blog.stories")
		g.Get("/blog/story/{slug}", blog.Story).Name("blog.story")
		g.Get("/blog/{slug}", blog.Show).Name("blog.show")
		g.Group("", func(k *router.Router) {
			k.Use(batasKomentar)
			k.Post("/blog/{slug}/komentar", blog.KomentarArtikel).Name("blog.komentar")
			k.Post("/blog/story/{slug}/komentar", blog.KomentarStory).Name("blog.story.komentar")
		})
		g.Group("", func(k *router.Router) {
			k.Use(batasRating)
			k.Post("/blog/{slug}/rating", blog.RatingArtikel).Name("blog.rating")
			k.Post("/blog/story/{slug}/rating", blog.RatingStory).Name("blog.story.rating")
		})
	})

	r.Group("", func(g *router.Router) {
		g.Get("/faq", hal.FAQ).Name("faq")
		g.Get("/contact", hal.Contact).Name("contact")
		g.Get("/privacy-policy", hal.Kebijakan("/privacy-policy")).Name("privacy-policy")
		g.Get("/refund-policy", hal.Kebijakan("/refund-policy")).Name("refund-policy")
		g.Get("/term-condition", hal.Kebijakan("/term-condition")).Name("term-condition")
	})

	// Rute API ditulis lengkap (tanpa Group("/api")) supaya bagian lain
	// bisa menambah /api/... sendiri tanpa bentrok mount.
	r.Group("", func(g *router.Router) {
		g.Get("/api/blog/categories", api.Categories).Name("api.blog.categories")
		g.Get("/api/blog/articles", api.Articles).Name("api.blog.articles")
		g.Get("/api/blog/articles/{slug}", api.Article).Name("api.blog.articles.show")
		g.Get("/api/blog/stories", api.Stories).Name("api.blog.stories")
		g.Get("/api/blog/stories/{slug}", api.Story).Name("api.blog.stories.show")
		g.Get("/api/blog/comments", api.Comments).Name("api.blog.comments")
		g.Get("/api/blog/ratings", api.Ratings).Name("api.blog.ratings")
		g.Get("/api/faq", api.FAQ).Name("api.faq")
		g.Get("/api/banners", api.Banners).Name("api.banners")
		g.Get("/api/profil-aplikasi", api.Profil).Name("api.profil-aplikasi")
		g.Group("", func(k *router.Router) {
			k.Use(batasKomentar)
			k.Post("/api/blog/comments", api.StoreComment).Name("api.blog.comments.store")
		})
		g.Group("", func(k *router.Router) {
			k.Use(batasRating)
			k.Post("/api/blog/ratings", api.StoreRating).Name("api.blog.ratings.store")
		})
		g.Group("", func(k *router.Router) {
			k.Use(batasView)
			k.Post("/api/blog/views", api.StoreView).Name("api.blog.views.store")
		})
	})

	laporan.Daftarkan(app)
}
