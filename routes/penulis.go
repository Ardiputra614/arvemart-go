package routes

import (
	"time"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/middleware"
	"github.com/Ardiputra614/arves-go/router"

	"arvemart-go/app/controllers/admin"
)

// penulis mendaftarkan API akun penulis blog di /api/penulis. Hanya token
// Bearer penulis dengan hak blog:write yang diterima; hasilnya selalu draf.
func penulis(app *foundation.App, r *router.Router, a *admin.Admin) {
	r.Group("/api/penulis", func(g *router.Router) {
		g.Use(middleware.BodyLimit(1<<20), auth.Bearer(app.DB), admin.TokenOnly, admin.WriterGuard,
			auth.RequireScopes(admin.WriterScope), middleware.RateLimit(60, time.Minute, auth.RateKey))
		g.Get("/kategori", a.API("writerCategories"))
		g.Get("/artikel", a.API("writerArticles"))
		g.Get("/artikel/{id}", a.API("writerShow"))
		g.Post("/artikel", a.JSON(a.Op("writerCreate")))
		g.Put("/artikel/{id}", a.JSON(a.Op("writerUpdate")))
	})
}
