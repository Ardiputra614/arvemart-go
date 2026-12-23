package controllers

import (
	"html/template"
	"strconv"
	"time"

	"arvemart-go/app/sanitasi"
	"arvemart-go/app/services/wa"
)

// Funcs adalah helper template tambahan (dipasang di main.go):
//
//	str   isi *string atau "" jika nil
//	rp    "Rp 15.000" seperti FormatRupiah di Next (dibulatkan)
//	tgl   "20 Desember 2026 14.05" di zona waktu toko
//	tglp  "20 Des 2026 14.05"
//	num   angka dengan titik ribuan tanpa "Rp"
//	aman  HTML dari admin (blog, kebijakan) yang sudah dibersihkan
//	teks  isi HTML sebagai teks polos (cuplikan)
//	gambar URL Cloudinary diperkecil selebar N piksel
func Funcs(loc *time.Location) template.FuncMap {
	if loc == nil {
		loc = time.UTC
	}
	return template.FuncMap{
		"str": func(p *string) string {
			if p == nil {
				return ""
			}
			return *p
		},
		"rp":     func(v any) string { return "Rp " + wa.Rupiah(toFloat(v)) },
		"num":    func(v any) string { return wa.Rupiah(toFloat(v)) },
		"tgl":    func(t any) string { return TanggalID(toTime(t), loc, false) },
		"tglp":   func(t any) string { return TanggalID(toTime(t), loc, true) },
		"aman":   sanitasi.Aman,
		"teks":   func(s string) string { return sanitasi.Teks(s, 0) },
		"gambar": func(u string, lebar int) string { return UkuranGambar(u, lebar, 0) },
	}
}

func toFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case *float64:
		if x != nil {
			return *x
		}
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case *int64:
		if x != nil {
			return float64(*x)
		}
	case string:
		f, _ := strconv.ParseFloat(x, 64)
		return f
	}
	return 0
}

func toTime(v any) time.Time {
	switch x := v.(type) {
	case time.Time:
		return x
	case *time.Time:
		if x != nil {
			return *x
		}
	}
	return time.Time{}
}

var bulan = []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

// TanggalID memformat waktu gaya Indonesia, kosong untuk waktu nol.
func TanggalID(t time.Time, loc *time.Location, short bool) string {
	if t.IsZero() {
		return "-"
	}
	t = t.In(loc)
	m := bulan[t.Month()-1]
	if short {
		m = m[:3]
	}
	return strconv.Itoa(t.Day()) + " " + m + " " + strconv.Itoa(t.Year()) + " " + t.Format("15.04")
}
