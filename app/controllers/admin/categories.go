package admin

import (
	"net/http"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
)

// Kategori layanan (app/api/admin/categories).

func (a *Admin) categories() *database.Query[models.Category] {
	return database.For[models.Category](a.App.DB)
}

func (a *Admin) listCategories(c *web.Context) (Out, error) {
	return list(a.categories().OrderBy("name").Get(c.Context()))
}

func (a *Admin) createCategory(c *web.Context, in *Input) (Out, error) {
	name := in.Str("name")
	if name == "" {
		return Out{}, failOn(http.StatusBadRequest, "name", "Category name wajib diisi")
	}
	if len(name) > 255 {
		return Out{}, failOn(http.StatusBadRequest, "name", "Nama terlalu panjang")
	}
	if n, err := a.categories().Where("name", name).Count(c.Context()); err != nil || n > 0 {
		if err != nil {
			return Out{}, err
		}
		return Out{}, failOn(http.StatusBadRequest, "name", "Category dengan nama tersebut sudah ada")
	}
	row := models.Category{Name: name, IsActive: !in.IsFalse("is_active")}
	if err := a.categories().Create(c.Context(), &row); err != nil {
		return Out{}, err
	}
	return Out{Status: http.StatusCreated, Message: "Category berhasil ditambahkan", Data: row}, nil
}

func (a *Admin) updateCategory(c *web.Context, in *Input) (Out, error) {
	id := idParam(c, "id")
	row, err := find(c.Context(), a.categories(), id, "Category tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	vals := map[string]any{}
	if in.Has("name") {
		name := in.Str("name")
		if name == "" {
			return Out{}, failOn(http.StatusBadRequest, "name", "Category name wajib diisi")
		}
		if n, _ := a.categories().Where("name", name).Where("id", "!=", id).Count(c.Context()); n > 0 {
			return Out{}, failOn(http.StatusBadRequest, "name", "Category dengan nama tersebut sudah ada")
		}
		vals["name"] = name
	}
	if in.Has("is_active") {
		vals["is_active"] = !in.IsFalse("is_active")
	}
	if len(vals) == 0 {
		return Out{}, fail(http.StatusBadRequest, "Tidak ada data untuk diperbarui")
	}
	if _, err := a.categories().Where("id", row.ID).Update(c.Context(), vals); err != nil {
		return Out{}, err
	}
	fresh, err := a.categories().Find(c.Context(), row.ID)
	return Out{Message: "Category berhasil diperbarui", Data: fresh}, err
}

// deleteCategory: soft delete karena kategori dipakai layanan dan transaksi.
func (a *Admin) deleteCategory(c *web.Context, _ *Input) (Out, error) {
	row, err := find(c.Context(), a.categories(), idParam(c, "id"), "Category tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	if _, err := a.categories().Where("id", row.ID).Delete(c.Context()); err != nil {
		return Out{}, err
	}
	return Out{Message: "Category berhasil dihapus", NoData: true}, nil
}

// ---- halaman ----

func (a *Admin) CategoriesPage(c *web.Context) error {
	q := a.categories().OrderBy("name")
	if s := c.Query("search"); s != "" {
		q = q.WhereContains(s, "name")
	}
	rows, err := q.Get(c.Context())
	if err != nil {
		return err
	}
	// jumlah layanan per kategori
	svcs, err := database.For[models.Service](a.App.DB).Select("id", "category_id").Get(c.Context())
	if err != nil {
		return err
	}
	count := map[int64]int{}
	for _, s := range svcs {
		count[s.CategoryID]++
	}
	l := List{Title: "Category Management", Subtitle: "Kategori layanan di halaman toko",
		Buttons:      []Action{{Label: "+ Tambah Kategori", URL: "/admin/categories/new", Tone: "dark"}},
		Filters:      []Filter{{Name: "search", Label: "Cari kategori...", Value: c.Query("search")}},
		FilterAction: "/admin/categories",
		Heads:        []string{"Nama", "Status", "Layanan", "Dibuat", "Aksi"}}
	for _, r := range rows {
		b := yesNo(r.IsActive, "Active", "Inactive")
		l.Rows = append(l.Rows, Row{
			Cells: []Cell{{Text: r.Name}, {Badge: b.Text, Tone: b.Tone}, {Text: itoa(count[r.ID])}, {Sub: tanggal(r.CreatedAt)}},
			Actions: []Action{
				{Label: "Edit", URL: editURL("/admin/categories", r.ID), Tone: "warn"},
				{Label: "Delete", URL: "/admin/categories/" + i64(r.ID) + "/delete", Post: true, Tone: "danger", Confirm: "Hapus kategori " + r.Name + "?"},
			},
		})
	}
	return a.render(c, "admin/list", "Category", web.Map{"List": l})
}

func (a *Admin) categoryForm(c *web.Context) (Form, error) {
	f := Form{Title: "Tambah Kategori", Action: "/admin/categories", Back: "/admin/categories",
		Fields: []Field{{Name: "name", Label: "Nama kategori", Type: "text", Required: true, Wide: true}, {Name: "is_active", Label: "Aktif", Type: "checkbox", Checked: true}}}
	if id := idParam(c, "id"); id > 0 {
		r, err := find(c.Context(), a.categories(), id, "Category tidak ditemukan")
		if err != nil {
			return f, web.Abort(http.StatusNotFound, "Category tidak ditemukan")
		}
		f.Title, f.Action = "Edit Kategori", "/admin/categories/"+i64(r.ID)
		f.Fields[0].Value, f.Fields[1].Checked = r.Name, r.IsActive
	}
	return f, nil
}

func (a *Admin) CategoryForm(c *web.Context) error {
	f, err := a.categoryForm(c)
	if err != nil {
		return err
	}
	return a.showForm(c, f, nil, nil)
}
