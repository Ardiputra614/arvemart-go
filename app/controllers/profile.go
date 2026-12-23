package controllers

import (
	"strings"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
)

// ProfileController mengubah nama, nomor HP dan password pengguna.
type ProfileController struct {
	App   *foundation.App
	Guard *auth.Guard
}

type profileForm struct {
	Name            string `form:"name" validate:"required,max=100"`
	NoHp            string `form:"no_hp" validate:"required,max=20"`
	CurrentPassword string `form:"current_password"`
	NewPassword     string `form:"new_password" validate:"omitempty,min=8,maxbytes=72"`
}

// Show menampilkan halaman profil.
func (ProfileController) Show(c *web.Context) error {
	return page(c, "profile", noIndex("Profil"), nil)
}

// Update menyimpan profil. Password baru hanya diganti jika password lama benar.
func (p ProfileController) Update(c *web.Context) error {
	var f profileForm
	if err := c.Validate(&f); err != nil {
		return err
	}
	ctx := c.Context()
	u, err := models.Users().Find(ctx, auth.ID(c))
	if err != nil {
		return err
	}
	values := map[string]any{"name": strings.TrimSpace(f.Name), "no_hp": strings.TrimSpace(f.NoHp)}
	if f.NewPassword != "" {
		if wait := p.Guard.AllowUser(c); wait > 0 {
			return fieldError("current_password", PesanTunggu(wait))
		}
		if !auth.Check(u.Password, f.CurrentPassword) {
			return fieldError("current_password", "Password lama salah")
		}
		p.Guard.PassedUser(c)
		hash, err := auth.Hash(f.NewPassword)
		if err != nil {
			return err
		}
		values["password"] = hash
	}
	if _, err := models.Users().Where("id", u.ID).Update(ctx, values); err != nil {
		return err
	}
	if values["password"] != nil {
		if err := logoutOthers(c, p.App.DB); err != nil {
			return err
		}
	}
	c.Session().Flash("status", "Profil disimpan.")
	return c.Redirect("/profile")
}
