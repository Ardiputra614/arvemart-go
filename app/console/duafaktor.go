// Package console berisi perintah tambahan: go run . <nama>.
package console

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"

	"arvemart-go/app/models"
)

// Register mendaftarkan semua perintah aplikasi.
func Register(app *foundation.App) {
	app.Command("admin:2fa-mati", twoFactorOff)
	app.Command("gambar:r2", pindahR2)
}

// twoFactorOff mematikan verifikasi dua langkah satu akun, untuk admin yang
// kehilangan HP dan kode cadangannya:
//
//	go run . admin:2fa-mati --email admin@contoh.com
//
// Semua sesinya dikeluarkan. Admin masuk dengan password lalu menyalakannya
// lagi di /admin/keamanan.
func twoFactorOff(a *foundation.App, args []string) error {
	email := ""
	for i, arg := range args {
		if v, ok := strings.CutPrefix(arg, "--email="); ok {
			email = v
		} else if arg == "--email" && i+1 < len(args) {
			email = args[i+1]
		}
	}
	if email = strings.ToLower(strings.TrimSpace(email)); email == "" {
		return errors.New("pakai: admin:2fa-mati --email admin@contoh.com")
	}
	ctx := context.Background()
	u, err := models.Users().Where("email", email).First(ctx)
	if database.IsNotFound(err) {
		return fmt.Errorf("akun %s tidak ditemukan", email)
	} else if err != nil {
		return err
	}
	if err := auth.DisableTwoFactor(ctx, a.DB, u.ID); err != nil {
		return err
	}
	if err := auth.LogoutEverywhere(ctx, a.DB, u.ID); err != nil {
		return err
	}
	if _, err := auth.RevokeTokens(ctx, a.DB, u.ID); err != nil {
		return err
	}
	fmt.Println("Verifikasi dua langkah dimatikan untuk", email)
	return nil
}
