package controllers

import (
	"strconv"
	"strings"
)

// UkuranGambar menyisipkan transformasi Cloudinary ke URL gambar katalog supaya
// HP tidak mengunduh file asli. Transformasi Cloudinary harus berada di path
// (".../image/upload/<transformasi>/..."); parameter "?f_auto" tidak berpengaruh.
// URL selain Cloudinary, SVG, dan URL yang sudah bertransformasi dibiarkan.
//
// tinggi 0 = hanya perkecil selebar lebar (tidak pernah diperbesar);
// tinggi > 0 = potong pas lebar x tinggi (banner).
func UkuranGambar(u string, lebar, tinggi int) string {
	const tanda = "/image/upload/"
	i := strings.Index(u, tanda)
	if i < 0 || !strings.Contains(u[:i], "res.cloudinary.com") {
		return u
	}
	awal, sisa := u[:i+len(tanda)], u[i+len(tanda):]
	path, _, _ := strings.Cut(sisa, "?")
	if strings.HasSuffix(strings.ToLower(path), ".svg") {
		return u
	}
	if pertama, _, _ := strings.Cut(path, "/"); strings.Contains(pertama, ",") || strings.HasPrefix(pertama, "f_") || strings.HasPrefix(pertama, "w_") {
		return u
	}
	t := "f_auto,q_auto,c_limit,w_" + strconv.Itoa(lebar)
	if tinggi > 0 {
		t = "f_auto,q_auto,c_fill,g_auto,w_" + strconv.Itoa(lebar) + ",h_" + strconv.Itoa(tinggi)
	}
	return awal + t + "/" + sisa
}
