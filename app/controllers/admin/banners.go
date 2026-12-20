package admin

import (
	"net/http"
	"strings"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
)

// Banner beranda (app/api/admin/banners). Gambar ke Cloudinary folder "banners".

var bannerImage = imgCols{field: "image", remove: "remove_image", folder: "banners", url: "image", pid: "image_public_id"}

func (a *Admin) banners() *database.Query[models.Banner] {
	return database.For[models.Banner](a.App.DB)
}

func (a *Admin) listBanners(c *web.Context) (Out, error) {
	return list(a.banners().OrderBy("order").OrderBy("id").Get(c.Context()))
}

// checkLink menolak link selain http(s) dan path lokal (link tampil di beranda).
func checkLink(link string) *Err {
	if link == "" {
		return nil
	}
	l := strings.ToLower(link)
	if len(link) > 255 || !(strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") || (strings.HasPrefix(l, "/") && !strings.HasPrefix(l, "//"))) {
		return failOn(http.StatusBadRequest, "link", "Link harus diawali https:// atau / (maksimal 255 karakter)")
	}
	return nil
}

func (a *Admin) createBanner(c *web.Context, in *Input) (Out, error) {
	title := in.Str("title")
	if title == "" {
		return Out{}, failOn(http.StatusBadRequest, "title", "Judul banner wajib diisi")
	}
	if len(title) > 255 {
		return Out{}, failOn(http.StatusBadRequest, "title", "Judul maksimal 255 karakter")
	}
	link := in.Str("link")
	if e := checkLink(link); e != nil {
		return Out{}, e
	}
	vals := map[string]any{}
	fresh, _, err := a.changeImage(c, in, bannerImage, "", "", vals)
	if err != nil {
		return Out{}, err
	}
	row := models.Banner{Title: title, Order: int(in.Int("order")), IsActive: !in.IsFalse("is_active")}
	if d := in.Str("description"); d != "" {
		row.Description = &d
	}
	if link != "" {
		row.Link = &link
	}
	if fresh.URL != "" {
		row.Image = &fresh.URL
		if fresh.PublicID != "" {
			row.ImagePublicID = &fresh.PublicID
		}
	}
	if err := a.banners().Create(c.Context(), &row); err != nil {
		a.drop(c, fresh)
		return Out{}, err
	}
	return Out{Status: http.StatusCreated, Message: "Banner berhasil ditambahkan", Data: row}, nil
}

func (a *Admin) updateBanner(c *web.Context, in *Input) (Out, error) {
	b, err := find(c.Context(), a.banners(), idParam(c, "id"), "Banner tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	vals := map[string]any{}
	if in.Has("title") {
		t := in.Str("title")
		if t == "" {
			return Out{}, failOn(http.StatusBadRequest, "title", "Judul banner wajib diisi")
		}
		vals["title"] = t
	}
	if in.Has("description") {
		vals["description"] = in.StrOrNil("description")
	}
	if in.Has("link") {
		if e := checkLink(in.Str("link")); e != nil {
			return Out{}, e
		}
		vals["link"] = in.StrOrNil("link")
	}
	if in.Has("order") {
		vals["order"] = in.Int("order")
	}
	if in.Has("is_active") {
		vals["is_active"] = !in.IsFalse("is_active")
	}
	fresh, stale, err := a.changeImage(c, in, bannerImage, deref(b.Image), deref(b.ImagePublicID), vals)
	if err != nil {
		return Out{}, err
	}
	if len(vals) == 0 {
		return Out{}, fail(http.StatusBadRequest, "Tidak ada data untuk diperbarui")
	}
	if _, err := a.banners().Where("id", b.ID).Update(c.Context(), vals); err != nil {
		a.drop(c, fresh)
		return Out{}, err
	}
	a.drop(c, stale)
	row, err := a.banners().Find(c.Context(), b.ID)
	return Out{Message: "Banner berhasil diperbarui", Data: row}, err
}

func (a *Admin) deleteBanner(c *web.Context, _ *Input) (Out, error) {
	b, err := find(c.Context(), a.banners(), idParam(c, "id"), "Banner tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	if _, err := a.banners().Where("id", b.ID).Delete(c.Context()); err != nil {
		return Out{}, err
	}
	a.drop(c, image{URL: deref(b.Image), PublicID: deref(b.ImagePublicID)})
	return Out{Message: "Banner berhasil dihapus", NoData: true}, nil
}

func (a *Admin) BannersPage(c *web.Context) error {
	rows, err := a.banners().OrderBy("order").OrderBy("id").Get(c.Context())
	if err != nil {
		return err
	}
	l := List{Title: "Banner", Subtitle: "Banner promo di beranda",
		Buttons: []Action{{Label: "+ Tambah Banner", URL: "/admin/banners/new", Tone: "dark"}},
		Heads:   []string{"Banner", "Link", "Urutan", "Status", "Aksi"}}
	for _, b := range rows {
		st := yesNo(b.IsActive, "Aktif", "Nonaktif")
		l.Rows = append(l.Rows, Row{
			Cells: []Cell{{Text: b.Title, Sub: deref(b.Description), Img: deref(b.Image)}, {Sub: deref(b.Link)}, {Text: itoa(b.Order)}, {Badge: st.Text, Tone: st.Tone}},
			Actions: []Action{
				{Label: "Edit", URL: editURL("/admin/banners", b.ID), Tone: "warn"},
				{Label: "Delete", URL: "/admin/banners/" + i64(b.ID) + "/delete", Post: true, Tone: "danger", Confirm: "Hapus banner " + b.Title + "?"},
			},
		})
	}
	return a.render(c, "admin/list", "Banner", web.Map{"List": l})
}

func (a *Admin) bannerForm(c *web.Context) (Form, error) {
	f := Form{Title: "Tambah Banner", Action: "/admin/banners", Back: "/admin/banners", Multipart: true, Fields: []Field{
		{Name: "title", Label: "Judul", Type: "text", Required: true},
		{Name: "link", Label: "Link (opsional)", Type: "text", Placeholder: "https://... atau /mobile-legends"},
		{Name: "description", Label: "Deskripsi", Type: "textarea", Rows: 3},
		{Name: "image", Label: "Gambar (maks. 5MB)", Type: "file", Remove: "remove_image"},
		{Name: "order", Label: "Urutan", Type: "number", Value: "0"},
		{Name: "is_active", Label: "Aktif", Type: "checkbox", Checked: true},
	}}
	if id := idParam(c, "id"); id > 0 {
		b, err := find(c.Context(), a.banners(), id, "Banner tidak ditemukan")
		if err != nil {
			return f, web.Abort(http.StatusNotFound, "Banner tidak ditemukan")
		}
		f.Title, f.Action = "Edit Banner", "/admin/banners/"+i64(b.ID)
		f.Fields[0].Value, f.Fields[1].Value, f.Fields[2].Value = b.Title, deref(b.Link), deref(b.Description)
		f.Fields[3].Img, f.Fields[4].Value, f.Fields[5].Checked = deref(b.Image), itoa(b.Order), b.IsActive
	}
	return f, nil
}

func (a *Admin) BannerForm(c *web.Context) error {
	f, err := a.bannerForm(c)
	if err != nil {
		return err
	}
	return a.showForm(c, f, nil, nil)
}
