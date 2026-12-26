package toko

import "strings"

// regions adalah tulisan wilayah dalam kurung di akhir nama game dari
// provider, misalnya "PUBG Mobile (Global)", dan judulnya di toko. Isi kurung
// lain tidak dianggap wilayah.
var regions = map[string]string{
	"ALL REGION": "All Region", "GLOBAL": "Region Global", "INDONESIA": "Region Indonesia", "INDO": "Region Indonesia", "ID": "Region Indonesia",
	"MALAYSIA": "Region Malaysia", "SINGAPORE": "Region Singapore", "PHILIPPINES": "Region Philippines",
	"THAILAND": "Region Thailand", "VIETNAM": "Region Vietnam", "BRAZIL": "Region Brazil", "RUSSIA": "Region Russia",
	"TAIWAN": "Region Taiwan", "KOREA": "Region Korea", "JAPAN": "Region Japan", "TURKEY": "Region Turkey",
	"EUROPE": "Region Europe", "LATAM": "Region Latin America", "SEA": "Region Asia Tenggara", "US REGION": "Region US",
}

// SplitRegion memisahkan wilayah di akhir nama: "PUBG Mobile (Global)"
// menjadi "PUBG Mobile" dan "Region Global". ok salah bila nama tidak
// menyebut wilayah yang dikenal; wilayah tidak pernah ditebak.
func SplitRegion(name string) (base, title string, ok bool) {
	name = strings.Join(strings.Fields(name), " ")
	open := strings.LastIndex(name, "(")
	if open < 0 || !strings.HasSuffix(name, ")") {
		return name, "", false
	}
	title, ok = regions[strings.ToUpper(strings.TrimSpace(name[open+1:len(name)-1]))]
	if !ok {
		return name, "", false
	}
	return strings.TrimSpace(name[:open]), title, true
}
