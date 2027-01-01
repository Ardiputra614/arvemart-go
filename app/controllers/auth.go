package controllers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"html/template"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/mail"
	"github.com/Ardiputra614/arves-go/seo"
	"github.com/Ardiputra614/arves-go/validate"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
)

// AuthController menangani daftar, masuk, keluar, verifikasi email dan
// reset password. Alurnya sama dengan arvemart-nextjs: token acak dikirim
// lewat email, yang disimpan hanya hash SHA-256 di email_verifieds dan
// password_resets, dan berlaku 1 jam. Link lama /verify?token= dan
// /reset-password?token= tetap berlaku.
type AuthController struct {
	App   *foundation.App
	Guard *auth.Guard // batas tebakan password per akun, satu untuk seluruh app
}

const tokenTTL = time.Hour

// jedaEmail: paling cepat satu email verifikasi atau reset per akun dalam
// jeda ini, supaya kotak masuk orang lain tidak bisa dibanjiri dari banyak
// alamat IP (batas rute hanya per IP).
const jedaEmail = 2 * time.Minute

// baruDikirim: token yang berlaku sampai expiredAt dibuat dalam jedaEmail.
func baruDikirim(expiredAt time.Time) bool {
	return time.Until(expiredAt) > tokenTTL-jedaEmail
}

type registerForm struct {
	Name     string `form:"name" validate:"required,max=100"`
	Email    string `form:"email" validate:"required,email,max=191"`
	NoHp     string `form:"no_hp" validate:"required,max=20"`
	Password string `form:"password" validate:"required,min=8,maxbytes=72"`
}

type loginForm struct {
	Email    string `form:"email" validate:"required,email"`
	Password string `form:"password" validate:"required"`
	Remember bool   `form:"remember"`
}

type codeForm struct {
	Kode string `form:"kode" validate:"required,max=20"`
}

type emailForm struct {
	Email string `form:"email" validate:"required,email"`
}

type resetForm struct {
	Token                string `form:"token" validate:"required"`
	Password             string `form:"password" validate:"required,min=8,maxbytes=72,confirmed"`
	PasswordConfirmation string `form:"password_confirmation"`
}

func noIndex(title string) seo.Meta { return seo.Meta{Title: title, NoIndex: true} }

func fieldError(field, msg string) error {
	e := validate.Errors{}
	e.Add(field, msg)
	return e
}

// ShowRegister menampilkan form daftar.
func (AuthController) ShowRegister(c *web.Context) error {
	return page(c, "auth/register", noIndex("Daftar"), nil)
}

// Register membuat akun lalu mengirim link verifikasi email.
func (a AuthController) Register(c *web.Context) error {
	var f registerForm
	if err := c.Validate(&f); err != nil {
		return err
	}
	email := strings.ToLower(strings.TrimSpace(f.Email))
	if taken, err := models.Users().Where("email", email).Exists(c.Context()); err != nil {
		return err
	} else if taken {
		return fieldError("email", "Email sudah terdaftar")
	}
	hash, err := auth.Hash(f.Password)
	if err != nil {
		return err
	}
	u := models.User{Name: strings.TrimSpace(f.Name), Email: email, NoHp: strings.TrimSpace(f.NoHp),
		Password: hash, Role: models.RoleUser, IsActive: true}
	if err := models.Users().Create(c.Context(), &u); err != nil {
		return err
	}
	if err := a.sendVerification(c.Context(), u); err != nil {
		return err
	}
	return c.Redirect("/verify-email?email=" + url.QueryEscape(email))
}

// ShowLogin menampilkan form masuk.
func (AuthController) ShowLogin(c *web.Context) error {
	return page(c, "auth/login", noIndex("Masuk"), nil)
}

// Login memeriksa password. Pesan salah sama untuk email dan password
// supaya orang lain tidak bisa menebak akun yang terdaftar. Tebakan dibatasi
// per akun (Guard), selain batas per IP di rutenya.
func (a AuthController) Login(c *web.Context) error {
	var f loginForm
	if err := c.Validate(&f); err != nil {
		return err
	}
	email := strings.ToLower(strings.TrimSpace(f.Email))
	if wait := a.Guard.Allow(c, email); wait > 0 {
		return fieldError("email", PesanTunggu(wait))
	}
	u, err := models.Users().Where("email", email).First(c.Context())
	hash := auth.DummyHash
	if err == nil {
		hash = u.Password
	} else if !database.IsNotFound(err) {
		return err
	}
	if !auth.Check(hash, f.Password) || err != nil {
		return fieldError("email", "Email atau password salah")
	}
	a.Guard.Passed(c, email)
	if !u.EmailVerified {
		c.Session().Flash("status", "Email belum diverifikasi. Cek email kamu atau kirim ulang link di bawah.")
		return c.Redirect("/verify-email?email=" + url.QueryEscape(email))
	}
	if !u.IsActive {
		return fieldError("email", "Akun kamu dinonaktifkan")
	}
	remember := time.Duration(0)
	if f.Remember {
		remember = 30 * 24 * time.Hour
	}
	on, err := auth.TwoFactorOn(c.Context(), a.App.DB, u.ID)
	if err != nil {
		return err
	}
	if on {
		auth.BeginTwoFactor(c, u.ID, remember)
		return c.Redirect("/login/kode")
	}
	auth.Login(c, u.ID)
	if remember > 0 {
		auth.Remember(c, remember)
	}
	return c.Redirect(auth.Intended(c, "/"))
}

// ShowCode meminta kode dari aplikasi authenticator setelah password benar.
func (AuthController) ShowCode(c *web.Context) error {
	if _, ok := auth.PendingTwoFactor(c); !ok {
		return c.Redirect("/login")
	}
	return page(c, "auth/kode", noIndex("Kode verifikasi"), nil)
}

// Code memeriksa kode lalu memasukkan pengguna. Tebakan dibatasi per akun
// oleh auth.CheckTwoFactor, selain batas per IP di rutenya.
func (a AuthController) Code(c *web.Context) error {
	id, ok := auth.PendingTwoFactor(c)
	if !ok {
		return c.Redirect("/login")
	}
	var f codeForm
	if err := c.Validate(&f); err != nil {
		return err
	}
	u, err := models.Users().Find(c.Context(), id)
	if err != nil || !u.IsActive {
		auth.Logout(c)
		return c.Redirect("/login")
	}
	ok, err = auth.CheckTwoFactor(c.Context(), a.App.DB, id, f.Kode)
	if errors.Is(err, auth.ErrTwoFactorPaused) {
		return fieldError("kode", "Terlalu banyak kode salah. Coba lagi 15 menit lagi.")
	} else if err != nil {
		return err
	}
	if !ok {
		return fieldError("kode", "Kode salah atau sudah dipakai")
	}
	if !auth.FinishTwoFactor(c) {
		return c.Redirect("/login")
	}
	return c.Redirect("/")
}

// Logout mengakhiri sesi.
func (AuthController) Logout(c *web.Context) error {
	auth.Logout(c)
	return c.Redirect("/")
}

// ---- verifikasi email ----

// VerifyNotice meminta pengguna membuka link di email, dengan tombol kirim ulang.
func (AuthController) VerifyNotice(c *web.Context) error {
	return page(c, "auth/verify-email", noIndex("Verifikasi email"), web.Map{"Email": c.Query("email")})
}

// Resend mengirim ulang link verifikasi. Jawabannya selalu sama supaya
// halaman ini tidak bisa dipakai untuk mencari akun.
func (a AuthController) Resend(c *web.Context) error {
	var f emailForm
	if err := c.Validate(&f); err != nil {
		return err
	}
	email := strings.ToLower(strings.TrimSpace(f.Email))
	u, err := models.Users().Where("email", email).First(c.Context())
	if err == nil && !u.EmailVerified {
		if err := a.sendVerification(c.Context(), u); err != nil {
			return err
		}
	} else if err != nil && !database.IsNotFound(err) {
		return err
	}
	c.Session().Flash("status", "Jika email terdaftar dan belum diverifikasi, link baru sudah dikirim.")
	return c.Redirect("/verify-email?email=" + url.QueryEscape(email))
}

// Verify menandai email terverifikasi jika token benar dan belum kedaluwarsa.
func (a AuthController) Verify(c *web.Context) error {
	ok, err := a.useVerifyToken(c.Context(), c.Query("token"))
	if err != nil {
		return err
	}
	return page(c, "auth/verified", noIndex("Verifikasi email"), web.Map{"OK": ok})
}

func (a AuthController) useVerifyToken(ctx context.Context, token string) (bool, error) {
	if token == "" {
		return false, nil
	}
	q := database.For[models.EmailVerification](a.App.DB)
	v, err := q.Where("token", hashToken(token)).First(ctx)
	if database.IsNotFound(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if time.Now().After(v.ExpiredAt) {
		return false, nil
	}
	if _, err := models.Users().Where("id", v.UserID).Update(ctx, map[string]any{"email_verified": true}); err != nil {
		return false, err
	}
	_, err = database.For[models.EmailVerification](a.App.DB).Where("user_id", v.UserID).Delete(ctx)
	return err == nil, err
}

func (a AuthController) sendVerification(ctx context.Context, u models.User) error {
	token, err := newToken()
	if err != nil {
		return err
	}
	lama, err := database.For[models.EmailVerification](a.App.DB).Where("user_id", u.ID).OrderBy("-id").First(ctx)
	if err == nil && baruDikirim(lama.ExpiredAt) {
		return nil
	} else if err != nil && !database.IsNotFound(err) {
		return err
	}
	q := database.For[models.EmailVerification](a.App.DB)
	if _, err := q.Where("user_id", u.ID).Delete(ctx); err != nil {
		return err
	}
	row := models.EmailVerification{UserID: u.ID, Token: hashToken(token), ExpiredAt: time.Now().Add(tokenTTL)}
	if err := database.For[models.EmailVerification](a.App.DB).Create(ctx, &row); err != nil {
		return err
	}
	link := a.App.Config.URL + "/verify?token=" + token
	return a.send(ctx, u.Email, "Verifikasi Email",
		"Terima kasih telah mendaftar! Klik tombol di bawah dalam 1 jam untuk memverifikasi email kamu.",
		"Verifikasi Email", link)
}

// ---- lupa dan reset password ----

// ShowForgot meminta alamat email.
func (AuthController) ShowForgot(c *web.Context) error {
	return page(c, "auth/forgot", noIndex("Lupa password"), nil)
}

// SendReset mengirim link reset. Jawabannya sama untuk email terdaftar
// atau tidak, supaya halaman ini tidak bisa dipakai untuk mencari akun.
func (a AuthController) SendReset(c *web.Context) error {
	var f emailForm
	if err := c.Validate(&f); err != nil {
		return err
	}
	ctx := c.Context()
	u, err := models.Users().Where("email", strings.ToLower(strings.TrimSpace(f.Email))).First(ctx)
	if err == nil {
		if err := a.sendReset(ctx, u); err != nil {
			return err
		}
	} else if !database.IsNotFound(err) {
		return err
	}
	c.Session().Flash("status", "Jika email terdaftar, link reset password sudah dikirim.")
	return c.Redirect("/forgot-password")
}

func (a AuthController) sendReset(ctx context.Context, u models.User) error {
	token, err := newToken()
	if err != nil {
		return err
	}
	lama, err := database.For[models.PasswordReset](a.App.DB).Where("user_id", u.ID).OrderBy("-id").First(ctx)
	if err == nil && baruDikirim(lama.ExpiredAt) {
		return nil
	} else if err != nil && !database.IsNotFound(err) {
		return err
	}
	if _, err := database.For[models.PasswordReset](a.App.DB).Where("user_id", u.ID).Delete(ctx); err != nil {
		return err
	}
	row := models.PasswordReset{UserID: u.ID, Token: hashToken(token), ExpiredAt: time.Now().Add(tokenTTL)}
	if err := database.For[models.PasswordReset](a.App.DB).Create(ctx, &row); err != nil {
		return err
	}
	link := a.App.Config.URL + "/reset-password?token=" + token
	return a.send(ctx, u.Email, "Reset Password",
		"Kami menerima permintaan reset password. Klik tombol di bawah dalam 1 jam untuk membuat password baru. Abaikan email ini jika kamu tidak memintanya.",
		"Reset Password", link)
}

// ShowReset menampilkan form password baru.
func (a AuthController) ShowReset(c *web.Context) error {
	return page(c, "auth/reset", noIndex("Password baru"), web.Map{"Token": c.Query("token")})
}

// Reset menyimpan password baru. Token langsung dihapus sehingga link
// hanya bisa dipakai sekali.
func (a AuthController) Reset(c *web.Context) error {
	var f resetForm
	if err := c.Validate(&f); err != nil {
		return err
	}
	ctx := c.Context()
	r, err := database.For[models.PasswordReset](a.App.DB).Where("token", hashToken(f.Token)).First(ctx)
	if database.IsNotFound(err) || (err == nil && time.Now().After(r.ExpiredAt)) {
		return fieldError("password", "Link reset tidak valid atau sudah kedaluwarsa. Minta link baru.")
	} else if err != nil {
		return err
	}
	hash, err := auth.Hash(f.Password)
	if err != nil {
		return err
	}
	u, err := models.Users().Find(ctx, r.UserID)
	if database.IsNotFound(err) { // akunnya sudah dihapus
		return fieldError("password", "Link reset tidak valid atau sudah kedaluwarsa. Minta link baru.")
	} else if err != nil {
		return err
	}
	if _, err := models.Users().Where("id", u.ID).Update(ctx, map[string]any{"password": hash}); err != nil {
		return err
	}
	if _, err := database.For[models.PasswordReset](a.App.DB).Where("user_id", r.UserID).Delete(ctx); err != nil {
		return err
	}
	// Siapa pun yang masih masuk dengan password lama dikeluarkan.
	if err := auth.LogoutEverywhere(ctx, a.App.DB, r.UserID); err != nil {
		return err
	}
	if _, err := auth.RevokeTokens(ctx, a.App.DB, r.UserID); err != nil {
		return err
	}
	auth.Logout(c)
	a.Guard.Passed(c, u.Email) // pemilik akun bisa masuk walau orang lain menghabiskan jatah tebakan
	c.Session().Flash("status", "Password berhasil diganti. Silakan masuk dengan password baru.")
	return c.Redirect("/login")
}

// ---- email ----

var emailTpl = template.Must(template.New("email").Parse(`<!doctype html><html><body style="font-family:Arial,sans-serif;background:#f4f4f5;padding:24px">
<div style="max-width:480px;margin:auto;background:#fff;border-radius:12px;padding:24px">
<h2 style="margin-top:0">{{.Heading}}</h2><p>{{.Body}}</p>
<p><a href="{{.Link}}" style="display:inline-block;background:#2563eb;color:#fff;padding:12px 20px;border-radius:8px;text-decoration:none">{{.Button}}</a></p>
<p style="font-size:12px;color:#71717a">Atau buka: {{.Link}}</p>
<p style="font-size:12px;color:#71717a">{{.App}}</p></div></body></html>`))

func (a AuthController) send(ctx context.Context, to, heading, body, button, link string) error {
	app := models.Profil(ctx).ApplicationName
	var html strings.Builder
	if err := emailTpl.Execute(&html, map[string]string{"Heading": heading, "Body": body, "Button": button, "Link": link, "App": app}); err != nil {
		return err
	}
	// Lewat antrean: pengunjung tidak menunggu server email, dan lama jawaban
	// tidak menunjukkan email mana yang terdaftar.
	err := a.App.MailLater(ctx, mail.Message{
		To: []string{to}, Subject: heading + " - " + app,
		HTML: html.String(), Text: body + "\n\n" + link,
	})
	if err != nil {
		// Sama dengan aplikasi lama: gagal kirim email tidak menggagalkan daftar,
		// tapi dicatat supaya admin tahu SMTP bermasalah.
		slog.Error("kirim email gagal", "to", to, "subject", heading, "err", err)
	}
	return nil
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
