package toko

// nicknameCodes: game yang bisa dicek nickname-nya di VIP Reseller, menurut
// daftar https://vip-reseller.co.id/api/nickname-game-code.txt. Kuncinya slug
// game di daftar games; zone true = butuh isian kedua (additional_target).
var nicknameCodes = map[string]struct {
	code string
	zone bool
}{
	"mobile-legends":   {"mobile-legends", true},
	"genshin-impact":   {"genshin-impact", true},
	"honkai-star-rail": {"honkai-star-rail", true},
	"free-fire":        {"free-fire", false}, // termasuk Free Fire MAX
	"pubg-mobile":      {"pubgm", false},
	"valorant":         {"valorant", false},
	"point-blank":      {"pointblank", false},
}

// NicknameGame memberi kode cek nickname VIP untuk nama layanan. ok salah
// bila VIP tidak mendukung gamenya.
func NicknameGame(service string) (code string, zone, ok bool) {
	g, found := findGame(service)
	if !found {
		return "", false, false
	}
	n, ok := nicknameCodes[g.slug]
	return n.code, n.zone, ok
}

// gopayCodes: kode game di GoPay Games, yang dicek lebih dulu daripada VIP.
// Hanya kode yang sudah dipastikan; menambah satu baris di sini cukup untuk
// memakai GoPay (termasuk untuk game yang tidak ada di VIP).
var gopayCodes = map[string]struct {
	code string
	zone bool
}{
	"mobile-legends": {"MOBILE_LEGENDS", true},
}

// GoPayGame memberi kode cek nickname GoPay Games untuk nama layanan.
func GoPayGame(service string) (code string, zone, ok bool) {
	g, found := findGame(service)
	if !found {
		return "", false, false
	}
	n, ok := gopayCodes[g.slug]
	return n.code, n.zone, ok
}

// CekNamaGame: nama akun layanan ini bisa dicek, di GoPay Games atau VIP.
func CekNamaGame(service string) (zone, ok bool) {
	_, vipZone, vipOK := NicknameGame(service)
	_, gpZone, gpOK := GoPayGame(service)
	return vipZone || gpZone, vipOK || gpOK
}
