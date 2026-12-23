package admin

import (
	"encoding/base64"
	"html/template"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/web"
	qrcode "github.com/skip2/go-qrcode"

	"arvemart-go/app/controllers"
	"arvemart-go/app/models"
)

// Verifikasi dua langkah (2FA) untuk akun admin. Kode dari aplikasi
// authenticator diminta setelah password (lihat AuthController.Code).

// SecurityPage menampilkan status 2FA, atau QR untuk menyalakannya.
func (a *Admin) SecurityPage(c *web.Context) error { return a.security(c, "", nil) }

func (a *Admin) security(c *web.Context, msg string, recovery []string) error {
	u, ctx := me(c), c.Context()
	secret, err := auth.SetupTwoFactor(ctx, a.App.DB, u.ID)
	if err != nil {
		return err
	}
	devices, err := a.appDevices(ctx, u.ID)
	if err != nil {
		return err
	}
	data := web.Map{"On": secret == "", "Error": msg, "Recovery": recovery, "Devices": devices}
	if secret == "" {
		if data["Left"], err = auth.RecoveryLeft(ctx, a.App.DB, u.ID); err != nil {
			return err
		}
	} else {
		png, err := qrcode.Encode(auth.TOTPURL(models.Profil(ctx).ApplicationName, u.Email, secret), qrcode.Medium, 220)
		if err != nil {
			return err
		}
		data["Secret"] = secret
		data["QR"] = template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(png)) // #nosec G203 -- gambar buatan sendiri
	}
	if msg != "" {
		c.Status(422)
	}
	return a.render(c, "admin/keamanan", "Keamanan akun", data)
}

// EnableTwoFactor menyalakan 2FA setelah password dan kode pertama cocok.
// Kode cadangan hanya tampil di jawaban ini.
func (a *Admin) EnableTwoFactor(c *web.Context) error {
	in, u := read(c), me(c)
	if msg := a.wrongPassword(c, u.Password, in.Raw("password")); msg != "" {
		return a.security(c, msg, nil)
	}
	recovery, ok, err := auth.EnableTwoFactor(c.Context(), a.App.DB, u.ID, in.Str("kode"))
	if err != nil {
		return err
	}
	if !ok {
		return a.security(c, "Kode tidak cocok. Pastikan jam di HP kamu otomatis, lalu coba kode berikutnya.", nil)
	}
	if err := a.newSession(c); err != nil {
		return err
	}
	a.audit(c, "user.2fa_on", "user", u.ID, nil, nil, nil)
	return a.security(c, "", recovery)
}

// DisableTwoFactor mematikan 2FA; butuh password dan kode yang berlaku.
func (a *Admin) DisableTwoFactor(c *web.Context) error {
	in, u := read(c), me(c)
	if msg := a.wrongPassword(c, u.Password, in.Raw("password")); msg != "" {
		return a.security(c, msg, nil)
	}
	ok, err := auth.CheckTwoFactor(c.Context(), a.App.DB, u.ID, in.Str("kode"))
	if err == auth.ErrTwoFactorPaused {
		return a.security(c, "Terlalu banyak kode salah. Coba lagi 15 menit lagi.", nil)
	} else if err != nil {
		return err
	}
	if !ok {
		return a.security(c, "Kode tidak cocok atau sudah dipakai", nil)
	}
	if err := auth.DisableTwoFactor(c.Context(), a.App.DB, u.ID); err != nil {
		return err
	}
	if err := a.newSession(c); err != nil {
		return err
	}
	a.audit(c, "user.2fa_off", "user", u.ID, nil, nil, nil)
	c.Session().Flash("status", "Verifikasi dua langkah dimatikan")
	return c.Redirect("/admin/keamanan")
}

// wrongPassword memeriksa password yang diketik ulang dan mengembalikan
// pesan salahnya, atau "" bila benar. Tebakan dibatasi per pengguna.
func (a *Admin) wrongPassword(c *web.Context, hash, typed string) string {
	if wait := a.Guard.AllowUser(c); wait > 0 {
		return controllers.PesanTunggu(wait)
	}
	if !auth.Check(hash, typed) {
		return "Password salah"
	}
	a.Guard.PassedUser(c)
	return ""
}

// newSession mengeluarkan perangkat lain dan memberi browser ini kunci baru.
func (a *Admin) newSession(c *web.Context) error {
	if _, err := auth.LogoutOthers(c, a.App.DB); err != nil {
		return err
	}
	if _, err := auth.RevokeTokens(c.Context(), a.App.DB, me(c).ID); err != nil {
		return err
	}
	auth.RotateSession(c)
	return nil
}
