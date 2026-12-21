package admin

import (
	"net/http"
	"time"

	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/sanitasi"
	"arvemart-go/app/services/toko"
)

// Halaman admin blog (app/admin/blog/**).

const blogUpload = "/api/admin/blog/upload"

func statusBadgeBlog(s string) Badge {
	if s == "published" {
		return Badge{"Published", "green"}
	}
	return Badge{"Draft", "gray"}
}

func (a *Admin) BlogPage(c *web.Context) error {
	ctx := c.Context()
	na, err := a.articles().Count(ctx)
	if err != nil {
		return err
	}
	ns, _ := a.stories().Count(ctx)
	nc, _ := a.blogCats().Count(ctx)
	ncm, _ := a.comments().Count(ctx)
	npend, _ := a.comments().Where("is_approved", false).Count(ctx)
	recent, err := a.articles().OrderBy("-created_at").Limit(5).Get(ctx)
	if err != nil {
		return err
	}
	return a.render(c, "admin/blog", "Blog", web.Map{"Articles": na, "Stories": ns, "Cats": nc, "Comments": ncm, "Pending": npend, "Recent": recent})
}

func (a *Admin) blogCatOptions(c *web.Context, kind string) ([]Opt, error) {
	rows, err := a.blogCats().OrderBy("order").OrderBy("id").Get(c.Context())
	if err != nil {
		return nil, err
	}
	out := []Opt{{"", "Pilih Kategori"}}
	for _, r := range rows {
		if kind == "" || r.Type == "both" || r.Type == kind {
			out = append(out, Opt{i64(r.ID), r.Name})
		}
	}
	return out, nil
}

func (a *Admin) ArticlesPage(c *web.Context) error {
	rows, err := a.articleQuery(c).Get(c.Context())
	if err != nil {
		return err
	}
	cats, err := a.blogCatNames(c.Context())
	if err != nil {
		return err
	}
	catOpts, _ := a.blogCatOptions(c, "")
	l := List{Title: "Artikel", Subtitle: "Artikel blog",
		Buttons:      []Action{{Label: "+ Tulis Artikel", URL: "/admin/blog/articles/new", Tone: "dark"}},
		Filters:      []Filter{{Name: "search", Label: "Cari judul...", Value: c.Query("search")}, {Name: "status", Label: "Semua Status", Type: "select", Value: c.Query("status"), Options: []Opt{{"draft", "Draft"}, {"published", "Published"}}}, {Name: "category_id", Label: "Semua Kategori", Type: "select", Value: c.Query("category_id"), Options: catOpts[1:]}},
		FilterAction: "/admin/blog/articles",
		Heads:        []string{"Judul", "Kategori", "Status", "Views", "Tanggal", "Aksi"}}
	for _, r := range rows {
		st := statusBadgeBlog(r.Status)
		cell := Cell{Text: r.Title, Sub: "/" + r.Slug, Img: deref(r.CoverImage)}
		if r.IsFeatured {
			cell.Extra = []Badge{{"Unggulan", "amber"}}
		}
		toggle := "Publish"
		if r.Status == "published" {
			toggle = "Jadikan draft"
		}
		l.Rows = append(l.Rows, Row{
			Cells: []Cell{cell, {Text: cats[r.CategoryID].Name}, {Badge: st.Text, Tone: st.Tone}, {Text: i64(r.ViewCount)}, {Sub: tanggal(r.CreatedAt)}},
			Actions: []Action{
				{Label: "Edit", URL: editURL("/admin/blog/articles", r.ID), Tone: "warn"},
				{Label: toggle, URL: "/admin/blog/articles/" + i64(r.ID) + "/toggle", Post: true},
				{Label: "Delete", URL: "/admin/blog/articles/" + i64(r.ID) + "/delete", Post: true, Tone: "danger", Confirm: "Hapus artikel " + r.Title + "?"},
			},
		})
	}
	return a.render(c, "admin/list", "Artikel", web.Map{"List": l})
}

func datetimeValue(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.In(toko.Jakarta).Format("2006-01-02T15:04")
}

func (a *Admin) articleForm(c *web.Context) (Form, error) {
	catOpts, err := a.blogCatOptions(c, "article")
	if err != nil {
		return Form{}, err
	}
	f := Form{Title: "Tulis Artikel", Action: "/admin/blog/articles", Back: "/admin/blog/articles", Multipart: true, Fields: []Field{
		{Name: "title", Label: "Judul", Type: "text", Required: true},
		{Name: "slug", Label: "Slug", Type: "text", Help: "Kosongkan untuk dibuat dari judul"},
		{Name: "category_id", Label: "Kategori", Type: "select", Options: catOpts, Required: true},
		{Name: "status", Label: "Status", Type: "select", Options: []Opt{{"draft", "Draft"}, {"published", "Published"}}, Value: "draft"},
		{Name: "author_name", Label: "Penulis", Type: "text", Value: "Admin"},
		{Name: "published_at", Label: "Tanggal terbit (WIB)", Type: "datetime", Help: "Kosongkan untuk waktu sekarang saat diterbitkan"},
		{Name: "excerpt", Label: "Ringkasan", Type: "textarea", Rows: 2},
		{Name: "content", Label: "Konten", Type: "editor", Required: true, Upload: blogUpload},
		{Name: "cover_image", Label: "Gambar sampul (maks. 5MB)", Type: "file", Remove: "remove_cover"},
		{Name: "meta_title", Label: "Meta title (SEO)", Type: "text"},
		{Name: "meta_desc", Label: "Meta description (SEO)", Type: "textarea", Rows: 2},
		{Name: "is_featured", Label: "Artikel unggulan", Type: "checkbox"},
	}}
	if id := idParam(c, "id"); id > 0 {
		r, err := find(c.Context(), a.articles(), id, "Artikel tidak ditemukan")
		if err != nil {
			return f, web.Abort(http.StatusNotFound, "Artikel tidak ditemukan")
		}
		f.Title, f.Action = "Edit Artikel", "/admin/blog/articles/"+i64(r.ID)
		vals := []string{r.Title, r.Slug, i64(r.CategoryID), r.Status, r.AuthorName, datetimeValue(r.PublishedAt), deref(r.Excerpt), r.Content}
		for i, v := range vals {
			f.Fields[i].Value = v
		}
		f.Fields[8].Img, f.Fields[9].Value, f.Fields[10].Value, f.Fields[11].Checked = deref(r.CoverImage), deref(r.MetaTitle), deref(r.MetaDesc), r.IsFeatured
	}
	return f, nil
}

func (a *Admin) ArticleForm(c *web.Context) error {
	f, err := a.articleForm(c)
	if err != nil {
		return err
	}
	return a.showForm(c, f, nil, nil)
}

func (a *Admin) BlogCategoriesPage(c *web.Context) error {
	rows, err := a.blogCats().OrderBy("order").OrderBy("id").Get(c.Context())
	if err != nil {
		return err
	}
	l := List{Title: "Kategori Blog", Subtitle: "Dipakai artikel dan cerita",
		Buttons: []Action{{Label: "+ Tambah Kategori", URL: "/admin/blog/categories/new", Tone: "dark"}},
		Heads:   []string{"Nama", "Tipe", "Urutan", "Status", "Aksi"}}
	for _, r := range rows {
		st := yesNo(r.IsActive, "Aktif", "Nonaktif")
		l.Rows = append(l.Rows, Row{
			Cells: []Cell{{Text: r.Name, Sub: r.Slug}, {Text: r.Type}, {Text: itoa(r.Order)}, {Badge: st.Text, Tone: st.Tone}},
			Actions: []Action{
				{Label: "Edit", URL: editURL("/admin/blog/categories", r.ID), Tone: "warn"},
				{Label: "Delete", URL: "/admin/blog/categories/" + i64(r.ID) + "/delete", Post: true, Tone: "danger", Confirm: "Hapus kategori " + r.Name + "?"},
			},
		})
	}
	return a.render(c, "admin/list", "Kategori Blog", web.Map{"List": l})
}

func (a *Admin) blogCatForm(c *web.Context) (Form, error) {
	f := Form{Title: "Tambah Kategori Blog", Action: "/admin/blog/categories", Back: "/admin/blog/categories", Fields: []Field{
		{Name: "name", Label: "Nama", Type: "text", Required: true},
		{Name: "slug", Label: "Slug", Type: "text", Help: "Huruf kecil, angka dan tanda hubung. Kosongkan untuk dibuat dari nama."},
		{Name: "type", Label: "Tipe", Type: "select", Options: []Opt{{"both", "Artikel dan cerita"}, {"article", "Artikel"}, {"story", "Cerita"}}, Value: "both"},
		{Name: "order", Label: "Urutan", Type: "number", Value: "0"},
		{Name: "description", Label: "Deskripsi", Type: "textarea", Rows: 3},
		{Name: "is_active", Label: "Aktif", Type: "checkbox", Checked: true},
	}}
	if id := idParam(c, "id"); id > 0 {
		r, err := find(c.Context(), a.blogCats(), id, "Kategori tidak ditemukan")
		if err != nil {
			return f, web.Abort(http.StatusNotFound, "Kategori tidak ditemukan")
		}
		f.Title, f.Action = "Edit Kategori Blog", "/admin/blog/categories/"+i64(r.ID)
		f.Fields[0].Value, f.Fields[1].Value, f.Fields[2].Value, f.Fields[3].Value = r.Name, r.Slug, r.Type, itoa(r.Order)
		f.Fields[4].Value, f.Fields[5].Checked = deref(r.Description), r.IsActive
	}
	return f, nil
}

func (a *Admin) BlogCatForm(c *web.Context) error {
	f, err := a.blogCatForm(c)
	if err != nil {
		return err
	}
	return a.showForm(c, f, nil, nil)
}

func (a *Admin) CommentsPage(c *web.Context) error {
	rows, err := a.commentQuery(c).Limit(500).Get(c.Context())
	if err != nil {
		return err
	}
	at, st, err := a.commentTitles(c.Context(), rows)
	if err != nil {
		return err
	}
	l := List{Title: "Komentar", Subtitle: "Setujui atau sembunyikan komentar pembaca",
		Filters:      []Filter{{Name: "search", Label: "Cari nama atau isi...", Value: c.Query("search")}, {Name: "status", Label: "Semua", Type: "select", Value: c.Query("status"), Options: []Opt{{"approved", "Disetujui"}, {"pending", "Menunggu"}}}},
		FilterAction: "/admin/blog/comments",
		Heads:        []string{"Nama", "Komentar", "Pada", "Status", "Tanggal", "Aksi"}}
	for _, r := range rows {
		on := ""
		if r.ArticleID != nil {
			on = "Artikel: " + at[*r.ArticleID]
		} else if r.StoryID != nil {
			on = "Cerita: " + st[*r.StoryID]
		}
		bd := Badge{"Menunggu", "amber"}
		label := "Setujui"
		if r.IsApproved {
			bd, label = Badge{"Disetujui", "green"}, "Sembunyikan"
		}
		l.Rows = append(l.Rows, Row{
			Cells: []Cell{{Text: r.UserName, Sub: deref(r.Email)}, {Sub: sanitasi.Teks(r.Content, 0)}, {Sub: on}, {Badge: bd.Text, Tone: bd.Tone}, {Sub: tanggal(r.CreatedAt)}},
			Actions: []Action{
				{Label: label, URL: "/admin/blog/comments/" + i64(r.ID) + "/toggle", Post: true},
				{Label: "Delete", URL: "/admin/blog/comments/" + i64(r.ID) + "/delete", Post: true, Tone: "danger", Confirm: "Hapus komentar ini?"},
			},
		})
	}
	return a.render(c, "admin/list", "Komentar", web.Map{"List": l})
}

func (a *Admin) StoriesPage(c *web.Context) error {
	rows, err := a.storyQuery(c).Get(c.Context())
	if err != nil {
		return err
	}
	cats, err := a.blogCatNames(c.Context())
	if err != nil {
		return err
	}
	l := List{Title: "Cerita", Subtitle: "Cerita bersambung per halaman",
		Buttons:      []Action{{Label: "+ Tulis Cerita", URL: "/admin/blog/stories/new", Tone: "dark"}},
		Filters:      []Filter{{Name: "search", Label: "Cari judul...", Value: c.Query("search")}, {Name: "status", Label: "Semua Status", Type: "select", Value: c.Query("status"), Options: []Opt{{"draft", "Draft"}, {"published", "Published"}}}},
		FilterAction: "/admin/blog/stories",
		Heads:        []string{"Judul", "Kategori", "Halaman", "Rating", "Status", "Aksi"}}
	for _, r := range rows {
		st := statusBadgeBlog(r.Status)
		toggle := "Publish"
		if r.Status == "published" {
			toggle = "Jadikan draft"
		}
		l.Rows = append(l.Rows, Row{
			Cells: []Cell{{Text: r.Title, Sub: "/" + r.Slug, Img: deref(r.CoverImage)}, {Text: cats[r.CategoryID].Name}, {Text: itoa(r.TotalPages)},
				{Text: ftoa(r.AvgRating), Sub: itoa(r.RatingCount) + " rating"}, {Badge: st.Text, Tone: st.Tone}},
			Actions: []Action{
				{Label: "Halaman", URL: "/admin/blog/stories/" + i64(r.ID) + "/pages", Tone: "primary"},
				{Label: "Edit", URL: editURL("/admin/blog/stories", r.ID), Tone: "warn"},
				{Label: toggle, URL: "/admin/blog/stories/" + i64(r.ID) + "/toggle", Post: true},
				{Label: "Delete", URL: "/admin/blog/stories/" + i64(r.ID) + "/delete", Post: true, Tone: "danger", Confirm: "Hapus cerita " + r.Title + " beserta halamannya?"},
			},
		})
	}
	return a.render(c, "admin/list", "Cerita", web.Map{"List": l})
}

func (a *Admin) storyForm(c *web.Context) (Form, error) {
	catOpts, err := a.blogCatOptions(c, "story")
	if err != nil {
		return Form{}, err
	}
	f := Form{Title: "Tulis Cerita", Action: "/admin/blog/stories", Back: "/admin/blog/stories", Multipart: true, Fields: []Field{
		{Name: "title", Label: "Judul", Type: "text", Required: true},
		{Name: "slug", Label: "Slug", Type: "text", Help: "Kosongkan untuk dibuat dari judul"},
		{Name: "category_id", Label: "Kategori", Type: "select", Options: catOpts, Required: true},
		{Name: "status", Label: "Status", Type: "select", Options: []Opt{{"draft", "Draft"}, {"published", "Published"}}, Value: "draft"},
		{Name: "author_name", Label: "Penulis", Type: "text", Value: "Admin"},
		{Name: "published_at", Label: "Tanggal terbit (WIB)", Type: "datetime"},
		{Name: "description", Label: "Deskripsi", Type: "textarea", Rows: 3},
		{Name: "cover_image", Label: "Gambar sampul (maks. 5MB)", Type: "file", Remove: "remove_cover"},
		{Name: "meta_title", Label: "Meta title (SEO)", Type: "text"},
		{Name: "meta_desc", Label: "Meta description (SEO)", Type: "textarea", Rows: 2},
	}}
	if id := idParam(c, "id"); id > 0 {
		r, err := find(c.Context(), a.stories(), id, "Cerita tidak ditemukan")
		if err != nil {
			return f, web.Abort(http.StatusNotFound, "Cerita tidak ditemukan")
		}
		f.Title, f.Action = "Edit Cerita", "/admin/blog/stories/"+i64(r.ID)
		vals := []string{r.Title, r.Slug, i64(r.CategoryID), r.Status, r.AuthorName, datetimeValue(r.PublishedAt), deref(r.Description)}
		for i, v := range vals {
			f.Fields[i].Value = v
		}
		f.Fields[7].Img, f.Fields[8].Value, f.Fields[9].Value = deref(r.CoverImage), deref(r.MetaTitle), deref(r.MetaDesc)
	}
	return f, nil
}

func (a *Admin) StoryForm(c *web.Context) error {
	f, err := a.storyForm(c)
	if err != nil {
		return err
	}
	return a.showForm(c, f, nil, nil)
}

// StoryPagesPage mengelola halaman satu cerita (daftar, tambah, ubah, urutan).
func (a *Admin) StoryPagesPage(c *web.Context) error { return a.showStoryPages(c, nil, nil) }

func (a *Admin) showStoryPages(c *web.Context, in *Input, err error) error {
	s, ferr := find(c.Context(), a.stories(), idParam(c, "id"), "Cerita tidak ditemukan")
	if ferr != nil {
		return web.Abort(http.StatusNotFound, "Cerita tidak ditemukan")
	}
	pages, perr := a.pagesOf(c.Context(), s.ID)
	if perr != nil {
		return perr
	}
	var editing *models.BlogStoryPage
	pid := int64(atoi(c.Query("edit"), 0))
	if p := idParam(c, "pageId"); p > 0 {
		pid = p
	}
	if pid > 0 {
		for i := range pages {
			if pages[i].ID == pid {
				editing = &pages[i]
			}
		}
	}
	f := Form{Title: "Tambah Halaman " + itoa(len(pages)+1), Action: "/admin/blog/stories/" + i64(s.ID) + "/pages", Multipart: true, Submit: "Simpan Halaman", Fields: []Field{
		{Name: "page_num", Label: "Nomor halaman", Type: "number", Value: itoa(len(pages) + 1), Min: "0"},
		{Name: "title", Label: "Judul halaman", Type: "text"},
		{Name: "content", Label: "Isi halaman", Type: "editor", Required: true, Upload: blogUpload},
		{Name: "image", Label: "Gambar (maks. 5MB)", Type: "file", Remove: "remove_image"},
	}}
	if editing != nil {
		f.Title = "Edit Halaman " + itoa(editing.PageNum)
		f.Action = "/admin/blog/stories/" + i64(s.ID) + "/pages/" + i64(editing.ID)
		f.Fields[0].Value, f.Fields[1].Value, f.Fields[2].Value, f.Fields[3].Img = itoa(editing.PageNum), deref(editing.Title), editing.Content, deref(editing.Image)
		f.Back = "/admin/blog/stories/" + i64(s.ID) + "/pages"
	}
	f.Errors = map[string]string{}
	data := web.Map{"Story": s, "Pages": pages, "Form": f, "Error": ""}
	if err != nil {
		e, ok := asErr(err)
		if !ok {
			a.log().Error("[ADMIN] "+err.Error(), "path", c.Request.URL.Path)
			e = fail(500, "Terjadi kesalahan server")
		}
		f.withInput(in)
		for k, v := range e.Fields {
			f.Errors[k] = v
		}
		if e.Field != "" {
			f.Errors[e.Field] = e.Msg
		}
		data["Form"], data["Error"] = f, e.Msg
		c.Status(e.Status)
	}
	return a.render(c, "admin/story-pages", "Halaman "+s.Title, data)
}

// SavePage menyimpan form halaman cerita (tambah atau ubah).
func (a *Admin) SavePage(op Op) web.Handler {
	return func(c *web.Context) error {
		in := read(c)
		out, err := op(c, in)
		if err != nil {
			return a.showStoryPages(c, in, err)
		}
		c.Session().Flash("status", out.Message)
		return c.Redirect("/admin/blog/stories/" + c.Param("id") + "/pages")
	}
}
