package admin

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Blog admin (app/api/admin/blog/**, lib/admin-blog*.ts): kategori, artikel,
// cerita dengan halamannya, dan komentar. Isi HTML disimpan apa adanya;
// halaman admin menampilkannya lewat app/sanitasi. Halaman publik blog ada di
// tahap 4.

var (
	blogTypes  = []string{"both", "article", "story"}
	blogSlugRe = regexp.MustCompile(`^[a-z0-9-]+$`)
)

func (a *Admin) blogCats() *database.Query[models.BlogCategory] {
	return database.For[models.BlogCategory](a.App.DB)
}
func (a *Admin) articles() *database.Query[models.BlogArticle] {
	return database.For[models.BlogArticle](a.App.DB)
}
func (a *Admin) stories() *database.Query[models.BlogStory] {
	return database.For[models.BlogStory](a.App.DB)
}
func (a *Admin) storyPages() *database.Query[models.BlogStoryPage] {
	return database.For[models.BlogStoryPage](a.App.DB)
}
func (a *Admin) comments() *database.Query[models.BlogComment] {
	return database.For[models.BlogComment](a.App.DB)
}

// normalizeStatus: draft atau published, selain itu kosong.
func normalizeStatus(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "draft" || s == "published" {
		return s
	}
	return ""
}

// publishedAt sama dengan resolvePublishedAt: hanya terisi saat published.
func publishedAt(status, raw string, existing *time.Time) any {
	if status != "published" {
		return nil
	}
	if t, ok := parseDate(raw); ok {
		return t
	}
	if existing != nil {
		return *existing
	}
	return time.Now().UTC()
}

func slugFrom(s string) string { return toko.Slug(s) }

// cover menentukan gambar sampul: file baru menang, remove_* mengosongkan,
// URL di body dipakai apa adanya (mis. Unsplash), seperti resolveCoverImage.
func (a *Admin) cover(c *web.Context, in *Input, fileField, urlField, removeField, folder, oldURL, oldPID string, vals map[string]any, urlCol, pidCol string) (fresh, stale image, err error) {
	if _, ok := in.Files[fileField]; ok {
		fresh, err = a.upload(c, fileField, folder)
		if err != nil {
			return
		}
		vals[urlCol] = fresh.URL
		if pidCol != "" {
			vals[pidCol] = nilIfEmpty(fresh.PublicID)
		}
		return fresh, image{URL: oldURL, PublicID: oldPID}, nil
	}
	if removeField != "" && in.Truthy(removeField, false) {
		vals[urlCol] = nil
		if pidCol != "" {
			vals[pidCol] = nil
		}
		return fresh, image{URL: oldURL, PublicID: oldPID}, nil
	}
	if u := in.Str(urlField); u != "" && u != oldURL {
		if checkLink(u) != nil {
			return fresh, stale, invalid1(urlField, "URL gambar harus diawali https:// atau /")
		}
		vals[urlCol] = u
		return fresh, image{URL: oldURL, PublicID: oldPID}, nil
	}
	return fresh, stale, nil
}

// ---- kategori blog ----

func blogCategoryValues(in *Input) (map[string]any, *Err) {
	name := in.Str("name")
	slug := in.Str("slug")
	if slug == "" && name != "" {
		slug = slugFrom(name)
	}
	typ := in.Str("type")
	if !in.Has("type") {
		typ = "both"
	}
	errs := map[string]string{}
	if name == "" {
		errs["name"] = "Nama wajib diisi"
	}
	if slug == "" {
		errs["slug"] = "Slug wajib diisi"
	} else if !blogSlugRe.MatchString(slug) {
		errs["slug"] = "Slug hanya boleh huruf kecil, angka, dan tanda hubung"
	}
	if !slices.Contains(blogTypes, typ) {
		errs["type"] = "type harus salah satu dari: both, article, story"
	}
	if len(name) > 255 || len(slug) > 255 {
		errs["name"] = "Maksimal 255 karakter"
	}
	if len(errs) > 0 {
		return nil, invalid(errs)
	}
	return map[string]any{"name": name, "slug": slug, "type": typ, "description": in.StrOrNil("description"),
		"is_active": in.Truthy("is_active", true), "order": in.Int("order")}, nil
}

func (a *Admin) listBlogCats(c *web.Context) (Out, error) {
	return list(a.blogCats().OrderBy("order").OrderBy("id").Get(c.Context()))
}

func (a *Admin) createBlogCat(c *web.Context, in *Input) (Out, error) {
	v, e := blogCategoryValues(in)
	if e != nil {
		return Out{}, e
	}
	if n, _ := a.blogCats().Where("slug", v["slug"]).Count(c.Context()); n > 0 {
		return Out{}, invalid1("slug", "Slug sudah dipakai")
	}
	row := models.BlogCategory{Name: v["name"].(string), Slug: v["slug"].(string), Type: v["type"].(string),
		IsActive: v["is_active"].(bool), Order: int(v["order"].(int64))}
	if d, ok := v["description"].(string); ok {
		row.Description = &d
	}
	if err := a.blogCats().Create(c.Context(), &row); err != nil {
		return Out{}, err
	}
	return Out{Status: http.StatusCreated, Message: "Kategori berhasil ditambahkan", Data: row}, nil
}

func (a *Admin) updateBlogCat(c *web.Context, in *Input) (Out, error) {
	cat, err := find(c.Context(), a.blogCats(), idParam(c, "id"), "Kategori tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	v, e := blogCategoryValues(in)
	if e != nil {
		return Out{}, e
	}
	if v["slug"] != cat.Slug {
		if n, _ := a.blogCats().Where("slug", v["slug"]).Where("id", "!=", cat.ID).Count(c.Context()); n > 0 {
			return Out{}, invalid1("slug", "Slug sudah dipakai")
		}
	}
	if _, err := a.blogCats().Where("id", cat.ID).Update(c.Context(), v); err != nil {
		return Out{}, err
	}
	fresh, err := a.blogCats().Find(c.Context(), cat.ID)
	return Out{Message: "Kategori berhasil diperbarui", Data: fresh}, err
}

func (a *Admin) deleteBlogCat(c *web.Context, _ *Input) (Out, error) {
	cat, err := find(c.Context(), a.blogCats(), idParam(c, "id"), "Kategori tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	if msg, err := a.blogCatUsed(c.Context(), cat.ID); err != nil {
		return Out{}, err
	} else if msg != "" {
		return Out{}, fail(http.StatusConflict, msg)
	}
	if _, err := a.blogCats().Where("id", cat.ID).Delete(c.Context()); err != nil {
		return Out{}, err
	}
	a.drop(c, image{URL: deref(cat.Image)})
	return Out{Message: "Kategori berhasil dihapus", NoData: true}, nil
}

// blogCatUsed menjelaskan kenapa kategori belum boleh dihapus; "" bila boleh.
func (a *Admin) blogCatUsed(ctx context.Context, id int64) (string, error) {
	na, err := a.articles().Where("category_id", id).Count(ctx)
	if err != nil {
		return "", err
	}
	ns, err := a.stories().Where("category_id", id).Count(ctx)
	if err != nil || na+ns == 0 {
		return "", err
	}
	return "Kategori masih dipakai " + i64(na) + " artikel dan " + i64(ns) + " cerita. Pindahkan dulu sebelum menghapus.", nil
}

// blogCatNames memuat nama dan slug kategori blog (termasuk yang terhapus).
func (a *Admin) blogCatNames(ctx context.Context) (map[int64]models.BlogCategory, error) {
	rows, err := a.blogCats().WithTrashed().Get(ctx)
	out := map[int64]models.BlogCategory{}
	for _, r := range rows {
		out[r.ID] = r
	}
	return out, err
}

func withCat(m map[string]any, catID int64, cats map[int64]models.BlogCategory) map[string]any {
	m["category_name"], m["category_slug"] = nil, nil
	if ct, ok := cats[catID]; ok {
		m["category_name"], m["category_slug"] = ct.Name, ct.Slug
	}
	return m
}

// ---- artikel ----

func (a *Admin) articleQuery(c *web.Context) *database.Query[models.BlogArticle] {
	q := a.articles()
	if s := strings.TrimSpace(c.Query("search")); s != "" {
		q = q.WhereContains(s, "title", "slug")
	}
	if s := strings.TrimSpace(c.Query("status")); s != "" {
		q = q.Where("status", s)
	}
	if id := int64(atoi(c.Query("category_id"), 0)); id > 0 {
		q = q.Where("category_id", id)
	}
	return q.OrderBy("-created_at").OrderBy("-id")
}

func (a *Admin) listArticles(c *web.Context) (Out, error) {
	rows, err := a.articleQuery(c).Get(c.Context())
	if err != nil {
		return Out{}, err
	}
	cats, err := a.blogCatNames(c.Context())
	if err != nil {
		return Out{}, err
	}
	data := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		data = append(data, withCat(toMap(r), r.CategoryID, cats))
	}
	return Out{Message: "Berhasil", Data: data}, nil
}

func (a *Admin) createArticle(c *web.Context, in *Input) (Out, error) {
	title, content := in.Str("title"), strings.TrimSpace(in.Raw("content"))
	catID := in.Int("category_id")
	status := normalizeStatus(in.Str("status"))
	if status == "" {
		status = "draft"
	}
	errs := map[string]string{}
	if title == "" {
		errs["title"] = "Judul wajib diisi"
	} else if len(title) > 255 {
		errs["title"] = "Judul maksimal 255 karakter"
	}
	if content == "" {
		errs["content"] = "Konten wajib diisi"
	}
	if catID <= 0 {
		errs["category_id"] = "Kategori wajib dipilih"
	}
	if len(errs) > 0 {
		return Out{}, invalid(errs)
	}
	slug := in.Str("slug")
	if slug == "" {
		slug = slugFrom(title)
	}
	if n, _ := a.articles().Where("slug", slug).Count(c.Context()); n > 0 {
		return Out{}, invalid1("slug", "Slug sudah dipakai")
	}
	vals := map[string]any{}
	fresh, _, err := a.cover(c, in, "cover_image", "cover_image", "", "articles", "", "", vals, "cover_image", "cover_image_pid")
	if err != nil {
		return Out{}, err
	}
	author := in.Str("author_name")
	if author == "" {
		author = "Admin"
	}
	r := models.BlogArticle{Title: title, Slug: slug, Content: content, CategoryID: catID, AuthorName: author, Status: status,
		IsFeatured: in.Truthy("is_featured", false)}
	r.Excerpt, r.MetaTitle, r.MetaDesc = strp(in.StrOrNil("excerpt")), strp(in.StrOrNil("meta_title")), strp(in.StrOrNil("meta_desc"))
	r.CoverImage, r.CoverImagePid = strp(vals["cover_image"]), strp(vals["cover_image_pid"])
	if pid := in.Str("cover_image_pid"); pid != "" && fresh.PublicID == "" {
		r.CoverImagePid = &pid
	}
	if t, ok := publishedAt(status, in.Str("published_at"), nil).(time.Time); ok {
		r.PublishedAt = &t
	}
	if err := a.articles().Create(c.Context(), &r); err != nil {
		a.drop(c, fresh)
		return Out{}, err
	}
	return Out{Status: http.StatusCreated, Message: "Artikel berhasil dibuat", Data: r}, nil
}

func strp(v any) *string {
	if s, ok := v.(string); ok {
		return &s
	}
	return nil
}

func (a *Admin) updateArticle(c *web.Context, in *Input) (Out, error) {
	r, err := find(c.Context(), a.articles(), idParam(c, "id"), "Artikel tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	vals := map[string]any{}
	if in.Has("title") {
		t := in.Str("title")
		if t == "" {
			return Out{}, invalid1("title", "Judul wajib diisi")
		}
		vals["title"] = t
	}
	if in.Has("content") {
		ct := strings.TrimSpace(in.Raw("content"))
		if ct == "" {
			return Out{}, invalid1("content", "Konten wajib diisi")
		}
		vals["content"] = ct
	}
	if in.Has("category_id") {
		if in.Int("category_id") <= 0 {
			return Out{}, invalid1("category_id", "Kategori wajib dipilih")
		}
		vals["category_id"] = in.Int("category_id")
	}
	if in.Has("slug") {
		slug := in.Str("slug")
		if slug == "" {
			t, _ := vals["title"].(string)
			if t == "" {
				t = r.Title
			}
			slug = slugFrom(t)
		}
		if n, _ := a.articles().Where("slug", slug).Where("id", "!=", r.ID).Count(c.Context()); n > 0 {
			return Out{}, invalid1("slug", "Slug sudah dipakai")
		}
		vals["slug"] = slug
	}
	if in.Has("excerpt") {
		vals["excerpt"] = in.StrOrNil("excerpt")
	}
	if in.Has("author_name") {
		au := in.Str("author_name")
		if au == "" {
			au = "Admin"
		}
		vals["author_name"] = au
	}
	if in.Has("is_featured") {
		vals["is_featured"] = in.Truthy("is_featured", false)
	}
	for _, k := range []string{"meta_title", "meta_desc", "cover_image_pid"} {
		if in.Has(k) {
			vals[k] = in.StrOrNil(k)
		}
	}
	if in.Has("status") {
		st := normalizeStatus(in.Str("status"))
		if st == "" {
			return Out{}, invalid1("status", "status harus draft atau published")
		}
		vals["status"], vals["published_at"] = st, publishedAt(st, in.Str("published_at"), r.PublishedAt)
	}
	fresh, stale, err := a.cover(c, in, "cover_image", "cover_image", "remove_cover", "articles", deref(r.CoverImage), deref(r.CoverImagePid), vals, "cover_image", "cover_image_pid")
	if err != nil {
		return Out{}, err
	}
	if len(vals) == 0 {
		return Out{}, fail(http.StatusBadRequest, "Tidak ada data untuk diperbarui")
	}
	if _, err := a.articles().Where("id", r.ID).Update(c.Context(), vals); err != nil {
		a.drop(c, fresh)
		return Out{}, err
	}
	a.drop(c, stale)
	row, err := a.articles().Find(c.Context(), r.ID)
	return Out{Message: "Artikel berhasil diperbarui", Data: row}, err
}

func (a *Admin) deleteArticle(c *web.Context, _ *Input) (Out, error) {
	r, err := find(c.Context(), a.articles(), idParam(c, "id"), "Artikel tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	if _, err := a.articles().Where("id", r.ID).Delete(c.Context()); err != nil {
		return Out{}, err
	}
	a.drop(c, image{URL: deref(r.CoverImage), PublicID: deref(r.CoverImagePid)})
	return Out{Message: "Artikel berhasil dihapus", NoData: true}, nil
}

func (a *Admin) toggleArticle(c *web.Context, _ *Input) (Out, error) {
	r, err := find(c.Context(), a.articles(), idParam(c, "id"), "Artikel tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	next := "published"
	if r.Status == "published" {
		next = "draft"
	}
	if _, err := a.articles().Where("id", r.ID).Update(c.Context(), map[string]any{"status": next, "published_at": publishedAt(next, "", r.PublishedAt)}); err != nil {
		return Out{}, err
	}
	row, err := a.articles().Find(c.Context(), r.ID)
	return Out{Message: "Artikel berhasil di-" + next, Data: row}, err
}

// ---- cerita ----

func (a *Admin) storyQuery(c *web.Context) *database.Query[models.BlogStory] {
	q := a.stories()
	if s := strings.TrimSpace(c.Query("search")); s != "" {
		q = q.WhereContains(s, "title", "slug")
	}
	if s := strings.TrimSpace(c.Query("status")); s != "" {
		q = q.Where("status", s)
	}
	if id := int64(atoi(c.Query("category_id"), 0)); id > 0 {
		q = q.Where("category_id", id)
	}
	return q.OrderBy("-created_at").OrderBy("-id")
}

func (a *Admin) listStories(c *web.Context) (Out, error) {
	rows, err := a.storyQuery(c).Get(c.Context())
	if err != nil {
		return Out{}, err
	}
	cats, err := a.blogCatNames(c.Context())
	if err != nil {
		return Out{}, err
	}
	data := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		data = append(data, withCat(toMap(r), r.CategoryID, cats))
	}
	return Out{Message: "Berhasil", Data: data}, nil
}

func (a *Admin) pagesOf(ctx context.Context, storyID int64) ([]models.BlogStoryPage, error) {
	rows, err := a.storyPages().Where("story_id", storyID).OrderBy("page_num").OrderBy("id").Get(ctx)
	if rows == nil {
		rows = []models.BlogStoryPage{}
	}
	return rows, err
}

func (a *Admin) showStory(c *web.Context) (Out, error) {
	s, err := find(c.Context(), a.stories(), idParam(c, "id"), "Cerita tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	cats, err := a.blogCatNames(c.Context())
	if err != nil {
		return Out{}, err
	}
	pages, err := a.pagesOf(c.Context(), s.ID)
	if err != nil {
		return Out{}, err
	}
	return Out{Message: "Berhasil", Data: withCat(toMap(s), s.CategoryID, cats), Extra: web.Map{"pages": pages}}, nil
}

func (a *Admin) createStory(c *web.Context, in *Input) (Out, error) {
	title := in.Str("title")
	catID := in.Int("category_id")
	status := normalizeStatus(in.Str("status"))
	if status == "" {
		status = "draft"
	}
	errs := map[string]string{}
	if title == "" {
		errs["title"] = "Judul wajib diisi"
	} else if len(title) > 255 {
		errs["title"] = "Judul maksimal 255 karakter"
	}
	if catID <= 0 {
		errs["category_id"] = "Kategori wajib dipilih"
	}
	if len(errs) > 0 {
		return Out{}, invalid(errs)
	}
	slug := in.Str("slug")
	if slug == "" {
		slug = slugFrom(title)
	}
	if n, _ := a.stories().Where("slug", slug).Count(c.Context()); n > 0 {
		return Out{}, invalid1("slug", "Slug sudah dipakai")
	}
	vals := map[string]any{}
	fresh, _, err := a.cover(c, in, "cover_image", "cover_image", "", "stories", "", "", vals, "cover_image", "cover_image_pid")
	if err != nil {
		return Out{}, err
	}
	author := in.Str("author_name")
	if author == "" {
		author = "Admin"
	}
	s := models.BlogStory{Title: title, Slug: slug, CategoryID: catID, AuthorName: author, Status: status}
	s.Description, s.MetaTitle, s.MetaDesc = strp(in.StrOrNil("description")), strp(in.StrOrNil("meta_title")), strp(in.StrOrNil("meta_desc"))
	s.CoverImage, s.CoverImagePid = strp(vals["cover_image"]), strp(vals["cover_image_pid"])
	if pid := in.Str("cover_image_pid"); pid != "" && fresh.PublicID == "" {
		s.CoverImagePid = &pid
	}
	if t, ok := publishedAt(status, in.Str("published_at"), nil).(time.Time); ok {
		s.PublishedAt = &t
	}
	if err := a.stories().Create(c.Context(), &s); err != nil {
		a.drop(c, fresh)
		return Out{}, err
	}
	return Out{Status: http.StatusCreated, Message: "Cerita berhasil dibuat", Data: s}, nil
}

func (a *Admin) updateStory(c *web.Context, in *Input) (Out, error) {
	s, err := find(c.Context(), a.stories(), idParam(c, "id"), "Cerita tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	vals := map[string]any{}
	if in.Has("title") {
		t := in.Str("title")
		if t == "" {
			return Out{}, invalid1("title", "Judul wajib diisi")
		}
		vals["title"] = t
	}
	if in.Has("category_id") {
		if in.Int("category_id") <= 0 {
			return Out{}, invalid1("category_id", "Kategori wajib dipilih")
		}
		vals["category_id"] = in.Int("category_id")
	}
	if in.Has("slug") {
		slug := in.Str("slug")
		if slug == "" {
			t, _ := vals["title"].(string)
			if t == "" {
				t = s.Title
			}
			slug = slugFrom(t)
		}
		if n, _ := a.stories().Where("slug", slug).Where("id", "!=", s.ID).Count(c.Context()); n > 0 {
			return Out{}, invalid1("slug", "Slug sudah dipakai")
		}
		vals["slug"] = slug
	}
	if in.Has("description") {
		vals["description"] = in.StrOrNil("description")
	}
	if in.Has("author_name") {
		au := in.Str("author_name")
		if au == "" {
			au = "Admin"
		}
		vals["author_name"] = au
	}
	for _, k := range []string{"meta_title", "meta_desc", "cover_image_pid"} {
		if in.Has(k) {
			vals[k] = in.StrOrNil(k)
		}
	}
	if in.Has("status") {
		st := normalizeStatus(in.Str("status"))
		if st == "" {
			return Out{}, invalid1("status", "status harus draft atau published")
		}
		vals["status"], vals["published_at"] = st, publishedAt(st, in.Str("published_at"), s.PublishedAt)
	}
	fresh, stale, err := a.cover(c, in, "cover_image", "cover_image", "remove_cover", "stories", deref(s.CoverImage), deref(s.CoverImagePid), vals, "cover_image", "cover_image_pid")
	if err != nil {
		return Out{}, err
	}
	if len(vals) == 0 {
		return Out{}, fail(http.StatusBadRequest, "Tidak ada data untuk diperbarui")
	}
	if _, err := a.stories().Where("id", s.ID).Update(c.Context(), vals); err != nil {
		a.drop(c, fresh)
		return Out{}, err
	}
	a.drop(c, stale)
	row, err := a.stories().Find(c.Context(), s.ID)
	return Out{Message: "Cerita berhasil diperbarui", Data: row}, err
}

func (a *Admin) deleteStory(c *web.Context, _ *Input) (Out, error) {
	s, err := find(c.Context(), a.stories(), idParam(c, "id"), "Cerita tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	if _, err := a.stories().Where("id", s.ID).Delete(c.Context()); err != nil {
		return Out{}, err
	}
	// halaman ikut dihapus (soft) supaya tidak yatim
	if _, err := a.storyPages().Where("story_id", s.ID).Delete(c.Context()); err != nil {
		return Out{}, err
	}
	a.drop(c, image{URL: deref(s.CoverImage), PublicID: deref(s.CoverImagePid)})
	return Out{Message: "Cerita berhasil dihapus", NoData: true}, nil
}

func (a *Admin) toggleStory(c *web.Context, _ *Input) (Out, error) {
	s, err := find(c.Context(), a.stories(), idParam(c, "id"), "Cerita tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	next := "published"
	if s.Status == "published" {
		next = "draft"
	}
	if _, err := a.stories().Where("id", s.ID).Update(c.Context(), map[string]any{"status": next, "published_at": publishedAt(next, "", s.PublishedAt)}); err != nil {
		return Out{}, err
	}
	row, err := a.stories().Find(c.Context(), s.ID)
	return Out{Message: "Cerita berhasil di-" + next, Data: row}, err
}

// ---- halaman cerita ----

// recount menyamakan total_pages dengan jumlah halaman aktif.
func (a *Admin) recount(ctx context.Context, storyID int64) (int64, error) {
	n, err := a.storyPages().Where("story_id", storyID).Count(ctx)
	if err != nil {
		return 0, err
	}
	_, err = a.stories().Where("id", storyID).Update(ctx, map[string]any{"total_pages": n})
	return n, err
}

func (a *Admin) listPages(c *web.Context) (Out, error) {
	pages, err := a.pagesOf(c.Context(), idParam(c, "id"))
	if err != nil {
		return Out{}, err
	}
	return Out{Message: "Berhasil", Data: pages, Extra: web.Map{"pages": pages}}, nil
}

func (a *Admin) createPage(c *web.Context, in *Input) (Out, error) {
	s, err := find(c.Context(), a.stories(), idParam(c, "id"), "Cerita tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	content := strings.TrimSpace(in.Raw("content"))
	if content == "" {
		return Out{}, invalid1("content", "Konten wajib diisi")
	}
	vals := map[string]any{}
	fresh, _, err := a.changeImage(c, in, imgCols{field: "image", folder: "story-pages", url: "image"}, "", "", vals)
	if err != nil {
		return Out{}, err
	}
	p := models.BlogStoryPage{StoryID: s.ID, PageNum: int(in.Int("page_num")), Title: strp(in.StrOrNil("title")), Content: content, Image: strp(vals["image"])}
	if err := a.storyPages().Create(c.Context(), &p); err != nil {
		a.drop(c, fresh)
		return Out{}, err
	}
	total, err := a.recount(c.Context(), s.ID)
	return Out{Status: http.StatusCreated, Message: "Halaman ditambahkan", Data: p, Extra: web.Map{"total_pages": total}}, err
}

func (a *Admin) findPage(c *web.Context) (models.BlogStoryPage, error) {
	return find(c.Context(), a.storyPages().Where("story_id", idParam(c, "id")), idParam(c, "pageId"), "Halaman tidak ditemukan")
}

func (a *Admin) updatePage(c *web.Context, in *Input) (Out, error) {
	p, err := a.findPage(c)
	if err != nil {
		return Out{}, err
	}
	vals := map[string]any{}
	if in.Has("page_num") {
		vals["page_num"] = in.Int("page_num")
	}
	if in.Has("title") {
		vals["title"] = in.StrOrNil("title")
	}
	if in.Has("content") {
		ct := strings.TrimSpace(in.Raw("content"))
		if ct == "" {
			return Out{}, invalid1("content", "Konten wajib diisi")
		}
		vals["content"] = ct
	}
	fresh, stale, err := a.cover(c, in, "image", "image", "remove_image", "story-pages", deref(p.Image), "", vals, "image", "")
	if err != nil {
		return Out{}, err
	}
	if len(vals) == 0 {
		return Out{}, fail(http.StatusBadRequest, "Tidak ada data untuk diperbarui")
	}
	if _, err := a.storyPages().Where("id", p.ID).Update(c.Context(), vals); err != nil {
		a.drop(c, fresh)
		return Out{}, err
	}
	a.drop(c, stale)
	total, err := a.recount(c.Context(), p.StoryID)
	if err != nil {
		return Out{}, err
	}
	row, err := a.storyPages().Find(c.Context(), p.ID)
	return Out{Message: "Halaman diperbarui", Data: row, Extra: web.Map{"total_pages": total}}, err
}

func (a *Admin) deletePage(c *web.Context, _ *Input) (Out, error) {
	p, err := a.findPage(c)
	if err != nil {
		return Out{}, err
	}
	if _, err := a.storyPages().Where("id", p.ID).Delete(c.Context()); err != nil {
		return Out{}, err
	}
	a.drop(c, image{URL: deref(p.Image)})
	total, err := a.recount(c.Context(), p.StoryID)
	return Out{Message: "Halaman dihapus", NoData: true, Extra: web.Map{"total_pages": total}}, err
}

// movePage menukar nomor halaman dengan halaman sebelum/sesudahnya
// (tombol naik/turun di halaman admin).
func (a *Admin) movePage(c *web.Context, in *Input) (Out, error) {
	p, err := a.findPage(c)
	if err != nil {
		return Out{}, err
	}
	pages, err := a.pagesOf(c.Context(), p.StoryID)
	if err != nil {
		return Out{}, err
	}
	i := slices.IndexFunc(pages, func(x models.BlogStoryPage) bool { return x.ID == p.ID })
	j := i - 1
	if in.Str("dir") == "down" {
		j = i + 1
	}
	if i < 0 || j < 0 || j >= len(pages) {
		return Out{Message: "Urutan tidak berubah"}, nil
	}
	err = a.App.DB.Transaction(c.Context(), func(tx *database.DB) error {
		// nomor halaman diurutkan ulang 1..n dengan dua halaman ditukar
		pages[i], pages[j] = pages[j], pages[i]
		for k, pg := range pages {
			if _, err := database.For[models.BlogStoryPage](tx).Where("id", pg.ID).Update(c.Context(), map[string]any{"page_num": k + 1}); err != nil {
				return err
			}
		}
		return nil
	})
	return Out{Message: "Urutan halaman diperbarui"}, err
}

// ---- komentar ----

func (a *Admin) commentQuery(c *web.Context) *database.Query[models.BlogComment] {
	q := a.comments()
	if s := strings.TrimSpace(c.Query("search")); s != "" {
		q = q.WhereContains(s, "user_name", "content")
	}
	switch c.Query("status") {
	case "approved":
		q = q.Where("is_approved", true)
	case "pending":
		q = q.Where("is_approved", false)
	}
	return q.OrderBy("-created_at").OrderBy("-id")
}

// commentTitles memuat judul artikel dan cerita dari komentar.
func (a *Admin) commentTitles(ctx context.Context, rows []models.BlogComment) (map[int64]string, map[int64]string, error) {
	var aids, sids []any
	for _, r := range rows {
		if r.ArticleID != nil {
			aids = append(aids, *r.ArticleID)
		}
		if r.StoryID != nil {
			sids = append(sids, *r.StoryID)
		}
	}
	at, st := map[int64]string{}, map[int64]string{}
	if len(aids) > 0 {
		arts, err := a.articles().WithTrashed().WhereIn("id", aids...).Get(ctx)
		if err != nil {
			return nil, nil, err
		}
		for _, x := range arts {
			at[x.ID] = x.Title
		}
	}
	if len(sids) > 0 {
		sts, err := a.stories().WithTrashed().WhereIn("id", sids...).Get(ctx)
		if err != nil {
			return nil, nil, err
		}
		for _, x := range sts {
			st[x.ID] = x.Title
		}
	}
	return at, st, nil
}

func (a *Admin) listComments(c *web.Context) (Out, error) {
	rows, err := a.commentQuery(c).Get(c.Context())
	if err != nil {
		return Out{}, err
	}
	at, st, err := a.commentTitles(c.Context(), rows)
	if err != nil {
		return Out{}, err
	}
	data := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		m := toMap(r)
		m["article_title"], m["story_title"], m["article"], m["story"] = nil, nil, nil, nil
		if r.ArticleID != nil {
			m["article_title"] = nilIfEmpty(at[*r.ArticleID])
			m["article"] = web.Map{"id": *r.ArticleID, "title": m["article_title"]}
		}
		if r.StoryID != nil {
			m["story_title"] = nilIfEmpty(st[*r.StoryID])
			m["story"] = web.Map{"id": *r.StoryID, "title": m["story_title"]}
		}
		data = append(data, m)
	}
	return Out{Message: "Berhasil", Data: data}, nil
}

func (a *Admin) toggleComment(c *web.Context, _ *Input) (Out, error) {
	r, err := find(c.Context(), a.comments(), idParam(c, "id"), "Komentar tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	if _, err := a.comments().Where("id", r.ID).Update(c.Context(), map[string]any{"is_approved": !r.IsApproved}); err != nil {
		return Out{}, err
	}
	row, err := a.comments().Find(c.Context(), r.ID)
	msg := "Komentar disembunyikan"
	if row.IsApproved {
		msg = "Komentar disetujui"
	}
	return Out{Message: msg, Data: row}, err
}

func (a *Admin) deleteComment(c *web.Context, _ *Input) (Out, error) {
	r, err := find(c.Context(), a.comments(), idParam(c, "id"), "Komentar tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	if _, err := a.comments().Where("id", r.ID).Delete(c.Context()); err != nil {
		return Out{}, err
	}
	return Out{Message: "Komentar berhasil dihapus", NoData: true}, nil
}
