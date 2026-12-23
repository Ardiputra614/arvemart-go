package toko

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// AutoServicesResult adalah ringkasan satu kali pembuatan layanan otomatis.
type AutoServicesResult struct {
	Created, Linked, Skipped int
}

// AutoServices membuat layanan (dan kategorinya) dari brand produk yang belum
// punya layanan, lalu memasukkan produknya. Aman dijalankan berulang kali:
// layanan yang ada tidak diubah, produk yang sudah di layanan atau slug-nya
// diatur admin tidak dipindah, layanan yang sudah dihapus tidak dibuat lagi,
// dan brand yang dipecah admin ke beberapa layanan tidak ditebak.
// reserved adalah slug milik halaman lain.
func (s *Service) AutoServices(ctx context.Context, reserved []string) (AutoServicesResult, error) {
	var res AutoServicesResult
	live, err := database.For[models.Service](s.DB).Get(ctx)
	if err != nil {
		return res, err
	}
	trashed, err := database.For[models.Service](s.DB).OnlyTrashed().Get(ctx)
	if err != nil {
		return res, err
	}
	cats, err := database.For[models.Category](s.DB).Get(ctx)
	if err != nil {
		return res, err
	}
	products, err := database.For[models.Product](s.DB).OrderBy("id").Get(ctx)
	if err != nil {
		return res, err
	}

	isLive, isDeleted := map[string]bool{}, map[string]bool{}
	for _, v := range live {
		isLive[v.Slug] = true
	}
	for _, v := range trashed {
		isDeleted[v.Slug] = true
	}

	type group struct {
		name    string
		free    []models.Product // belum di layanan mana pun
		targets []string         // layanan yang sudah dipakai produk sejenis
	}
	groups := map[string]*group{}
	var keys []string
	for _, p := range products {
		linked := isLive[p.Slug]
		if !linked && !autoSlug(p) {
			continue // slug diatur admin, atau layanannya sudah dihapus
		}
		name := serviceName(p)
		base := Slug(name)
		if base == "" {
			if !linked {
				res.Skipped++
			}
			continue
		}
		// Sosmed dan produk lain tidak dicampur walau brand-nya sama.
		key := base + "\x00" + strconv.FormatBool(p.ProductType == SyncSocialMedia)
		g := groups[key]
		if g == nil {
			g = &group{name: name}
			groups[key], keys = g, append(keys, key)
		}
		switch {
		case !linked:
			g.free = append(g.free, p)
		case !slices.Contains(g.targets, p.Slug):
			g.targets = append(g.targets, p.Slug)
		}
	}
	slices.Sort(keys)

	for _, key := range keys {
		g := groups[key]
		if len(g.free) == 0 {
			continue
		}
		slug, _, _ := strings.Cut(key, "\x00")
		base := slug
		if slices.Contains(reserved, slug) {
			slug += "-top-up"
		}
		target := ""
		switch {
		case len(g.targets) == 1:
			target = g.targets[0]
		case len(g.targets) > 1:
			res.Skipped += len(g.free)
			continue
		case isLive[slug]:
			target = slug
		default:
			for _, v := range live {
				if Slug(v.Name) == base {
					target = v.Slug
					break
				}
			}
		}
		if target == "" {
			// Layanan baru hanya bila ada yang bisa dibeli.
			if isDeleted[slug] || !slices.ContainsFunc(g.free, Sellable) {
				res.Skipped += len(g.free)
				continue
			}
			catID, err := s.categoryFor(ctx, &cats, g.free)
			if err != nil {
				return res, err
			}
			svc := newService(g.name, slug, catID, g.free)
			if err := database.For[models.Service](s.DB).Create(ctx, &svc); err != nil {
				return res, err
			}
			isLive[slug], target = true, slug
			res.Created++
		}
		var ids []any
		for _, p := range g.free {
			ids = append(ids, p.ID)
		}
		for part := range slices.Chunk(ids, 500) {
			if _, err := database.For[models.Product](s.DB).WhereIn("id", part...).Update(ctx, map[string]any{"slug": target}); err != nil {
				return res, err
			}
		}
		res.Linked += len(ids)
	}
	return res, nil
}

// autoSlug: slug produk masih bawaan sync (dari nama atau SKU, mungkin dengan
// akhiran angka), bukan diketik admin.
func autoSlug(p models.Product) bool {
	if p.Slug == "" {
		return true
	}
	for _, base := range []string{clip255(Slug(p.ProductName)), clip255(Slug(p.BuyerSKUCode))} {
		rest, ok := strings.CutPrefix(p.Slug, base)
		if base == "" || !ok {
			continue
		}
		if rest == "" || len(rest) > 1 && rest[0] == '-' && strings.Trim(rest[1:], "0123456789") == "" {
			return true
		}
	}
	return false
}

// serviceName menentukan layanan sebuah produk: brand-nya. Sosmed tanpa brand
// dikelompokkan per platform (kata pertama kategori).
func serviceName(p models.Product) string {
	name := strings.TrimSpace(p.Brand)
	if name == "" || name == "-" {
		name = strings.TrimSpace(p.Category)
		if p.ProductType == SyncSocialMedia {
			name, _, _ = strings.Cut(name, " ")
		}
	}
	if name == "-" || strings.EqualFold(name, "Umum") {
		return ""
	}
	return tidyName(name)
}

var acronyms = map[string]bool{"PLN": true, "XL": true, "OVO": true, "PUBG": true, "BNI": true, "BRI": true, "BCA": true, "TIX": true}

// tidyName mengubah "MOBILE LEGENDS" menjadi "Mobile Legends".
func tidyName(s string) string {
	if s != strings.ToUpper(s) && s != strings.ToLower(s) {
		return s
	}
	words := strings.Fields(s)
	for i, w := range words {
		up := strings.ToUpper(w)
		if acronyms[up] {
			words[i] = up
			continue
		}
		r := []rune(strings.ToLower(w))
		r[0] = []rune(strings.ToUpper(string(r[0])))[0]
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}

// productKind: jenis isian nomor tujuan dan kategori toko.
func productKind(products []models.Product) string {
	var all []string
	for _, p := range products {
		if p.ProductType == SyncSocialMedia {
			return "sosmed"
		}
		if p.ProductType == SyncGameFeature {
			return "games"
		}
		all = append(all, strings.ToLower(p.Category+" "+p.Brand))
	}
	has := func(words ...string) bool {
		return slices.ContainsFunc(all, func(v string) bool {
			return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(v, w) })
		})
	}
	switch {
	case has("pln"):
		return "pln"
	case has("game"):
		return "games"
	case has("pulsa"):
		return "pulsa"
	case has("data", "paket", "sms", "telepon", "money", "wallet", "saldo"):
		return "hp"
	}
	return "lain"
}

func newService(name, slug string, categoryID int64, products []models.Product) models.Service {
	v := models.Service{Name: name, Slug: slug, CategoryID: categoryID, IsActive: true, CustomerNoFormat: "satu_input",
		Field1Label: "Nomor Tujuan", Field1Placeholder: "Masukkan nomor tujuan"}
	switch productKind(products) {
	case "sosmed":
		v.Field1Label, v.Field1Placeholder = "Link atau Username", "Masukkan link atau username"
	case "pln":
		v.Field1Label, v.Field1Placeholder = "Nomor Meter / ID Pelanggan", "Masukkan nomor meter"
	case "pulsa", "hp":
		v.Field1Label, v.Field1Placeholder = "Nomor HP", "08xxxxxxxxxx"
	case "games":
		v.Field1Label, v.Field1Placeholder = "User ID", "Masukkan User ID"
		if strings.HasPrefix(slug, "mobile-legends") {
			zone, hint := "Zone ID", "Masukkan Zone ID"
			v.CustomerNoFormat, v.Field2Label, v.Field2Placeholder = "dua_input", &zone, &hint
		}
	}
	return v
}

// categoryFor memakai kategori toko yang namanya cocok, atau membuatnya.
func (s *Service) categoryFor(ctx context.Context, cats *[]models.Category, products []models.Product) (int64, error) {
	name := ""
	switch productKind(products) {
	case "sosmed":
		name = "Sosial Media"
	case "pln":
		name = "PLN"
	case "games":
		name = "Games"
	case "pulsa":
		name = "Pulsa"
	default:
		count := map[string]int{}
		for _, p := range products {
			c := strings.TrimSpace(p.Category)
			if count[c]++; c != "" && c != "-" && count[c] > count[name] {
				name = c
			}
		}
		if name == "" {
			name = "Lainnya"
		}
		name = tidyName(name)
	}
	same := func(v string) string { return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(v)), "s") }
	for _, c := range *cats {
		if same(c.Name) == same(name) {
			return c.ID, nil
		}
	}
	c := models.Category{Name: name, IsActive: true}
	if err := database.For[models.Category](s.DB).Create(ctx, &c); err != nil {
		return 0, err
	}
	*cats = append(*cats, c)
	return c.ID, nil
}
