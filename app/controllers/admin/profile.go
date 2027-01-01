package admin

import (
	"net/url"
	"strings"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/controllers"
	"arvemart-go/app/models"
)

// Profil admin sendiri (app/admin/profile), aturannya sama dengan PUT
// /api/me: ganti email atau password butuh password lama, email baru harus
// diverifikasi ulang.

func (a *Admin) profileForm(c *web.Context) Form {
	u := me(c)
	return Form{Title: "Edit Profil", Subtitle: "Akun admin yang sedang login", Action: "/admin/profile", Back: "/admin/dashboard", Fields: []Field{
		{Name: "name", Label: "Nama", Type: "text", Required: true, Value: u.Name},
		{Name: "email", Label: "Email", Type: "email", Required: true, Value: u.Email, Help: "Email baru harus diverifikasi ulang sebelum bisa login lagi"},
		{Name: "no_hp", Label: "No HP", Type: "text", Value: u.NoHp},
		{Name: "current_password", Label: "Password saat ini", Type: "password", Help: "Wajib jika mengganti email atau password"},
		{Name: "new_password", Label: "Password baru", Type: "password", Help: "Kosongkan jika tidak diganti (minimal 8 karakter)"},
	}}
}

func (a *Admin) ProfilePage(c *web.Context) error { return a.showForm(c, a.profileForm(c), nil, nil) }

func (a *Admin) SaveProfile(c *web.Context) error {
	in := read(c)
	u := me(c)
	vals := map[string]any{}
	err := func() error {
		if n := in.Str("name"); n != "" && n != u.Name {
			if len([]rune(n)) > 100 {
				return invalid1("name", "Nama terlalu panjang")
			}
			vals["name"] = n
		}
		if hp := in.Str("no_hp"); hp != u.NoHp {
			if len(hp) > 20 {
				return invalid1("no_hp", "Nomor HP terlalu panjang")
			}
			vals["no_hp"] = hp
		}
		e := strings.ToLower(in.Str("email"))
		np := in.Raw("new_password")
		gantiEmail := e != "" && e != u.Email
		// Email dipakai untuk reset password, jadi menggantinya juga butuh
		// password saat ini.
		if gantiEmail || np != "" {
			cur := in.Raw("current_password")
			if cur == "" {
				return invalid1("current_password", "Password saat ini wajib diisi")
			}
			if wait := a.Guard.AllowUser(c); wait > 0 {
				return invalid1("current_password", controllers.PesanTunggu(wait))
			}
			if !auth.Check(u.Password, cur) {
				return invalid1("current_password", "Password saat ini salah")
			}
			a.Guard.PassedUser(c)
		}
		if gantiEmail {
			if !validEmail(e) {
				return invalid1("email", "Format email tidak valid")
			}
			if a.emailTaken(c, e, u.ID) {
				return invalid1("email", "Email sudah digunakan")
			}
			vals["email"], vals["email_verified"] = e, false
		}
		if np != "" {
			if msg := models.PasswordError(np); msg != "" {
				return invalid1("new_password", msg)
			}
			hash, err := auth.Hash(np)
			if err != nil {
				return err
			}
			vals["password"] = hash
		}
		return nil
	}()
	if err != nil {
		return a.showForm(c, a.profileForm(c), in, err)
	}
	if len(vals) == 0 {
		c.Session().Flash("status", "Tidak ada perubahan")
		return c.Redirect("/admin/profile")
	}
	if _, err := a.users().Where("id", u.ID).Update(c.Context(), vals); err != nil {
		return err
	}
	if vals["password"] != nil {
		if _, err := auth.LogoutOthers(c, a.App.DB); err != nil {
			return err
		}
		if _, err := auth.RevokeTokens(c.Context(), a.App.DB, u.ID); err != nil {
			return err
		}
		auth.RotateSession(c)
	}
	if e, ok := vals["email"].(string); ok {
		c.Session().Flash("status", "Email diubah. Verifikasi email baru kamu.")
		return c.Redirect("/verify-email?email=" + url.QueryEscape(e))
	}
	c.Session().Flash("status", "Profil berhasil diperbarui")
	return c.Redirect("/admin/profile")
}
