package models

import (
	"time"

	"github.com/Ardiputra614/arves-go/database"
)

// Peran pengguna, sama dengan kolom users.role di ARVEMART lama.
const (
	RoleUser       = "user"
	RoleSuperadmin = "superadmin"
	// RoleWriter hanya boleh menulis draf blog lewat token (bukan admin).
	RoleWriter = "penulis"
)

// User adalah pembeli atau admin. Tabel dan kolomnya sama dengan
// arvemart-nextjs, jadi akun dan password lama tetap bisa dipakai.
type User struct {
	database.Model
	database.SoftDeletes
	Name          string `db:"name" json:"name"`
	Email         string `db:"email" json:"email"`
	NoHp          string `db:"no_hp" json:"no_hp"`
	Password      string `db:"password" json:"-"`
	Role          string `db:"role" json:"role"`
	IsActive      bool   `db:"is_active" json:"is_active"`
	EmailVerified bool   `db:"email_verified" json:"email_verified"`
}

// IsAdmin memberi tahu apakah pengguna boleh membuka halaman admin.
func (u User) IsAdmin() bool { return u.Role == RoleSuperadmin }

// Users memulai query ke tabel users (baris terhapus tidak ikut).
func Users() *database.Query[User] { return database.For[User](database.Default()) }

// EmailVerification menyimpan hash token link verifikasi email (berlaku 1 jam).
type EmailVerification struct {
	ID        int64     `db:"id"`
	UserID    int64     `db:"user_id"`
	Token     string    `db:"token"`
	ExpiredAt time.Time `db:"expired_at"`
	CreatedAt time.Time `db:"created_at"`
}

// TableName memakai nama tabel lama.
func (EmailVerification) TableName() string { return "email_verifieds" }

// PasswordReset menyimpan hash token link reset password (berlaku 1 jam).
type PasswordReset struct {
	ID        int64     `db:"id"`
	UserID    int64     `db:"user_id"`
	Token     string    `db:"token"`
	ExpiredAt time.Time `db:"expired_at"`
	CreatedAt time.Time `db:"created_at"`
}

// TableName memakai nama tabel lama.
func (PasswordReset) TableName() string { return "password_resets" }
