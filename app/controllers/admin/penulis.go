package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/secure"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/sanitasi"
	"arvemart-go/app/services/toko"
)

// Akun penulis blog, untuk diserahkan ke orang atau AI: masuk hanya dengan
// token Bearer yang bisa dicabut, hanya menulis artikel, hasilnya selalu draf
// yang diterbitkan pemilik. Perannya bukan admin, jadi semua halaman dan API
// lain menolaknya.

const (
	// WriterScope adalah satu-satunya hak token penulis.
	WriterScope    = "blog:write"
	writerTokenTTL = 365 * 24 * time.Hour
	writerMaxBody  = 200_000 // byte isi artikel

	AuditWriterCreate  = "blog.writer_create"
	AuditWriterRevoke  = "blog.writer_revoke"
	AuditWriterArticle = "blog.writer_article"
)

// WriterGuard hanya meneruskan akun penulis yang aktif. Pasang setelah
// auth.Bearer dan TokenOnly.
func WriterGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := web.NewContext(nil, w, r)
		u := currentUser(c)
		w.Header().Set("Cache-Control", "no-store")
		if u == nil || !u.IsActive || u.Role != models.RoleWriter {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "message": "Forbidden"})
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	})
}

// ---- halaman pemilik ----

type writerRow struct {
	ID                  int64
	Name, Used, Expires string
	Drafts, AllArticles int64
}

func (a *Admin) writersPage(c *web.Context, msg, token string) error {
	ctx := c.Context()
	users, err := a.users().Where("role", models.RoleWriter).Where("is_active", true).OrderBy("-id").Limit(50).Get(ctx)
	if err != nil {
		return err
	}
	rows := []writerRow{}
	for _, u := range users {
		tokens, err := auth.Tokens(ctx, a.App.DB, u.ID)
		if err != nil {
			return err
		}
		if len(tokens) == 0 {
			continue
		}
		t := tokens[0]
		row := writerRow{ID: u.ID, Name: u.Name, Used: "belum pernah", Expires: "-"}
		if t.LastUsedAt != nil {
			row.Used = waktuSingkat(*t.LastUsedAt)
		}
		if t.ExpiresAt != nil {
			row.Expires = waktuSingkat(*t.ExpiresAt)
		}
		if row.AllArticles, err = a.articles().Where("writer_id", u.ID).Count(ctx); err != nil {
			return err
		}
		if row.Drafts, err = a.articles().Where("writer_id", u.ID).Where("status", "draft").Count(ctx); err != nil {
			return err
		}
		rows = append(rows, row)
	}
	return a.render(c, "admin/penulis", "Akun penulis", web.Map{"Writers": rows, "Error": msg, "NewToken": token,
		"BaseURL": strings.TrimRight(a.App.Config.URL, "/")})
}

func waktuSingkat(t time.Time) string { return t.In(toko.Jakarta).Format("02 Jan 2006 15:04") }

// WritersPage: GET /admin/blog/penulis.
func (a *Admin) WritersPage(c *web.Context) error { return a.writersPage(c, "", "") }

// CreateWriter: POST /admin/blog/penulis. Token ditampilkan sekali di
// halaman jawaban, tidak disimpan di mana pun selain hash-nya.
func (a *Admin) CreateWriter(c *web.Context) error {
	in, ctx := read(c), c.Context()
	name := strings.TrimSpace(sanitasi.Teks(in.Str("name"), 100))
	if len([]rune(name)) < 3 {
		return a.writersPage(c, "Isi nama penulis, minimal 3 huruf", "")
	}
	if err := a.cekPassword(c, in.Raw("password")); err != nil {
		msg := "Password salah"
		if e, ok := asErr(err); ok {
			msg = e.Msg
		}
		return a.writersPage(c, msg, "")
	}
	hash, err := auth.Hash(secure.RandomToken(32))
	if err != nil {
		return err
	}
	// Alamat .invalid tidak pernah bisa menerima email, jadi akun ini tidak
	// bisa direbut lewat lupa password.
	u := models.User{Name: name, Email: "penulis-" + strings.ToLower(secure.RandomToken(9)) + "@penulis.invalid",
		NoHp: "-", Password: hash, Role: models.RoleWriter, IsActive: true, EmailVerified: true}
	if err := a.users().Create(ctx, &u); err != nil {
		return err
	}
	token, err := auth.IssueTokenWith(ctx, a.App.DB, u.ID, auth.TokenOptions{Name: name, TTL: writerTokenTTL, Scopes: []string{WriterScope}})
	if err != nil {
		return err
	}
	a.audit(c, AuditWriterCreate, "user", u.ID, nil, nil, web.Map{"nama": name})
	return a.writersPage(c, "", token)
}

// RevokeWriter: POST /admin/blog/penulis/{id}/cabut. Tokennya mati seketika
// dan akunnya dinonaktifkan; artikelnya tetap ada.
func (a *Admin) RevokeWriter(c *web.Context) error {
	ctx := c.Context()
	u, err := a.users().Where("id", idParam(c, "id")).Where("role", models.RoleWriter).First(ctx)
	if err != nil {
		return web.Abort(http.StatusNotFound, "Akun penulis tidak ditemukan")
	}
	if _, err := auth.RevokeTokens(ctx, a.App.DB, u.ID); err != nil {
		return err
	}
	if _, err := a.users().Where("id", u.ID).Update(ctx, map[string]any{"is_active": false}); err != nil {
		return err
	}
	a.audit(c, AuditWriterRevoke, "user", u.ID, nil, nil, web.Map{"nama": u.Name})
	c.Session().Flash("status", "Akses "+u.Name+" dicabut")
	return c.Redirect("/admin/blog/penulis")
}

// ---- API penulis ----

func writerArticle(r models.BlogArticle, withContent bool) map[string]any {
	m := map[string]any{"id": r.ID, "title": r.Title, "slug": r.Slug, "status": r.Status, "category_id": r.CategoryID,
		"created_at": r.CreatedAt, "updated_at": r.UpdatedAt}
	if withContent {
		m["content"], m["excerpt"], m["cover_image"] = r.Content, r.Excerpt, r.CoverImage
		m["meta_title"], m["meta_desc"], m["author_name"] = r.MetaTitle, r.MetaDesc, r.AuthorName
	}
	return m
}

func (a *Admin) writerCategories(c *web.Context) (Out, error) {
	rows, err := a.blogCats().Where("is_active", true).WhereIn("type", "both", "article").OrderBy("order").OrderBy("id").Get(c.Context())
	if err != nil {
		return Out{}, err
	}
	data := []map[string]any{}
	for _, r := range rows {
		data = append(data, map[string]any{"id": r.ID, "name": r.Name})
	}
	return Out{Message: "Berhasil", Data: data}, nil
}

func (a *Admin) writerArticles(c *web.Context) (Out, error) {
	rows, err := a.articles().Where("writer_id", me(c).ID).OrderBy("-id").Limit(100).Get(c.Context())
	if err != nil {
		return Out{}, err
	}
	data := []map[string]any{}
	for _, r := range rows {
		data = append(data, writerArticle(r, false))
	}
	return Out{Message: "Berhasil", Data: data}, nil
}

// ownArticle: artikel milik penulis ini. Milik orang lain sama dengan tidak ada.
func (a *Admin) ownArticle(c *web.Context) (models.BlogArticle, error) {
	return find(c.Context(), a.articles().Where("writer_id", me(c).ID), idParam(c, "id"), "Artikel tidak ditemukan")
}

func (a *Admin) writerShow(c *web.Context) (Out, error) {
	r, err := a.ownArticle(c)
	if err != nil {
		return Out{}, err
	}
	return Out{Message: "Berhasil", Data: writerArticle(r, true)}, nil
}

// writerValues memeriksa dan membersihkan isian yang dikirim. Isian lain
// (status, unggulan, tanggal terbit) diabaikan: itu urusan pemilik.
func (a *Admin) writerValues(c *web.Context, in *Input, create bool) (map[string]any, error) {
	vals, errs := map[string]any{}, map[string]string{}
	text := func(field, label string, max int) (string, bool) {
		if !in.Has(field) {
			return "", false
		}
		s := strings.TrimSpace(in.Str(field))
		if len(s) > max {
			errs[field] = label + " terlalu panjang"
			return "", false
		}
		return strings.TrimSpace(sanitasi.Teks(s, max)), true
	}
	if t, ok := text("title", "Judul", 255); ok {
		vals["title"] = t
	}
	if create && vals["title"] == nil || vals["title"] == "" {
		errs["title"] = "Judul wajib diisi (maksimal 255 karakter)"
	}
	if in.Has("content") {
		raw := strings.TrimSpace(in.Raw("content"))
		if len(raw) > writerMaxBody {
			errs["content"] = "Konten terlalu panjang"
		} else {
			// Dibersihkan sebelum disimpan: isinya dari luar.
			vals["content"] = strings.TrimSpace(sanitasi.HTML(raw))
		}
	}
	if create && vals["content"] == nil || vals["content"] == "" {
		if errs["content"] == "" {
			errs["content"] = "Konten wajib diisi"
		}
	}
	if in.Has("category_id") || create {
		id := in.Int("category_id")
		n, err := a.blogCats().Where("id", id).Where("is_active", true).WhereIn("type", "both", "article").Count(c.Context())
		if err != nil {
			return nil, err
		}
		if n == 0 {
			errs["category_id"] = "Pilih kategori artikel yang aktif (lihat /api/penulis/kategori)"
		}
		vals["category_id"] = id
	}
	for _, f := range []struct {
		name, label string
		max         int
	}{{"excerpt", "Ringkasan", 500}, {"meta_title", "Meta title", 255}, {"meta_desc", "Meta description", 500}} {
		if s, ok := text(f.name, f.label, f.max); ok {
			vals[f.name] = nilIfEmpty(s)
		}
	}
	if in.Has("cover_image") {
		u := in.Str("cover_image")
		if u != "" && (checkLink(u) != nil || !strings.HasPrefix(strings.ToLower(u), "https://")) {
			errs["cover_image"] = "URL gambar harus diawali https://"
		}
		vals["cover_image"] = nilIfEmpty(u)
	}
	if len(errs) > 0 {
		return nil, invalid(errs)
	}
	return vals, nil
}

func (a *Admin) writerCreate(c *web.Context, in *Input) (Out, error) {
	vals, err := a.writerValues(c, in, true)
	if err != nil {
		return Out{}, err
	}
	ctx, u := c.Context(), me(c)
	base := slugFrom(vals["title"].(string))
	if base == "" {
		base = "artikel"
	}
	if len(base) > 200 {
		base = base[:200]
	}
	slug := base
	for i := 2; ; i++ {
		n, err := a.articles().WithTrashed().Where("slug", slug).Count(ctx)
		if err != nil {
			return Out{}, err
		}
		if n == 0 {
			break
		}
		slug = base + "-" + i64(int64(i))
	}
	r := models.BlogArticle{Title: vals["title"].(string), Slug: slug, Content: vals["content"].(string),
		CategoryID: vals["category_id"].(int64), AuthorName: u.Name, Status: "draft", WriterID: &u.ID}
	r.Excerpt, r.MetaTitle, r.MetaDesc, r.CoverImage = strp(vals["excerpt"]), strp(vals["meta_title"]), strp(vals["meta_desc"]), strp(vals["cover_image"])
	if err := a.articles().Create(ctx, &r); err != nil {
		return Out{}, err
	}
	a.audit(c, AuditWriterArticle, "blog_article", r.ID, nil, nil, web.Map{"judul": r.Title, "baru": true})
	return Out{Status: http.StatusCreated, Message: "Draf tersimpan, menunggu diterbitkan pemilik", Data: writerArticle(r, true)}, nil
}

func (a *Admin) writerUpdate(c *web.Context, in *Input) (Out, error) {
	r, err := a.ownArticle(c)
	if err != nil {
		return Out{}, err
	}
	const published = "Artikel sudah diterbitkan, hanya pemilik yang bisa mengubahnya"
	if r.Status != "draft" {
		return Out{}, fail(http.StatusConflict, published)
	}
	vals, err := a.writerValues(c, in, false)
	if err != nil {
		return Out{}, err
	}
	if len(vals) == 0 {
		return Out{}, fail(http.StatusBadRequest, "Tidak ada data untuk diperbarui")
	}
	// Syarat status ikut di UPDATE: pemilik bisa saja menerbitkan barusan.
	n, err := a.articles().Where("id", r.ID).Where("status", "draft").Update(c.Context(), vals)
	if err != nil {
		return Out{}, err
	}
	if n == 0 {
		return Out{}, fail(http.StatusConflict, published)
	}
	a.audit(c, AuditWriterArticle, "blog_article", r.ID, nil, nil, web.Map{"judul": r.Title, "baru": false})
	row, err := a.articles().Find(c.Context(), r.ID)
	return Out{Message: "Draf diperbarui", Data: writerArticle(row, true)}, err
}
