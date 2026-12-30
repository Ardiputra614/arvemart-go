package toko

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// AidiPay memberi operator "GAME" untuk banyak produk game, jadi gamenya
// dibaca dari awal nama produk. Hanya awalan yang jelas; selain itu brand
// dibiarkan dan produknya dipetakan admin.

// awalanGame: awalan nama produk (huruf kecil, per kata) dan brand-nya.
// Yang lebih panjang ditulis lebih dulu.
var awalanGame = []struct{ awalan, brand string }{
	{"mobile legends adventure", "Mobile Legends Adventure"},
	{"mobile legends", "Mobile Legends"}, {"mobile legend", "Mobile Legends"}, {"mlbb", "Mobile Legends"}, {"ml", "Mobile Legends"},
	{"magic chess", "Magic Chess"},
	{"free fire", "Free Fire"}, {"freefire", "Free Fire"}, {"ff", "Free Fire"},
	{"pubg mobile", "PUBG Mobile"}, {"pubgm", "PUBG Mobile"}, {"pubg uc", "PUBG Mobile"},
	{"valorant", "Valorant"},
	{"genshin impact", "Genshin Impact"}, {"genshin", "Genshin Impact"},
	{"honkai star rail", "Honkai Star Rail"}, {"hsr", "Honkai Star Rail"},
	{"zenless zone zero", "Zenless Zone Zero"},
	{"call of duty", "Call of Duty Mobile"}, {"codm", "Call of Duty Mobile"}, {"cod mobile", "Call of Duty Mobile"},
	{"honor of kings", "Honor of Kings"}, {"hok", "Honor of Kings"},
	{"arena of valor", "Arena of Valor"}, {"aov", "Arena of Valor"},
	{"point blank", "Point Blank"}, {"pb", "Point Blank"},
	{"ea sports fc mobile", "FC Mobile"}, {"fc mobile", "FC Mobile"},
	{"stumble guys", "Stumble Guys"}, {"sausage man", "Sausage Man"}, {"super sus", "Super Sus"},
	{"eggy party", "Eggy Party"}, {"blood strike", "Blood Strike"}, {"delta force", "Delta Force"},
	{"higgs domino", "Higgs Domino"}, {"lifeafter", "LifeAfter"}, {"life after", "LifeAfter"},
	{"tower of fantasy", "Tower of Fantasy"}, {"roblox", "Roblox"},
}

// Nama yang memuat kata ini barangnya lain (voucher, kiriman hadiah, joki,
// server negara tertentu): tidak ditebak.
var bukanIsiLangsung = []string{"voucher", "gift", "joki", "vilog", "login", "new", "state",
	"global", "malaysia", "singapore", "singapura", "philippines", "filipina", "brazil", "turkey", "turki",
	"russia", "rusia", "vietnam", "thailand", "taiwan", "indonesia"}

// brandGameUmum: operator AidiPay yang tidak menyebut gamenya.
func brandGameUmum(brand string) bool {
	switch strings.ToLower(strings.TrimSpace(brand)) {
	case "", "-", "game", "games", "voucher", "voucher game", "game online":
		return true
	}
	return false
}

// gameDariNama membaca game dari awal nama produk.
func gameDariNama(name string) (string, bool) {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for _, w := range words {
		if slices.Contains(bukanIsiLangsung, w) {
			return "", false
		}
	}
	text := strings.Join(words, " ") + " "
	for _, g := range awalanGame {
		if strings.HasPrefix(text, g.awalan+" ") {
			return g.brand, true
		}
	}
	return "", false
}

// hubungkanGameAidiPay memasukkan produk game AidiPay yang belum punya layanan
// ke layanan yang sudah ada untuk game itu. Layanan tidak dibuat atau diubah,
// dan slug yang diatur admin tidak dipindah. unknown adalah produk yang
// gamenya belum dikenali.
func (s *Service) hubungkanGameAidiPay(ctx context.Context, rules MarginRules) (linked, unknown int, err error) {
	services, err := database.For[models.Service](s.DB).OrderBy("id").Get(ctx)
	if err != nil {
		return 0, 0, err
	}
	products, err := database.For[models.Product](s.DB).OrderBy("id").Get(ctx)
	if err != nil {
		return 0, 0, err
	}
	live := map[string]bool{}
	for _, v := range services {
		live[v.Slug] = true
	}
	// Layanan yang sudah dipakai produk game yang sama (VIP atau AidiPay).
	targets := map[string][]string{}
	for _, p := range products {
		if p.ProductType != SyncGameFeature || !live[p.Slug] {
			continue
		}
		if k := KunciMerek(serviceName(p)); k != "" && !slices.Contains(targets[k], p.Slug) {
			targets[k] = append(targets[k], p.Slug)
		}
	}
	changes := map[int64]map[string]any{}
	for _, p := range products {
		if p.Provider != ProviderAidiPay || p.ProductType != SyncGameFeature || live[p.Slug] {
			continue
		}
		if brandGameUmum(p.Brand) {
			unknown++
			continue
		}
		if !autoSlug(p) {
			continue
		}
		k := KunciMerek(serviceName(p))
		target := ""
		switch len(targets[k]) {
		case 1:
			target = targets[k][0]
		case 0:
			for _, v := range services {
				if k != "" && KunciMerek(v.Name) == k {
					target = v.Slug
					break
				}
			}
		}
		if target == "" {
			continue
		}
		changes[p.ID] = map[string]any{"slug": target, "selling_price": rules.Price(float64(p.Price), p.Category, target)}
	}
	if _, err := database.For[models.Product](s.DB).UpdateMany(ctx, changes); err != nil {
		return 0, unknown, err
	}
	return len(changes), unknown, nil
}
