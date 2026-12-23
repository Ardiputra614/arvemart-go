package controllers

import (
	"math"
	"strconv"
	"time"
)

// PesanTunggu adalah pesan saat auth.Guard menghentikan tebakan password.
// Selalu bahasa Indonesia seperti pesan lain, apa pun isi APP_LANG.
func PesanTunggu(wait time.Duration) string {
	menit := max(int(math.Ceil(wait.Minutes())), 1)
	return "Terlalu banyak percobaan. Coba lagi " + strconv.Itoa(menit) + " menit lagi."
}
