package admin

import (
	"context"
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
		if taken, err := a.namaKategoriDipakai(c.Context(), row.ID, name); err != nil {
			return Out{}, err
		} else if taken {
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

// namaKategoriDipakai: nama dipakai kategori lain yang belum dihapus. Nama
// yang tidak diubah selalu boleh disimpan, juga bila sudah ada kembarannya.
func (a *Admin) namaKategoriDipakai(ctx context.Context, id int64, name string) (bool, error) {
	if id != 0 {
		now, err := a.categories().Find(ctx, id)
		if err != nil || now.Name == name {
			return false, err
		}
	}
	return a.categories().Where("name", name).Where("id", "!=", id).Exists(ctx)
}
