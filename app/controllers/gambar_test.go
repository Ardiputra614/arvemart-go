package controllers

import "testing"

func TestUkuranGambar(t *testing.T) {
	const c = "https://res.cloudinary.com/toko/image/upload/"
	for _, k := range []struct {
		masuk         string
		lebar, tinggi int
		keluar        string
	}{
		{c + "v1/logo/ml.png", 400, 0, c + "f_auto,q_auto,c_limit,w_400/v1/logo/ml.png"},
		{c + "v1/banner/a.jpg", 1280, 720, c + "f_auto,q_auto,c_fill,g_auto,w_1280,h_720/v1/banner/a.jpg"},
		{c + "f_auto,w_90/v1/a.png", 400, 0, c + "f_auto,w_90/v1/a.png"},
		{c + "v1/ikon.svg", 400, 0, c + "v1/ikon.svg"},
		{"https://cdn.contoh.id/image/upload/a.png", 400, 0, "https://cdn.contoh.id/image/upload/a.png"},
		{"/uploads/a.png", 400, 0, "/uploads/a.png"},
		{"", 400, 0, ""},
	} {
		if got := UkuranGambar(k.masuk, k.lebar, k.tinggi); got != k.keluar {
			t.Errorf("UkuranGambar(%q, %d, %d) = %q, mau %q", k.masuk, k.lebar, k.tinggi, got, k.keluar)
		}
	}
}
