package admin

import (
	"fmt"

	"github.com/Ardiputra614/arves-go/web"
)

// Daftar aksi supaya routes/admin.go bisa memakai logika yang sama untuk
// API JSON dan form halaman. Nama yang salah membuat aplikasi berhenti
// saat start (ketahuan di tes), bukan saat dipakai.

func (a *Admin) ops() map[string]Op {
	return map[string]Op{
		"createProduct": a.createProduct, "updateProduct": a.updateProduct, "deleteProduct": a.deleteProduct,
		"productPriority": a.productPriority, "syncProducts": a.syncProducts,
		"createMargin": a.createMargin, "updateMargin": a.updateMargin, "deleteMargin": a.deleteMargin,
		"importMargins": a.importMargins, "recalcMargins": a.recalcMargins, "saveStoreMargin": a.saveStoreMargin, "deleteEmptyMargins": a.deleteEmptyMargins,
		"createProviderCat": a.createProviderCat, "refreshProviderCats": a.refreshProviderCats,
		"backfillProviderCats": a.backfillProviderCats, "toggleProviderCat": a.toggleProviderCat,
		"autoServices": a.autoServices, "tidyServices": a.tidyServices, "mergeServices": a.mergeServices, "unmergeService": a.unmergeService, "aidipayZona": a.aidipayZona, "linkProducts": a.linkProducts, "unlinkProducts": a.unlinkProducts,
		"createService": a.createService, "updateService": a.updateService, "deleteService": a.deleteService,
		"createCategory": a.createCategory, "updateCategory": a.updateCategory, "deleteCategory": a.deleteCategory,
		"createProvider": a.createProvider, "updateProvider": a.updateProvider, "deleteProvider": a.deleteProvider, "toggleProvider": a.toggleProvider,
		"syncTripayMethods":  a.syncTripayMethods,
		"syncAidiPayMethods": a.syncAidiPayMethods,
		"createMethod":       a.createMethod, "updateMethod": a.updateMethod, "deleteMethod": a.deleteMethod,
		"createUser": a.createUser, "updateUser": a.updateUser, "deleteUser": a.deleteUser,
		"createVoucher": a.createVoucher, "updateVoucher": a.updateVoucher, "deleteVoucher": a.deleteVoucher,
		"createBanner": a.createBanner, "updateBanner": a.updateBanner, "deleteBanner": a.deleteBanner,
		"createFaq": a.createFaq, "updateFaq": a.updateFaq, "deleteFaq": a.deleteFaq,
		"forceRetry": a.forceRetry, "retryWithNumber": a.retryWithNumber, "confirmProvider": a.confirmProvider,
		"writerCreate": a.writerCreate, "writerUpdate": a.writerUpdate,
		"setOrderStatus": a.setOrderStatus, "recheckPayment": a.recheckPayment, "markRefunded": a.markRefunded, "askBuyer": a.askBuyer,
		"switchProvider": a.switchProvider,
		"createProfil":   a.createProfil, "updateProfil": a.updateProfil,
		"syncSaldo": a.syncSaldo(false), "syncSaldoVIP": a.syncSaldo(true), "syncSaldoAidiPay": a.syncSaldoAidiPay,
		"shrinkImages": a.shrinkImages, "restoreImages": a.restoreImages,
		"appToggleProduct": a.appToggleProduct,
		"appUpdateMargin":  a.appUpdateMargin,
		"createArticle":    a.createArticle, "updateArticle": a.updateArticle, "deleteArticle": a.deleteArticle, "toggleArticle": a.toggleArticle,
		"createBlogCat": a.createBlogCat, "updateBlogCat": a.updateBlogCat, "deleteBlogCat": a.deleteBlogCat,
		"deleteComment": a.deleteComment, "toggleComment": a.toggleComment,
		"createStory": a.createStory, "updateStory": a.updateStory, "deleteStory": a.deleteStory, "toggleStory": a.toggleStory,
		"createPage": a.createPage, "updatePage": a.updatePage, "deletePage": a.deletePage, "movePage": a.movePage,
		"waPairing": a.waPairing, "waLogout": a.waLogout, "waSend": a.waSend,
	}
}

func (a *Admin) reads() map[string]func(*web.Context) (Out, error) {
	return map[string]func(*web.Context) (Out, error){
		"recentTransactions": a.recentTransactions, "listProducts": a.listProducts, "listMargins": a.listMargins,
		"listProviderCats": a.listProviderCats, "listServices": a.listServices, "listCategories": a.listCategories,
		"listProviders": a.listProviders, "listMethods": a.listMethods, "listTransactions": a.listTransactions,
		"writerCategories": a.writerCategories, "writerArticles": a.writerArticles, "writerShow": a.writerShow,
		"showTransaction": a.showTransaction, "listVouchers": a.listVouchers, "listBanners": a.listBanners,
		"listFaqs": a.listFaqs, "listPendingJobs": a.listPendingJobs, "listRetryJobs": a.listRetryJobs,
		"monitorSummary": a.monitorSummary, "showJob": a.showJob, "showProfil": a.showProfil,
		"listArticles": a.listArticles, "listBlogCats": a.listBlogCats, "listComments": a.listComments,
		"listStories": a.listStories, "showStory": a.showStory, "listPages": a.listPages,
		"appListArticles": a.appListArticles, "appShowArticle": a.appShowArticle,
	}
}

func (a *Admin) forms() map[string]func(*web.Context) (Form, error) {
	return map[string]func(*web.Context) (Form, error){
		"product": a.productForm, "margin": a.marginForm, "service": a.serviceForm,
		"payment-method": a.methodForm, "user": a.userForm,
		"banner": a.bannerForm, "article": a.articleForm, "story": a.storyForm,
	}
}

func (a *Admin) pages() map[string]web.Handler {
	return map[string]web.Handler{
		"services":       a.ServicesPage,
		"payment-method": a.PaymentMethodsPage, "users": a.UsersPage,
		"banners": a.BannersPage, "blog/articles": a.ArticlesPage,
		"blog/stories": a.StoriesPage,
	}
}

func must[T any](m map[string]T, kind, name string) T {
	v, ok := m[name]
	if !ok {
		panic(fmt.Sprintf("admin: %s %q tidak terdaftar", kind, name))
	}
	return v
}

// Op mengambil aksi berdasarkan nama.
func (a *Admin) Op(name string) Op { return must(a.ops(), "aksi", name) }

// API membuat handler GET JSON dari bacaan berdasarkan nama.
func (a *Admin) API(name string) web.Handler { return a.get(must(a.reads(), "bacaan", name)) }

// FormOf mengambil pembuat form berdasarkan nama.
func (a *Admin) FormOf(name string) func(*web.Context) (Form, error) {
	return must(a.forms(), "form", name)
}

// Page mengambil halaman daftar berdasarkan nama.
func (a *Admin) Page(name string) web.Handler { return must(a.pages(), "halaman", name) }

// UploadAPI: POST /api/admin/upload (folder branding) dan
// /api/admin/blog/upload (folder blog).
func (a *Admin) UploadAPI(folder string) web.Handler {
	if folder == "blog" {
		return a.uploadAPI("blog", "cover_image", "image", "file", "logo")
	}
	return a.uploadAPI(folder, "logo", "file", "image")
}
