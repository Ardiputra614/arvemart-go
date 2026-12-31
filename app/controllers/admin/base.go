// Package admin berisi halaman /admin dan API /api/admin, padanan
// app/admin/** dan app/api/admin/** di arvemart-nextjs. Semua rute hanya
// untuk pengguna dengan role superadmin.
//
// Setiap sumber data punya satu fungsi logika (misalnya createBanner) yang
// dipakai dua jalur: API JSON (bentuk jawaban sama dengan Next) dan form
// halaman admin (HTML dari server). Jadi aturan validasi hanya ditulis sekali.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/seo"
	"github.com/Ardiputra614/arves-go/storage"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/cachedata"
	"arvemart-go/app/controllers"
	"arvemart-go/app/models"
	"arvemart-go/app/services/cloudinary"
	"arvemart-go/app/services/gambar"
	"arvemart-go/app/services/toko"
	"arvemart-go/app/services/wa"
)

// Admin menyatukan dependensi halaman dan API admin.
type Admin struct {
	App *foundation.App
	Svc *toko.Service
	// Guard membatasi tebakan password, sama dengan yang dipakai login toko.
	Guard *auth.Guard
	// Cloud dan WA membuat klien dari env; tes bisa menggantinya.
	Cloud func() *cloudinary.Client
	WA    func() *wa.Client
	// R2 memberi disk Cloudflare R2, atau nil bila R2_* belum diatur.
	R2 func() *storage.S3
	// UploadDir menyimpan gambar saat R2 dan Cloudinary belum diatur (bawaan
	// storage/uploads, disajikan di /uploads/...), seperti public/uploads
	// di Next.
	UploadDir string
	// topups mencegah top up aplikasi terkirim dua kali.
	topups topupDedupe
}

// New membuat Admin untuk app.
func New(app *foundation.App, svc *toko.Service, guard *auth.Guard) *Admin {
	return &Admin{
		App: app, Svc: svc, Guard: guard,
		Cloud:     cloudinary.FromEnv,
		R2:        gambar.R2,
		WA:        func() *wa.Client { return wa.FromEnv(app.Logger) },
		UploadDir: gambar.UploadDir(),
	}
}

func (a *Admin) log() *slog.Logger { return a.App.Logger }

// ---- akses ----

type ctxKey struct{}

// Guard hanya meneruskan superadmin yang aktif. Tamu: halaman dialihkan ke
// /login, API dijawab 401. Pengguna lain: halaman dialihkan ke beranda
// (seperti app/admin/layout.jsx), API dijawab 403.
func Guard(api bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c := web.NewContext(nil, w, r)
			u := currentUser(c)
			deny := func(status int, msg, to string) {
				w.Header().Set("Cache-Control", "no-store")
				if api {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(status)
					_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "message": msg})
					return
				}
				http.Redirect(w, r, to, http.StatusSeeOther)
			}
			switch {
			case u == nil:
				deny(http.StatusUnauthorized, "Unauthorized", "/login")
			case !u.IsActive || !u.IsAdmin():
				deny(http.StatusForbidden, "Forbidden", "/")
			default:
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("X-Robots-Tag", "noindex, nofollow")
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
				// Setiap perubahan admin (kategori, layanan, produk, metode
				// bayar, profil, banner, ...) membuat cache tampilan basi.
				if r.Method != http.MethodGet && r.Method != http.MethodHead {
					cachedata.Bust()
				}
			}
		})
	}
}

func currentUser(c *web.Context) *models.User {
	id := auth.ID(c)
	if id == 0 {
		return nil
	}
	u, err := models.Users().Find(c.Context(), id)
	if err != nil {
		return nil
	}
	return &u
}

// me adalah admin yang sedang login (sudah dicek Guard).
func me(c *web.Context) models.User {
	if u, ok := c.Context().Value(ctxKey{}).(*models.User); ok && u != nil {
		return *u
	}
	return models.User{}
}

// ---- kesalahan ----

// Err adalah kesalahan yang ditampilkan ke admin dengan status HTTP.
type Err struct {
	Status int
	Msg    string
	Fields map[string]string // kesalahan validasi (422, ikut di JSON)
	Field  string            // field yang salah, hanya untuk form halaman
}

func (e *Err) Error() string { return e.Msg }

func fail(status int, msg string) *Err { return &Err{Status: status, Msg: msg} }

// failOn adalah fail yang juga menandai field di form halaman.
func failOn(status int, field, msg string) *Err { return &Err{Status: status, Msg: msg, Field: field} }

func notFound(msg string) *Err { return fail(http.StatusNotFound, msg) }

// invalid adalah kesalahan validasi (422), seperti unprocessable() di Next.
func invalid(fields map[string]string) *Err {
	return &Err{Status: http.StatusUnprocessableEntity, Msg: "Validasi gagal", Fields: fields}
}

func invalid1(field, msg string) *Err { return invalid(map[string]string{field: msg}) }

func asErr(err error) (*Err, bool) {
	var e *Err
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}

// ---- input ----

// Input adalah isi permintaan, dari JSON maupun form (multipart atau biasa).
type Input struct {
	toko.Body
	Files map[string]*multipart.FileHeader
	c     *web.Context
}

// read membaca body JSON atau form. Untuk form, field yang dikirim berkali-
// kali (hidden "0" lalu checkbox "1") memakai "1" jika ada.
func read(c *web.Context) *Input {
	in := &Input{Body: toko.Body{}, Files: map[string]*multipart.FileHeader{}, c: c}
	ct := c.Header("Content-Type")
	switch {
	case strings.HasPrefix(ct, "multipart/form-data"):
		if err := c.Request.ParseMultipartForm(8 << 20); err == nil && c.Request.MultipartForm != nil {
			for k, v := range c.Request.MultipartForm.Value {
				in.Body[k] = pick(v)
			}
			for k, fs := range c.Request.MultipartForm.File {
				if len(fs) > 0 && fs[0].Size > 0 {
					in.Files[k] = fs[0]
				}
			}
		}
	case strings.HasPrefix(ct, "application/x-www-form-urlencoded"):
		if err := c.Request.ParseForm(); err == nil {
			for k, v := range c.Request.PostForm {
				in.Body[k] = pick(v)
			}
		}
	default:
		raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
		if err == nil && len(raw) > 0 {
			var b toko.Body
			if json.Unmarshal(raw, &b) == nil && b != nil {
				in.Body = b
			}
		}
	}
	delete(in.Body, "_token")
	return in
}

func pick(v []string) string {
	for _, s := range v {
		if s == "1" {
			return s
		}
	}
	if len(v) == 0 {
		return ""
	}
	return v[len(v)-1]
}

// Has memberi tahu apakah field dikirim (body[f] !== undefined di Next).
func (in *Input) Has(k string) bool { _, ok := in.Body[k]; return ok }

// Raw mengambil teks tanpa dirapikan (isi HTML).
func (in *Input) Raw(k string) string {
	switch v := in.Body[k].(type) {
	case string:
		return v
	case nil:
		return ""
	}
	return in.Str(k)
}

// StrOrNil adalah teks yang dirapikan, atau nil jika kosong (strOrNull).
func (in *Input) StrOrNil(k string) any {
	if s := in.Str(k); s != "" {
		return s
	}
	return nil
}

// Truthy membaca nilai benar/salah gaya form: "0", "false", "" dan false
// berarti salah. Field yang tidak dikirim memakai def.
func (in *Input) Truthy(k string, def bool) bool {
	if !in.Has(k) {
		return def
	}
	switch v := in.Body[k].(type) {
	case nil:
		return def
	case bool:
		return v
	case float64:
		return v != 0
	case string:
		s := strings.ToLower(strings.TrimSpace(v))
		switch s {
		case "", "0", "false", "no", "off":
			return false
		}
		return true
	}
	return true
}

// IsFalse mengikuti pola Next "is_active === false || === 0 || === '0'"
// (nilai lain dianggap aktif).
func (in *Input) IsFalse(k string) bool {
	switch v := in.Body[k].(type) {
	case bool:
		return !v
	case float64:
		return v == 0
	case string:
		s := strings.TrimSpace(v)
		return s == "0" || s == "false"
	}
	return false
}

// ---- jawaban ----

// Out adalah hasil satu aksi: dipakai API (JSON) dan form (flash + redirect).
type Out struct {
	Status  int
	Message string
	Data    any
	Extra   web.Map // field tambahan di akar JSON
	NoData  bool    // jawaban API tanpa "data" (misalnya hapus)
}

// Op adalah logika satu aksi admin.
type Op func(c *web.Context, in *Input) (Out, error)

// JSON menjalankan op dan menjawab {message, data, ...} seperti Next.
func (a *Admin) JSON(op Op) web.Handler {
	return func(c *web.Context) error {
		out, err := op(c, read(c))
		if err != nil {
			return a.jsonErr(c, err)
		}
		body := web.Map{"message": out.Message}
		if !out.NoData {
			body["data"] = out.Data
		}
		for k, v := range out.Extra {
			body[k] = v
		}
		status := out.Status
		if status == 0 {
			status = http.StatusOK
		}
		return c.JSON(status, body)
	}
}

func (a *Admin) jsonErr(c *web.Context, err error) error {
	if e, ok := asErr(err); ok {
		body := web.Map{"success": false, "message": e.Msg}
		if e.Fields != nil {
			body["code"] = "VALIDATION_ERROR"
			body["errors"] = e.Fields
		}
		return c.JSON(e.Status, body)
	}
	a.log().Error("[ADMIN] "+err.Error(), "path", c.Request.URL.Path)
	return c.JSON(http.StatusInternalServerError, web.Map{"success": false, "message": "Terjadi kesalahan server"})
}

// Act menjalankan op dari tombol (hapus, toggle, sync) lalu kembali ke to
// dengan pesan sukses atau gagal.
func (a *Admin) Act(op Op, to func(c *web.Context, out Out) string) web.Handler {
	return func(c *web.Context) error {
		out, err := op(c, read(c))
		target := to(c, out)
		if err != nil {
			flashErr(c, a, err)
			return c.Redirect(target)
		}
		c.Session().Flash("status", out.Message)
		return c.Redirect(target)
	}
}

func flashErr(c *web.Context, a *Admin, err error) {
	msg := "Terjadi kesalahan server"
	if e, ok := asErr(err); ok {
		msg = e.Msg
		for _, m := range e.Fields {
			msg = m // pesan field pertama lebih jelas daripada "Validasi gagal"
			break
		}
	} else {
		a.log().Error("[ADMIN] "+err.Error(), "path", c.Request.URL.Path)
	}
	c.Session().Flash("error", msg)
}

// to mengembalikan fungsi tujuan redirect yang tetap.
func to(path string) func(*web.Context, Out) string {
	return func(*web.Context, Out) string { return path }
}

// ---- halaman ----

// render menampilkan halaman admin dengan layout admin.
func (a *Admin) render(c *web.Context, view, title string, data web.Map) error {
	if data == nil {
		data = web.Map{}
	}
	u := me(c)
	profil := models.Profil(c.Context())
	data["Title"] = title + " - Admin " + profil.ApplicationName
	data["SEO"] = seo.Meta{Title: title + " - Admin " + profil.ApplicationName, NoIndex: true}
	data["Me"] = u
	data["Initial"] = initial(u.Name)
	data["Nav"] = navFor(c.Request.URL.Path)
	data["Profil"] = profil
	if _, ok := data["Errors"]; !ok {
		data["Errors"] = map[string]string{}
	}
	return c.View(view, data)
}

func initial(name string) string {
	for _, r := range strings.TrimSpace(name) {
		return strings.ToUpper(string(r))
	}
	return "A"
}

// NavItem adalah satu menu admin (urutan sama dengan layout.jsx).
type NavItem struct {
	Href, Label, Icon string
	Active            bool
}

var navItems = []NavItem{
	{"/admin/dashboard", "Dashboard", "home", false},
	{"/admin/banners", "Banner", "panel", false},
	{"/admin/payment-method", "Payment Method", "card", false},
	{"/admin/transaction", "Transaction", "cart", false},
	{"/admin/categories", "Category", "folder", false},
	{"/admin/products", "Products", "package", false},
	{"/admin/margin", "Margin", "percent", false},
	{"/admin/services", "Service", "settings", false},
	{"/admin/users", "Users", "users", false},
	{"/admin/whatsapp", "WhatsApp Engine", "message", false},
	{"/admin/notifikasi-hp", "Notifikasi HP", "message", false},
	{"/admin/profil-aplikasi", "Profil Aplikasi", "user", false},
	{"/admin/faq", "FAQ", "help", false},
	{"/admin/providers", "Providers", "box", false},
	{"/admin/provider-kategori", "Provider per kategori", "percent", false},
	{"/admin/vouchers", "Voucher", "ticket", false},
	{"/admin/reviews", "Ulasan", "chat", false},
	{"/admin/topup", "Top up", "wallet", false},
	{"/admin/blog", "Blog", "feather", false},
	{"/admin/blog/categories", "Kategori blog", "folder", false},
	{"/admin/blog/comments", "Komentar", "chat", false},
	{"/admin/monitor", "Monitor Provider", "chart", false},
}

func navFor(path string) []NavItem {
	out := make([]NavItem, len(navItems))
	best := -1
	for i, n := range navItems {
		out[i] = n
		if path == n.Href || strings.HasPrefix(path, n.Href+"/") {
			if best < 0 || len(n.Href) > len(navItems[best].Href) {
				best = i
			}
		}
	}
	if best >= 0 {
		out[best].Active = true
	}
	return out
}

// ---- pembantu kecil ----

// tanggal memformat waktu dalam WIB, misalnya "20 Des 2026 14.05".
func tanggal(t any) string {
	switch v := t.(type) {
	case time.Time:
		return controllers.TanggalID(v, toko.Jakarta, true)
	case *time.Time:
		if v != nil {
			return controllers.TanggalID(*v, toko.Jakarta, true)
		}
	}
	return "-"
}

func idParam(c *web.Context, name string) int64 {
	n, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func atoi(s string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return n
}

func clamp(n, lo, hi int) int { return max(lo, min(hi, n)) }

// toMap mengubah struct menjadi map JSON supaya bisa ditambah field lain.
func toMap(v any) map[string]any {
	raw, _ := json.Marshal(v)
	m := map[string]any{}
	_ = json.Unmarshal(raw, &m)
	return m
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// query menyusun query string dari pasangan nama dan nilai (yang kosong dibuang).
func query(base string, vals url.Values) string {
	for k, v := range vals {
		if len(v) == 0 || v[0] == "" {
			delete(vals, k)
		}
	}
	if len(vals) == 0 {
		return base
	}
	return base + "?" + vals.Encode()
}
