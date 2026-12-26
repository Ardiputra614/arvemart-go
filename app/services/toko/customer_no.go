package toko

import "strings"

// JoinCustomerNo menyusun nomor tujuan dari isian pembeli. Spasi dibuang,
// kecuali di Riot ID (lihat Compact).
// Game Feature VIP menerima zone/server sendiri (data_zone), jadi disimpan
// "ID (Zone)" dan dipecah lagi oleh SplitZone saat dikirim. Jenis lain
// (prepaid) tetap digabung tanpa pemisah seperti sebelumnya.
func JoinCustomerNo(productType, field1, field2 string) string {
	field1, field2 = compact(field1), compact(field2)
	if productType == SyncGameFeature {
		field2 = strings.TrimSuffix(strings.TrimPrefix(field2, "("), ")")
		if field2 == "" {
			return field1
		}
		return field1 + " (" + field2 + ")"
	}
	return field1 + field2
}

// SplitZone memisahkan nomor tujuan Game Feature menjadi data_no dan
// data_zone. Menerima "ID (Zone)", "ID(Zone)" dan "ID|Zone" (format lama
// topup admin). Jenis lain dikirim apa adanya tanpa zone.
func SplitZone(productType, customerNo string) (no, zone string) {
	no = strings.TrimSpace(customerNo)
	if productType != SyncGameFeature {
		return no, ""
	}
	if a, b, ok := strings.Cut(no, "|"); ok {
		return strings.TrimSpace(a), strings.TrimSpace(b)
	}
	if i := strings.LastIndex(no, "("); i > 0 && strings.HasSuffix(no, ")") {
		return strings.TrimSpace(no[:i]), strings.TrimSpace(no[i+1 : len(no)-1])
	}
	return no, ""
}

func compact(s string) string { return Compact(s) }

// Compact membuang semua spasi dari isian. Isian berisi '#' adalah Riot ID,
// yang namanya boleh berspasi: spasi di dalam nama dipertahankan satu.
func Compact(s string) string {
	if !strings.Contains(s, "#") {
		return strings.Join(strings.Fields(s), "")
	}
	parts := strings.Split(s, "#")
	for i, v := range parts {
		parts[i] = strings.Join(strings.Fields(v), " ")
	}
	return strings.Join(parts, "#")
}
