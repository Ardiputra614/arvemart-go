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

// gopayCodes: kode game di GoPay Games, yang dicek lebih dulu daripada VIP,
// menurut daftar pustaka triyatna/php-valid-game (tidak resmi dari GoPay).
// Game yang tidak ada di sini (Honkai Star Rail, Point Blank) hanya lewat VIP.
var gopayCodes = map[string]struct {
	code string
	zone bool
}{
	"mobile-legends":      {"MOBILE_LEGENDS", true},
	"magic-chess":         {"MAGIC_CHESS_GO_GO", true},
	"genshin-impact":      {"GENSHIN_IMPACT", true},
	"free-fire":           {"FREEFIRE", false},
	"pubg-mobile":         {"PUBG_ID", false},
	"valorant":            {"VALORANT", false},
	"arena-of-valor":      {"AOV", false},
	"call-of-duty":        {"CALL_OF_DUTY", false},
	"honor-of-kings":      {"HOK", false},
	"fc-mobile":           {"FC_MOBILE", false},
	"ea-sports-fc-mobile": {"FC_MOBILE", false},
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
