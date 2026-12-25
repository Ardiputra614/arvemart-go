package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/cloudinary"
)

// ---- pembantu tes admin ----

// loginAs membuat akun dengan role lalu login; mengembalikan klien dan user.
func loginAs(t *testing.T, e *tokoEnv, email, role string) (*arvestest.Client, models.User) {
	t.Helper()
	u := makeUser(t, e.app, email, "rahasia1", true, true)
	if role != models.RoleUser {
		if _, err := models.Users().Where("id", u.ID).Update(context.Background(), map[string]any{"role": role}); err != nil {
			t.Fatal(err)
		}
		u.Role = role
	}
	c := arvestest.New(t, routesHandler(e.app))
	c.Post("/login", arvestest.Form{"email": email, "password": "rahasia1"}).AssertStatus(303)
	return c, u
}

func adminClient(t *testing.T, e *tokoEnv) (*arvestest.Client, models.User) {
	t.Helper()
	c, u := loginAs(t, e, "admin@toko.id", models.RoleSuperadmin)
	c.Get("/admin/dashboard").AssertOK()
	return c, u
}

var csrfRe = regexp.MustCompile(`name="csrf-token" content="([^"]+)"`)

func csrfToken(t *testing.T, c *arvestest.Client) string {
	t.Helper()
	m := csrfRe.FindStringSubmatch(c.Get("/admin/dashboard").Body)
	if m == nil {
		t.Fatal("token CSRF tidak ditemukan")
	}
	return m[1]
}

// multipartReq mengirim form multipart (dengan file) seperti form browser.
func multipartReq(t *testing.T, c *arvestest.Client, method, path string, fields map[string]string, files map[string][]byte, jsonAccept bool) *arvestest.Response {
	t.Helper()
	token := csrfToken(t, c)
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	for k, data := range files {
		part, _ := w.CreateFormFile(k, k+".png")
		_, _ = part.Write(data)
	}
	_ = w.Close()
	req := httptest.NewRequest(method, path, &b)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("X-CSRF-Token", token)
	if jsonAccept {
		req.Header.Set("Accept", "application/json")
	}
	return c.Do(req)
}

// pngBytes adalah PNG 1x1 yang valid.
var pngBytes = []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0x0d, 'I', 'H', 'D', 'R', 0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0, 0x1f, 0x15, 0xc4,
	0x89, 0, 0, 0, 0x0a, 'I', 'D', 'A', 'T', 0x78, 0x9c, 0x63, 0, 1, 0, 0, 5, 0, 1, 0x0d, 0x0a, 0x2d, 0xb4, 0, 0, 0, 0, 'I', 'E', 'N', 'D', 0xae, 0x42, 0x60, 0x82}

// fakeCloud meniru Upload API Cloudinary.
type fakeCloud struct {
	mu        sync.Mutex
	srv       *httptest.Server
	uploads   []string // folder
	destroyed []string // public_id
	n         int
}

func newFakeCloud(t *testing.T) *fakeCloud {
	f := &fakeCloud{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseMultipartForm(8 << 20)
		params := map[string]string{}
		for _, k := range []string{"folder", "overwrite", "use_filename", "unique_filename", "timestamp", "public_id"} {
			if v := r.FormValue(k); v != "" {
				params[k] = v
			}
		}
		if r.FormValue("api_key") != "CKEY" || r.FormValue("signature") != cloudinary.Sign(params, "CSECRET") {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":{"message":"Invalid Signature"}}`))
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/toko/image/upload":
			f.n++
			f.uploads = append(f.uploads, params["folder"])
			pid := fmt.Sprintf("%s/img%d", params["folder"], f.n)
			_ = json.NewEncoder(w).Encode(map[string]string{"secure_url": "https://res.cloudinary.com/toko/image/upload/v1/" + pid + ".png", "public_id": pid})
		case "/toko/image/destroy":
			f.destroyed = append(f.destroyed, params["public_id"])
			_, _ = w.Write([]byte(`{"result":"ok"}`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.srv.Close)
	t.Setenv("CLOUDINARY_CLOUD_NAME", "toko")
	t.Setenv("CLOUDINARY_API_KEY", "CKEY")
	t.Setenv("CLOUDINARY_API_SECRET", "CSECRET")
	t.Setenv("CLOUDINARY_API_URL", f.srv.URL)
	return f
}

func (f *fakeCloud) state() ([]string, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.uploads...), append([]string(nil), f.destroyed...)
}

func jsonMap(t *testing.T, r *arvestest.Response) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(r.Body), &m); err != nil {
		t.Fatalf("bukan JSON (%d): %s", r.Code, r.Body)
	}
	return m
}

func count[T any](t *testing.T, e *tokoEnv) int64 {
	t.Helper()
	n, err := database.For[T](e.app.DB).WithTrashed().Count(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// ---- akses ----

// Semua rute /admin dan /api/admin yang terdaftar menolak tamu, pengguna
// biasa dan superadmin yang nonaktif, tanpa mengubah data.
func TestAdminRoutesRejectGuestsAndUsers(t *testing.T) {
	e := setupToko(t)
	e.seed(t)
	user, _ := loginAs(t, e, "biasa@toko.id", models.RoleUser)
	user.Get("/")
	off, offUser := loginAs(t, e, "mati@toko.id", models.RoleSuperadmin)
	off.Get("/")
	if _, err := models.Users().Where("id", offUser.ID).Update(context.Background(), map[string]any{"is_active": false}); err != nil {
		t.Fatal(err)
	}
	guest := arvestest.New(t, routesHandler(e.app))
	guest.Get("/")

	before := []int64{count[models.User](t, e), count[models.Product](t, e), count[models.Banner](t, e), count[models.AuditLog](t, e), count[models.Transaction](t, e)}
	params := strings.NewReplacer("{id}", "1", "{slug}", "mobile-legends", "{orderId}", "1", "{pageId}", "1", "*", "x.png")
	n := 0
	for _, rt := range e.app.Router.Routes() {
		api := strings.HasPrefix(rt.Pattern, "/api/admin")
		if !api && !strings.HasPrefix(rt.Pattern, "/admin") {
			continue
		}
		n++
		path := params.Replace(rt.Pattern)
		for _, who := range []struct {
			name string
			c    *arvestest.Client
			want int
			to   string
		}{{"tamu", guest, 401, "/login"}, {"user", user, 403, "/"}, {"admin nonaktif", off, 403, "/"}} {
			var r *arvestest.Response
			if rt.Method == "GET" {
				r = who.c.Get(path)
			} else {
				r = who.c.JSON(rt.Method, path, map[string]any{"name": "x", "title": "x", "id": 1})
			}
			if api {
				if r.Code != who.want || !strings.Contains(r.Body, `"success":false`) {
					t.Errorf("%s %s %s: status %d %s", who.name, rt.Method, path, r.Code, r.Body)
				}
				continue
			}
			if rt.Method == "GET" {
				if r.Code != 303 || r.Header.Get("Location") != who.to {
					t.Errorf("%s GET %s: status %d ke %q", who.name, path, r.Code, r.Header.Get("Location"))
				}
			} else if r.Code != 303 && r.Code != 401 && r.Code != 403 {
				t.Errorf("%s %s %s: status %d", who.name, rt.Method, path, r.Code)
			}
		}
	}
	if n < 150 {
		t.Fatalf("rute admin yang dicek hanya %d", n)
	}
	after := []int64{count[models.User](t, e), count[models.Product](t, e), count[models.Banner](t, e), count[models.AuditLog](t, e), count[models.Transaction](t, e)}
	if fmt.Sprint(before) != fmt.Sprint(after) {
		t.Fatalf("data berubah oleh pengguna tanpa hak: %v -> %v", before, after)
	}
	// Halaman admin selalu noindex dan tidak di-cache.
	c, _ := adminClient(t, e)
	r := c.Get("/admin/dashboard").AssertOK().AssertSee("noindex", "Dashboard", "AdminPanel")
	if !strings.Contains(r.Header.Get("Cache-Control"), "no-store") {
		t.Fatalf("Cache-Control = %q", r.Header.Get("Cache-Control"))
	}
	c.Get("/admin").AssertRedirect("/admin/dashboard")
	guest.Get("/robots.txt").AssertOK()
}

// Semua halaman GET admin tampil tanpa error untuk superadmin.
func TestAdminPagesRender(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	tr := e.paidTx(t, s, "08123")
	c, _ := adminClient(t, e)
	wa := newFakeGateway(t)
	_ = wa
	ctx := context.Background()
	art := models.BlogArticle{Title: "Halo", Slug: "halo", Content: "<p>isi <script>alert(1)</script></p>", CategoryID: 1, AuthorName: "Admin", Status: "draft"}
	cat := models.BlogCategory{Name: "Tips", Slug: "tips", Type: "both", IsActive: true}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(database.For[models.BlogCategory](e.app.DB).Create(ctx, &cat))
	art.CategoryID = cat.ID
	must(database.For[models.BlogArticle](e.app.DB).Create(ctx, &art))
	story := models.BlogStory{Title: "Kisah", Slug: "kisah", CategoryID: cat.ID, AuthorName: "Admin", Status: "published"}
	must(database.For[models.BlogStory](e.app.DB).Create(ctx, &story))
	pages := map[string]string{
		"/admin/dashboard": "Transaksi Terbaru", "/admin/products": "Product Management", "/admin/products/new": "Create Product",
		fmt.Sprintf("/admin/products/%d/edit", s.diamond.ID): "86 Diamonds", "/admin/margin": "Margin Produk",
		"/admin/services": "Mobile Legends", "/admin/services/new": "Tambah Service", fmt.Sprintf("/admin/services/%d/edit", s.svc.ID): "mobile-legends",
		"/admin/categories": "Games", "/admin/categories/create": "Tambah kategori", "/admin/providers": "vipreseller", "/admin/providers/create": "Tambah provider",
		"/admin/payment-method": "QRIS", "/admin/payment-method/new": "Kode metode", "/admin/users": "admin@toko.id", "/admin/users/new": "Tambah User",
		"/admin/transaction": tr.OrderID, "/admin/transaction/" + tr.OrderID: "Detail Transaksi", "/admin/vouchers": "Voucher", "/admin/vouchers/create": "Tipe diskon",
		"/admin/reviews": "Ulasan", "/admin/banners": "Banner", "/admin/banners/new": "Gambar", "/admin/faq": "FAQ", "/admin/faq/create": "Pertanyaan",
		"/admin/profil-aplikasi": "Syarat &amp; Ketentuan", "/admin/profile": "Password saat ini", "/admin/monitor": "Job Monitor",
		"/admin/monitor?tab=stats": "Retry Statistics", "/admin/monitor?tab=retry": "Retry Jobs", "/admin/monitor/" + tr.OrderID: "Job Details",
		"/admin/whatsapp": "Status perangkat", "/admin/topup": "Mobile Legends", "/admin/topup/mobile-legends": "86 Diamonds",
		"/admin/blog": "Blog Management", "/admin/blog/articles": "Halo", "/admin/blog/articles/new": "Tulis Artikel",
		fmt.Sprintf("/admin/blog/articles/%d/edit", art.ID): "Edit Artikel", "/admin/blog/categories": "Tips", "/admin/blog/categories/create": "Dipakai untuk",
		"/admin/blog/comments": "Komentar", "/admin/blog/stories": "Kisah", "/admin/blog/stories/new": "Tulis Cerita",
		fmt.Sprintf("/admin/blog/stories/%d/pages", story.ID): "Kelola Halaman",
	}
	for path, want := range pages {
		r := c.Get(path)
		if r.Code != 200 || !strings.Contains(r.Body, want) {
			t.Errorf("GET %s: %d, tidak ada %q", path, r.Code, want)
		}
	}
	// Isi HTML admin ditampilkan setelah dibersihkan.
	r := c.Get(fmt.Sprintf("/admin/blog/articles/%d/edit", art.ID))
	if strings.Contains(r.Body, "<script>alert(1)") {
		t.Fatal("script dari isi artikel ikut dirender")
	}
	// Halaman panel dan halaman sendiri memakai menu yang sama.
	c.Get("/admin/faq").AssertSee(`href="/admin/transaction"`, `href="/admin/blog/categories"`, `action="/logout"`)
	c.Post(fmt.Sprintf("/admin/blog/categories/%d/delete", cat.ID), nil).AssertRedirect("/admin/blog/categories")
	c.Get("/admin/blog/categories").AssertSee("Kategori masih dipakai 1 artikel dan 1 cerita", "Tips")
	c.Get("/admin/products/999999/edit").AssertStatus(404)
	c.Get("/admin/topup/tidak-ada").AssertStatus(404)
	c.Get("/admin/transaction/ORD-TIDAKADA").AssertStatus(404)
}

// fakeGateway meniru API wa-gateway untuk halaman WhatsApp.
type fakeGateway struct {
	mu      sync.Mutex
	srv     *httptest.Server
	state   string
	sent    []map[string]string
	pairing string
	logout  int
}

func newFakeGateway(t *testing.T) *fakeGateway {
	f := &fakeGateway{state: "qr"}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer WAKEY" {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		switch {
		case r.URL.Path == "/api/status":
			me := `null`
			if f.state == "open" {
				me = `{"id":"628111:1@s.whatsapp.net","phone":"628111","name":"Toko"}`
			}
			fmt.Fprintf(w, `{"whatsapp":{"state":%q,"me":%s,"hasQr":%t,"pairingCode":null},"queue":{"pausedReason":null,"ratePerMinute":20,"ratePerDay":1000,"sentLast24h":3,"counts":{"sent":3}}}`, f.state, me, f.state == "qr")
		case r.URL.Path == "/api/qr":
			if f.state != "qr" {
				w.WriteHeader(404)
				_, _ = w.Write([]byte(`{"error":"no qr"}`))
				return
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		case r.URL.Path == "/api/pairing-code":
			var b map[string]string
			_ = json.NewDecoder(r.Body).Decode(&b)
			f.pairing = b["phone"]
			_, _ = w.Write([]byte(`{"code":"ABCD1234"}`))
		case r.URL.Path == "/api/logout":
			f.logout++
			_, _ = w.Write([]byte(`{"ok":true}`))
		case r.URL.Path == "/api/messages" && r.Method == "POST":
			var b map[string]string
			_ = json.NewDecoder(r.Body).Decode(&b)
			f.sent = append(f.sent, b)
			w.WriteHeader(202)
			fmt.Fprintf(w, `{"message":{"id":"m1","to":%q,"type":"text","content":{"text":%q},"status":"queued","attempts":0},"duplicate":false}`, b["to"], b["text"])
		case r.URL.Path == "/api/messages":
			_, _ = w.Write([]byte(`{"messages":[{"id":"m0","to":"628123","type":"text","content":{"text":"Pembayaran diterima <b>x</b>"},"status":"sent","attempts":1,"createdAt":"2026-12-20T01:00:00Z"}]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.srv.Close)
	t.Setenv("WA_GATEWAY_URL", f.srv.URL)
	t.Setenv("WA_GATEWAY_KEY", "WAKEY")
	return f
}
