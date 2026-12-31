package routes

import (
	"strings"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/router"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/controllers/admin"
	"arvemart-go/app/services/toko"
)

// Admin mendaftarkan halaman /admin (form HTML dari server) dan API JSON
// /api/admin (path, method dan bentuk JSON sama dengan arvemart-nextjs).
// Semuanya hanya untuk superadmin (admin.Guard). Halaman admin selalu
// noindex dan robots.txt menolak /admin.
func Admin(app *foundation.App, r *router.Router, guard *auth.Guard) {
	a := admin.New(app, toko.Of(app), guard)

	// Gambar lokal bila Cloudinary belum diatur (public/uploads di Next).
	r.Get("/uploads/*", a.Uploads).Name("uploads")

	r.Group("/api/admin", func(g *router.Router) {
		g.Use(admin.Guard(true))
		adminAPI(g, a)
	})
	// Kategori, FAQ, provider, voucher dan kategori blog: ARVES Panel.
	r.Group("", func(g *router.Router) {
		g.Use(admin.Guard(false))
		a.MountPanel(g)
	})
	r.Group("/admin", func(g *router.Router) {
		g.Use(admin.Guard(false))
		adminPages(g, a)
	})
	aplikasi(app, r, a)
	penulis(app, r, a)
}

func adminAPI(g *router.Router, a *admin.Admin) {
	j := a.JSON
	g.Get("/dashboard/stats", a.DashboardStats)
	g.Get("/dashboard/recent-transactions", a.API("recentTransactions"))

	g.Get("/products", a.API("listProducts"))
	g.Post("/products", j(a.Op("createProduct")))
	g.Post("/products/sync", j(a.Op("syncProducts")))
	g.Put("/products/{id}", j(a.Op("updateProduct")))
	g.Delete("/products/{id}", j(a.Op("deleteProduct")))
	g.Patch("/products/{id}/priority", j(a.Op("productPriority")))

	g.Get("/margins", a.API("listMargins"))
	g.Post("/margins", j(a.Op("createMargin")))
	g.Put("/margins", j(a.Op("importMargins")))
	g.Post("/margins/recalc", j(a.Op("recalcMargins")))
	g.Put("/margins/{id}", j(a.Op("updateMargin")))
	g.Delete("/margins/{id}", j(a.Op("deleteMargin")))

	g.Get("/provider-categories", a.API("listProviderCats"))
	g.Post("/provider-categories", j(a.Op("createProviderCat")))
	g.Put("/provider-categories", j(a.Op("refreshProviderCats")))
	g.Patch("/provider-categories", j(a.Op("backfillProviderCats")))
	g.Delete("/provider-categories", j(a.Op("toggleProviderCat")))

	g.Get("/services", a.API("listServices"))
	g.Post("/services", j(a.Op("createService")))
	g.Put("/services/{id}", j(a.Op("updateService")))
	g.Patch("/services/{id}", j(a.Op("updateService")))
	g.Delete("/services/{id}", j(a.Op("deleteService")))

	g.Get("/categories", a.API("listCategories"))
	g.Post("/categories", j(a.Op("createCategory")))
	g.Put("/categories/{id}", j(a.Op("updateCategory")))
	g.Delete("/categories/{id}", j(a.Op("deleteCategory")))

	g.Get("/providers", a.API("listProviders"))
	g.Post("/providers", j(a.Op("createProvider")))
	g.Put("/providers/{id}", j(a.Op("updateProvider")))
	g.Delete("/providers/{id}", j(a.Op("deleteProvider")))
	g.Patch("/providers/{id}/toggle", j(a.Op("toggleProvider")))

	g.Get("/payment-method", a.API("listMethods"))
	g.Post("/payment-method", j(a.Op("createMethod")))
	g.Put("/payment-method/{id}", j(a.Op("updateMethod")))
	g.Delete("/payment-method/{id}", j(a.Op("deleteMethod")))

	g.Get("/users", a.ListUsersAPI)
	g.Post("/users", j(a.Op("createUser")))
	g.Put("/users/{id}", j(a.Op("updateUser")))
	g.Delete("/users/{id}", j(a.Op("deleteUser")))

	g.Get("/transactions", a.API("listTransactions"))
	g.Get("/transactions/{id}", a.API("showTransaction"))

	g.Get("/vouchers", a.API("listVouchers"))
	g.Post("/vouchers", j(a.Op("createVoucher")))
	g.Put("/vouchers/{id}", j(a.Op("updateVoucher")))
	g.Delete("/vouchers/{id}", j(a.Op("deleteVoucher")))

	g.Get("/banners", a.API("listBanners"))
	g.Post("/banners", j(a.Op("createBanner")))
	g.Put("/banners/{id}", j(a.Op("updateBanner")))
	g.Delete("/banners/{id}", j(a.Op("deleteBanner")))

	g.Get("/faq", a.API("listFaqs"))
	g.Post("/faq", j(a.Op("createFaq")))
	g.Put("/faq/{id}", j(a.Op("updateFaq")))
	g.Delete("/faq/{id}", j(a.Op("deleteFaq")))

	g.Get("/monitor/pending-jobs", a.API("listPendingJobs"))
	g.Get("/monitor/retry-jobs", a.API("listRetryJobs"))
	g.Get("/monitor/retry-jobs/summary", a.API("monitorSummary"))
	g.Get("/monitor/retry-jobs/{orderId}", a.API("showJob"))
	g.Post("/monitor/retry-jobs/{orderId}/force", j(a.Op("forceRetry")))

	g.Get("/profil-aplikasi", a.API("showProfil"))
	g.Post("/profil-aplikasi", j(a.Op("createProfil")))
	g.Put("/profil-aplikasi/{id}", j(a.Op("updateProfil")))
	g.Post("/saldo/sync", j(a.Op("syncSaldo")))
	g.Post("/saldo/sync-vip", j(a.Op("syncSaldoVIP")))
	g.Post("/upload", a.UploadAPI("branding"))

	g.Get("/blog/articles", a.API("listArticles"))
	g.Post("/blog/articles", j(a.Op("createArticle")))
	g.Put("/blog/articles/{id}", j(a.Op("updateArticle")))
	g.Delete("/blog/articles/{id}", j(a.Op("deleteArticle")))
	g.Patch("/blog/articles/{id}/toggle", j(a.Op("toggleArticle")))
	g.Get("/blog/categories", a.API("listBlogCats"))
	g.Post("/blog/categories", j(a.Op("createBlogCat")))
	g.Put("/blog/categories/{id}", j(a.Op("updateBlogCat")))
	g.Delete("/blog/categories/{id}", j(a.Op("deleteBlogCat")))
	g.Get("/blog/comments", a.API("listComments"))
	g.Delete("/blog/comments/{id}", j(a.Op("deleteComment")))
	g.Patch("/blog/comments/{id}/toggle", j(a.Op("toggleComment")))
	g.Get("/blog/stories", a.API("listStories"))
	g.Post("/blog/stories", j(a.Op("createStory")))
	g.Get("/blog/stories/{id}", a.API("showStory"))
	g.Put("/blog/stories/{id}", j(a.Op("updateStory")))
	g.Delete("/blog/stories/{id}", j(a.Op("deleteStory")))
	g.Patch("/blog/stories/{id}/toggle", j(a.Op("toggleStory")))
	g.Get("/blog/stories/{id}/pages", a.API("listPages"))
	g.Post("/blog/stories/{id}/pages", j(a.Op("createPage")))
	g.Put("/blog/stories/{id}/pages/{pageId}", j(a.Op("updatePage")))
	g.Delete("/blog/stories/{id}/pages/{pageId}", j(a.Op("deletePage")))
	g.Post("/blog/upload", a.UploadAPI("blog"))
}

// back kembali ke halaman "back" (path /admin/... saja) atau def.
func back(def string) func(*web.Context, admin.Out) string {
	return func(c *web.Context, _ admin.Out) string {
		b := c.Request.PostFormValue("back")
		if strings.HasPrefix(b, "/admin/") && web.IsLocalPath(b) && !strings.HasPrefix(b, "//") {
			return b
		}
		return def
	}
}

func adminPages(g *router.Router, a *admin.Admin) {
	to := func(p string) func(*web.Context, admin.Out) string {
		return func(*web.Context, admin.Out) string { return p }
	}
	save := func(op, form, next string) web.Handler { return a.Save(a.Op(op), a.FormOf(form), to(next)) }
	act := func(op, next string) web.Handler { return a.Act(a.Op(op), back(next)) }

	g.Get("/dashboard", a.DashboardPage).Name("admin.dashboard")
	g.Get("/dashboard/report", a.Report)

	g.Get("/products", a.ProductsPage).Name("admin.products")
	g.Get("/products/new", a.ProductForm)
	g.Get("/products/{id}/edit", a.ProductForm)
	g.Post("/products", a.Save(a.Op("createProduct"), a.FormOf("product"), back("/admin/products")))
	g.Post("/products/sync", act("syncProducts", "/admin/products"))
	g.Post("/products/{id}", a.Save(a.Op("updateProduct"), a.FormOf("product"), back("/admin/products")))
	g.Post("/products/{id}/delete", act("deleteProduct", "/admin/products"))
	g.Post("/products/{id}/priority", act("productPriority", "/admin/products"))

	g.Get("/margin", a.MarginPage).Name("admin.margin")
	g.Get("/margin/{id}/edit", a.MarginForm)
	g.Post("/margin", act("createMargin", "/admin/margin"))
	g.Post("/margin/store", act("saveStoreMargin", "/admin/margin"))
	g.Post("/margin/delete-empty", act("deleteEmptyMargins", "/admin/margin"))
	g.Post("/margin/import", act("importMargins", "/admin/margin"))
	g.Post("/margin/recalc", act("recalcMargins", "/admin/margin"))
	g.Post("/margin/categories", act("createProviderCat", "/admin/margin"))
	g.Post("/margin/categories/refresh", act("refreshProviderCats", "/admin/margin"))
	g.Post("/margin/categories/backfill", act("backfillProviderCats", "/admin/margin"))
	g.Post("/margin/categories/{id}/toggle", act("toggleProviderCat", "/admin/margin"))
	g.Post("/margin/{id}", save("updateMargin", "margin", "/admin/margin"))
	g.Post("/margin/{id}/delete", act("deleteMargin", "/admin/margin"))

	crud := func(base, name, form, create, update, del string, newForm, editForm web.Handler) {
		g.Get(base, a.Page(name))
		g.Get(base+"/new", newForm)
		g.Get(base+"/{id}/edit", editForm)
		g.Post(base, save(create, form, "/admin"+base))
		g.Post(base+"/{id}", save(update, form, "/admin"+base))
		if del != "" {
			g.Post(base+"/{id}/delete", act(del, "/admin"+base))
		}
	}
	// Layanan dulu, lalu produknya: sesudah tambah layanan langsung ke halaman produknya.
	g.Get("/services", a.Page("services"))
	g.Post("/services/auto", act("autoServices", "/admin/services"))
	g.Post("/services/tidy", act("tidyServices", "/admin/services"))
	g.Post("/services/merge", act("mergeServices", "/admin/services"))
	g.Post("/services/{id}/unmerge", act("unmergeService", "/admin/services"))
	g.Post("/services/{id}/aidipay-zona", act("aidipayZona", "/admin/services"))
	g.Get("/services/new", a.ServiceForm)
	g.Get("/services/{id}/edit", a.ServiceForm)
	g.Post("/services", a.Save(a.Op("createService"), a.FormOf("service"), a.AfterCreateService))
	g.Post("/services/{id}", save("updateService", "service", "/admin/services"))
	g.Post("/services/{id}/delete", act("deleteService", "/admin/services"))
	g.Get("/services/{id}/products", a.ServiceProductsPage)
	g.Post("/services/{id}/products", a.ToServiceProducts(a.Op("linkProducts")))
	g.Post("/services/{id}/products/remove", a.ToServiceProducts(a.Op("unlinkProducts")))
	g.Post("/payment-method/sync-tripay", act("syncTripayMethods", "/admin/payment-method"))
	g.Post("/payment-method/sync-aidipay", act("syncAidiPayMethods", "/admin/payment-method"))
	crud("/payment-method", "payment-method", "payment-method", "createMethod", "updateMethod", "deleteMethod", a.MethodForm, a.MethodForm)
	crud("/users", "users", "user", "createUser", "updateUser", "deleteUser", a.UserForm, a.UserForm)
	crud("/banners", "banners", "banner", "createBanner", "updateBanner", "deleteBanner", a.BannerForm, a.BannerForm)

	g.Get("/transaction", a.TransactionsPage).Name("admin.transaction")
	g.Get("/transaction/{id}", a.TransactionPage)
	g.Post("/transaction/{id}/retry-with-number", a.Act(a.Op("retryWithNumber"), func(c *web.Context, _ admin.Out) string {
		return "/admin/transaction/" + c.Param("id")
	}))
	g.Post("/transaction/{id}/status", a.Act(a.Op("setOrderStatus"), func(c *web.Context, _ admin.Out) string {
		return "/admin/transaction/" + c.Param("id")
	}))
	g.Post("/transaction/{id}/refund", a.Act(a.Op("markRefunded"), func(c *web.Context, _ admin.Out) string {
		return "/admin/transaction/" + c.Param("id")
	}))
	g.Post("/transaction/{id}/wa-cek-nomor", a.Act(a.Op("askBuyer"), func(c *web.Context, _ admin.Out) string {
		return "/admin/transaction/" + c.Param("id")
	}))
	g.Post("/transaction/{id}/cek-bayar", a.Act(a.Op("recheckPayment"), func(c *web.Context, _ admin.Out) string {
		return "/admin/transaction/" + c.Param("id")
	}))
	g.Post("/transaction/{id}/ganti-provider", a.Act(a.Op("switchProvider"), func(c *web.Context, _ admin.Out) string {
		return "/admin/transaction/" + c.Param("id")
	}))
	g.Post("/transaction/{id}/confirm-provider", a.Act(a.Op("confirmProvider"), func(c *web.Context, _ admin.Out) string {
		return "/admin/transaction/" + c.Param("id")
	}))

	g.Get("/monitor", a.MonitorPage).Name("admin.monitor")
	g.Get("/monitor/{orderId}", a.JobPage)
	g.Post("/monitor/{orderId}/force", act("forceRetry", "/admin/monitor"))

	g.Get("/profil-aplikasi", a.ProfilPage).Name("admin.profil")
	g.Post("/profil-aplikasi", a.SaveProfil)
	g.Post("/profil-aplikasi/saldo/sync", act("syncSaldo", "/admin/profil-aplikasi"))
	g.Post("/profil-aplikasi/saldo/sync-vip", act("syncSaldoVIP", "/admin/profil-aplikasi"))
	g.Post("/profil-aplikasi/saldo/sync-aidipay", act("syncSaldoAidiPay", "/admin/profil-aplikasi"))
	g.Post("/profil-aplikasi/gambar/ringankan", act("shrinkImages", "/admin/profil-aplikasi"))
	g.Post("/profil-aplikasi/gambar/kembalikan", act("restoreImages", "/admin/profil-aplikasi"))
	g.Get("/profile", a.ProfilePage).Name("admin.profile")
	g.Post("/profile", a.SaveProfile)
	g.Get("/notifikasi-hp", a.PushPage).Name("admin.push")
	g.Post("/notifikasi-hp", a.SavePush)
	g.Post("/notifikasi-hp/tes", a.TestPush)
	g.Post("/notifikasi-hp/hapus", a.DeletePush)
	g.Get("/keamanan", a.SecurityPage).Name("admin.security")
	g.Post("/keamanan/nyalakan", a.EnableTwoFactor)
	g.Post("/keamanan/matikan", a.DisableTwoFactor)
	g.Post("/keamanan/perangkat/{id}/cabut", a.RevokeDevice)

	g.Get("/provider-kategori", a.ProviderKategoriPage)
	g.Post("/provider-kategori", a.SaveProviderKategori)
	g.Get("/topup", a.TopupPage).Name("admin.topup")
	g.Get("/topup/{slug}", a.TopupForm)
	g.Post("/topup/{slug}", a.Topup)

	g.Get("/whatsapp", a.WhatsAppPage).Name("admin.whatsapp")
	g.Get("/whatsapp/qr.png", a.WhatsAppQR)
	g.Post("/whatsapp/pairing", act("waPairing", "/admin/whatsapp"))
	g.Post("/whatsapp/logout", act("waLogout", "/admin/whatsapp"))
	g.Post("/whatsapp/send", act("waSend", "/admin/whatsapp"))

	g.Get("/blog", a.BlogPage).Name("admin.blog")
	g.Get("/blog/penulis", a.WritersPage).Name("admin.penulis")
	g.Post("/blog/penulis", a.CreateWriter)
	g.Post("/blog/penulis/{id}/cabut", a.RevokeWriter)
	crud("/blog/articles", "blog/articles", "article", "createArticle", "updateArticle", "deleteArticle", a.ArticleForm, a.ArticleForm)
	g.Post("/blog/articles/{id}/toggle", act("toggleArticle", "/admin/blog/articles"))
	g.Get("/blog/comments", a.CommentsPage)
	g.Post("/blog/comments/{id}/toggle", act("toggleComment", "/admin/blog/comments"))
	g.Post("/blog/comments/{id}/delete", act("deleteComment", "/admin/blog/comments"))
	crud("/blog/stories", "blog/stories", "story", "createStory", "updateStory", "deleteStory", a.StoryForm, a.StoryForm)
	g.Post("/blog/stories/{id}/toggle", act("toggleStory", "/admin/blog/stories"))
	g.Get("/blog/stories/{id}/pages", a.StoryPagesPage)
	g.Post("/blog/stories/{id}/pages", a.SavePage(a.Op("createPage")))
	g.Post("/blog/stories/{id}/pages/{pageId}", a.SavePage(a.Op("updatePage")))
	g.Post("/blog/stories/{id}/pages/{pageId}/move", a.Act(a.Op("movePage"), func(c *web.Context, _ admin.Out) string {
		return "/admin/blog/stories/" + c.Param("id") + "/pages"
	}))
	g.Post("/blog/stories/{id}/pages/{pageId}/delete", a.Act(a.Op("deletePage"), func(c *web.Context, _ admin.Out) string {
		return "/admin/blog/stories/" + c.Param("id") + "/pages"
	}))
}
