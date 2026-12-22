package models

import (
	"fmt"

	"github.com/Ardiputra614/arves-go/auth"
)

// MinPassword adalah panjang minimal password baru. Password lama yang
// lebih pendek tetap bisa dipakai masuk.
const MinPassword = 8

// PasswordError memeriksa password baru dan mengembalikan pesannya, atau ""
// bila boleh dipakai. Batas atasnya dari bcrypt.
func PasswordError(p string) string {
	if len([]rune(p)) < MinPassword {
		return fmt.Sprintf("Password minimal %d karakter", MinPassword)
	}
	if len(p) > auth.MaxPassword {
		return "Password terlalu panjang"
	}
	return ""
}
