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
