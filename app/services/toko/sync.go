package toko

import (
	"context"
	"fmt"
	"html"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/cachedata"
	"arvemart-go/app/models"
	"arvemart-go/app/services/vip"
)

// Jenis katalog VIP Reseller, sama dengan SyncType di lib/product-sync.ts.
const (
	SyncPrepaid     = "prepaid"
	SyncPostpaid    = "postpaid"
	SyncSocialMedia = "socialmedia"
	SyncGameFeature = "gamefeature"
)

// SyncTypes adalah semua jenis katalog.
var SyncTypes = []string{SyncPrepaid, SyncPostpaid, SyncSocialMedia, SyncGameFeature}

// SyncTypeEnabled: katalog pascabayar hanya disinkronkan jika
// VIP_RESELLER_POSTPAID_ENABLED bernilai 1/true/yes/on, karena VIP menjawab
// "Fitur tidak tersedia." untuk akun yang belum mengaktifkannya.
func SyncTypeEnabled(t string) bool {
	if t != SyncPostpaid {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("VIP_RESELLER_POSTPAID_ENABLED"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// EnabledSyncTypes adalah jenis katalog yang ikut sync otomatis.
func EnabledSyncTypes() []string {
	var out []string
	for _, t := range SyncTypes {
		if SyncTypeEnabled(t) {
			out = append(out, t)
		}
	}
	return out
}

// SyncData adalah rincian hasil sync, bentuknya sama dengan Next.
type SyncData struct {
	Provider                string   `json:"provider"`
	Type                    string   `json:"type"`
	Inserted                int      `json:"inserted"`
	Updated                 int      `json:"updated"`
	Skipped                 int      `json:"skipped"`
	Total                   int      `json:"total"`
	DurationMS              int64    `json:"duration_ms"`
	Categories              []string `json:"categories"`
	CategoriesWithoutMargin []string `json:"categories_without_margin"`
}

// SyncResult adalah hasil sync: ok, pesan dan rincian.
type SyncResult struct {
	OK      bool     `json:"ok"`
	Message string   `json:"message"`
	Data    SyncData `json:"data"`
}

// item adalah satu produk dari katalog VIP (field berbeda per jenis).
type item map[string]any

func (it item) str(k string) string { return strings.TrimSpace(vip.Str(it[k])) }

// activeStatus: VIP mengirim "available"/"empty", kadang 1/0 atau boolean.
func activeStatus(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case nil:
		return true
	}
	s := strings.ToLower(strings.TrimSpace(vip.Str(v)))
	if s == "" {
		return true
	}
	return s == "1" || s == "available" || s == "active" || s == "true" || s == "yes"
}

var maintenanceRe = regexp.MustCompile(`^(\d{1,2}:\d{2})\s*-\s*(\d{1,2}:\d{2})$`)

// parseMaintenance membaca "23:44 - 00:16"; selain itu 00:00-23:59.
func parseMaintenance(v any) (string, string) {
	m := maintenanceRe.FindStringSubmatch(strings.TrimSpace(vip.Str(v)))
	if m == nil {
		// Next memakai 00:00-23:59 di sini, padahal InCutoff (sama dengan
		// isWithinCutoff) menganggap 00:00-23:59 cut off seharian, sehingga
		// produk tanpa jadwal maintenance (katalog Sosmed/Game) tidak pernah
		// diproses. 00:00-00:00 = tidak ada cut off, sama dengan nilai VIP.
		return "00:00", "00:00"
	}
	pad := func(t string) string {
		if len(t) < 5 {
			return strings.Repeat("0", 5-len(t)) + t
		}
		return t
	}
	return pad(m[1]), pad(m[2])
}

func toPrice(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(math.Round(x))
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err == nil {
			return int64(math.Round(f))
		}
	}
	return 0
}

// pickPrice: harga VIP berbentuk {basic, premium, special}; basic = harga reseller.
func pickPrice(it item) int64 {
	if p, ok := it["price"].(map[string]any); ok {
		return toPrice(p["basic"])
	}
	return toPrice(it["price"])
}

var jokiRe = regexp.MustCompile(`(?i)\bjoki\b`)

// IsJokiService: joki belum didukung alur order, jadi tidak di-import.
func IsJokiService(name string) bool { return jokiRe.MatchString(name) }

// normalizeGame: katalog Game & Streaming tidak punya category; field game
// (atau dua kata pertama nama) dipakai sebagai kategori.
func normalizeGame(it item) string {
	if g := it.str("game"); g != "" {
		return g
	}
	words := strings.Fields(it.str("name"))
	if len(words) == 0 {
		return "Umum"
	}
	if len(words) > 2 {
		words = words[:2]
	}
	return strings.Join(words, " ")
}

func skuFor(t string, it item) string {
	if t == SyncSocialMedia {
		return it.str("id")
	}
	return it.str("code")
}

var tagRe = regexp.MustCompile(`<[^>]*>`)

// pemasokRe mengenali keterangan yang menyebut pemasok.
var pemasokRe = regexp.MustCompile(`(?i)vip[\s.-]*(reseller|payment|ayment)`)

// barisRe mengenali tag HTML yang berarti ganti baris.
var barisRe = regexp.MustCompile(`(?i)<\s*(br|/p|/li|/div)\b[^>]*>`)

// ProductNote adalah keterangan produk yang boleh dibaca pembeli: tanpa tag
// HTML, ganti baris dipertahankan, dan kosong bila hanya tanda baca, sama
// dengan nama produk, atau menyebut pemasok.
func ProductNote(desc *string, name string) string {
	if desc == nil {
		return ""
	}
	text := html.UnescapeString(tagRe.ReplaceAllString(barisRe.ReplaceAllString(*desc, "\n"), " "))
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			lines = append(lines, l)
		}
	}
	v := strings.Join(lines, "\n")
	hasText := strings.IndexFunc(v, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0
	if !hasText || strings.EqualFold(v, name) || pemasokRe.MatchString(v) {
		return ""
	}
	return v
}

func clip255(v string) string {
	if r := []rune(v); len(r) > 255 {
		return string(r[:255])
	}
	return v
}

// productFromItem menyusun baris produk dari item katalog. Kolom yang
// tidak ada di katalog diisi nilai bawaan tabel.
// cleanName membuang sisa salah-encoding dari katalog, misalnya
// "600 Â + 120" (spasi khusus yang terbaca sebagai "Â ").
func cleanName(s string) string {
	if !strings.Contains(s, "\u00c2") {
		return s
	}
	s = strings.NewReplacer("\u00c2\u00a0", " ", "\u00c2 ", " ").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func productFromItem(t string, it item, rules MarginRules) models.Product {
	name := cleanName(it.str("name"))
	category := it.str("category")
	brand := it.str("brand")
	if t == SyncGameFeature {
		category = normalizeGame(it)
		brand = it.str("game")
	}
	if category == "" {
		category = "Umum"
	}
	if brand == "" {
		brand = "-"
	}
	typ := it.str("type")
	if typ == "" {
		typ = "Umum"
	}
	sku := skuFor(t, it)
	slug := Slug(name)
	if slug == "" {
		slug = Slug(sku)
	}
	// Kolom lama VARCHAR(255): nama katalog yang terlalu panjang dipotong
	// supaya PostgreSQL/MySQL strict tidak menolak seluruh sync.
	name, category, brand, typ, slug = clip255(name), clip255(category), clip255(brand), clip255(typ), clip255(slug)
	price := pickPrice(it)
	active := activeStatus(it["status"])
	start, end := parseMaintenance(it["maintenace"])
	note := it.str("note")
	if note == "" {
		note = it.str("description")
	}
	note = strings.TrimSpace(tagRe.ReplaceAllString(barisRe.ReplaceAllString(note, "\n"), " "))
	var desc *string
	if note != "" {
		desc = &note
	}
	minQ := int(toPrice(it["min"]))
	maxQ := int(toPrice(it["max"]))
	multi, _ := it["multi_trx"].(bool)
	return models.Product{
		ProductName: name, Slug: slug, Category: category, Brand: brand, Type: typ,
		ProductType: t, SellerName: "VIPayment", Price: price, SellingPrice: rules.Price(float64(price), category, slug),
		BuyerSKUCode: sku, BuyerProductStatus: active, SellerProductStatus: active,
		StartCutOff: start, EndCutOff: end, Provider: "vipreseller",
		UnlimitedStock: t != SyncGameFeature, Multi: multi, Description: desc,
		MinQuantity: max(minQ, 1), MaxQuantity: max(maxQ, 1),
		// nilai bawaan tabel untuk produk baru
		IsActive: true, Stock: "0", MaxRetry: 3, RetryInterval: 5,
	}
}

func pascaFromProduct(p models.Product) models.ProductPasca {
	desc := p.Category
	if p.Description != nil && *p.Description != "" {
		desc = *p.Description
	}
	if r := []rune(desc); len(r) > 255 {
		desc = string(r[:255])
	}
	return models.ProductPasca{
		ProductName: p.ProductName, Slug: p.Slug, Category: p.Category, Brand: p.Brand, Type: p.Type,
		ProductType: SyncPostpaid, SellerName: p.SellerName, Price: p.Price, SellingPrice: p.SellingPrice,
		BuyerSKUCode: p.BuyerSKUCode, BuyerProductStatus: p.BuyerProductStatus, SellerProductStatus: p.SellerProductStatus,
		StartCutOff: p.StartCutOff, EndCutOff: p.EndCutOff, Desc: desc,
	}
}

// preferVariant memilih varian kode ganda: yang tersedia dulu, lalu harga
// beli tertinggi (supaya tidak menjual di bawah biaya), lalu nama terpendek.
func preferVariant(cand, cur item) bool {
	ca, cu := activeStatus(cand["status"]), activeStatus(cur["status"])
	if ca != cu {
		return ca
	}
	if a, b := pickPrice(cand), pickPrice(cur); a != b {
		return a > b
	}
	return len(cand.str("name")) < len(cur.str("name"))
}

func collapse(t string, remote []map[string]any) ([]item, int) {
	idx := map[string]int{}
	var out []item
	dup := 0
	for _, r := range remote {
		it := item(r)
		sku := skuFor(t, it)
		if sku == "" {
			out = append(out, it) // dilewati nanti sebagai baris tanpa kode
			continue
		}
		if i, ok := idx[sku]; ok {
			dup++
			if preferVariant(it, out[i]) {
				out[i] = it
			}
			continue
		}
		idx[sku] = len(out)
		out = append(out, it)
	}
	return out, dup
}

func (s *Service) fetchCatalog(ctx context.Context, c *vip.Client, t string) ([]map[string]any, error) {
	switch t {
	case SyncSocialMedia:
		return c.SocialMediaServices(ctx)
	case SyncGameFeature:
		return c.GameFeatureServices(ctx)
	case SyncPostpaid:
		return c.PostpaidServices(ctx)
	}
	return c.Services(ctx)
}

// IsSyncing memberi tahu apakah sync sedang berjalan di proses ini.
func (s *Service) IsSyncing() bool { return s.syncing.Load() }

// SyncProducts menyinkronkan satu jenis katalog VIP ke tabel products
// (atau product_pascas untuk pascabayar). Harga jual dihitung dari aturan
// margin; is_active, gangguan, gangguan_reason, description dan stock milik
// admin tidak ditimpa (description yang masih kosong diisi dari katalog). Dipakai jadwal 10 menit dan tombol sync admin.
func (s *Service) SyncProducts(ctx context.Context, t, provider string) SyncResult {
	started := time.Now()
	if t == "" {
		t = SyncPrepaid
	}
	provider = NormalizeProvider(provider)
	res := SyncResult{Data: SyncData{Provider: provider, Type: t, Categories: []string{}, CategoriesWithoutMargin: []string{}}}
	done := func(ok bool, msg string) SyncResult {
		res.OK, res.Message = ok, msg
		res.Data.DurationMS = time.Since(started).Milliseconds()
		return res
	}
	if provider != "vipreseller" && provider != ProviderAidiPay {
		return done(false, fmt.Sprintf("Provider %q belum didukung untuk sinkronisasi produk", provider))
	}
	if provider == ProviderAidiPay && t != SyncPrepaid {
		return done(false, "Untuk AidiPay pakai Sync PPOB AidiPay (pulsa, data, PLN, PDAM, BPJS)")
	}
	if !s.syncing.CompareAndSwap(false, true) {
		return done(false, "Sinkronisasi sedang berjalan, coba lagi nanti")
	}
	defer s.syncing.Store(false)
	defer cachedata.Bust() // harga dan status produk berubah

	if provider == ProviderAidiPay {
		return s.syncAidiPay(ctx, &res, done, started)
	}

	client := s.VIP()
	if !client.Configured() {
		return done(false, "VIP-Reseller belum dikonfigurasi (VIP_RESELLER_API_ID / VIP_RESELLER_API_KEY kosong)")
	}
	remote, err := s.fetchCatalog(ctx, client, t)
	if err != nil {
		return done(false, "Gagal mengambil data provider: "+err.Error())
	}
	if len(remote) == 0 {
		return done(true, "Tidak ada produk dari provider")
	}
	rules, err := LoadMarginRules(ctx, s.DB, provider)
	if err != nil {
		return done(false, "Gagal menyimpan produk: "+err.Error())
	}
	res.Data.Total = len(remote)

	items, dup := collapse(t, remote)
	res.Data.Skipped += dup
	if dup > 0 {
		s.Log.Info(fmt.Sprintf("[SYNC] %s: %d kode duplikat dari provider dipakai satu varian", t, dup))
	}
	var fresh []models.Product
	counts := map[string]int{}
	for _, it := range items {
		if t == SyncGameFeature && IsJokiService(it.str("name")) {
			res.Data.Skipped++
			continue
		}
		if skuFor(t, it) == "" || it.str("name") == "" {
			res.Data.Skipped++
			continue
		}
		if t == SyncPrepaid {
			if pp := strings.ToLower(it.str("prepost")); pp != "" && pp != "prepaid" {
				res.Data.Skipped++
				continue
			}
		}
		p := productFromItem(t, it, rules)
		counts[p.Category]++
		fresh = append(fresh, p)
	}
	for c := range counts {
		res.Data.Categories = append(res.Data.Categories, c)
		if !rules.HasCategory(c) {
			res.Data.CategoriesWithoutMargin = append(res.Data.CategoriesWithoutMargin, c)
		}
	}
	sort.Strings(res.Data.Categories)
	sort.Strings(res.Data.CategoriesWithoutMargin)

	if t == SyncPostpaid {
		err = s.savePasca(ctx, fresh, rules, &res.Data)
	} else {
		err = s.saveProducts(ctx, t, fresh, rules, &res.Data)
	}
	if err != nil {
		return done(false, fmt.Sprintf("Gagal menyimpan produk (%d baru, %d diperbarui sudah tersimpan): %v", res.Data.Inserted, res.Data.Updated, err))
	}
	if err := s.RefreshProviderCategories(ctx, provider, counts); err != nil {
		s.Log.Warn("[SYNC] gagal update provider_categories", "error", err)
	}
	parts := []string{fmt.Sprintf("%d produk baru", res.Data.Inserted), fmt.Sprintf("%d diperbarui", res.Data.Updated)}
	if res.Data.Skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d dilewati", res.Data.Skipped))
	}
	ms := time.Since(started).Milliseconds()
	return done(true, fmt.Sprintf("Sync %s %s selesai: %s (%dms)", t, provider, strings.Join(parts, ", "), ms))
}

// syncedValues adalah kolom yang ditimpa dari katalog saat produk sudah ada.
// Selain kolom yang juga dijaga Next (is_active, gangguan, gangguan_reason,
// description, stock), slug tidak ditimpa: slug produk menghubungkannya ke
// halaman layanan (/api/products/{slug}) dan diatur admin.
func syncedValues(p models.Product) map[string]any {
	return map[string]any{
		"product_name": p.ProductName, "category": p.Category, "brand": p.Brand, "type": p.Type,
		"product_type": p.ProductType, "seller_name": p.SellerName, "price": p.Price, "selling_price": p.SellingPrice,
		"admin": int64(0), "commission": int64(0), "buyer_sku_code": p.BuyerSKUCode,
		"buyer_product_status": p.BuyerProductStatus, "seller_product_status": p.SellerProductStatus,
		"start_cut_off": p.StartCutOff, "end_cut_off": p.EndCutOff, "provider": p.Provider,
		"unlimited_stock": p.UnlimitedStock, "multi": p.Multi, "min_quantity": p.MinQuantity, "max_quantity": p.MaxQuantity,
	}
}

func sameProduct(a, b models.Product) bool {
	return a.ProductName == b.ProductName && a.Category == b.Category && a.Brand == b.Brand &&
		a.Type == b.Type && a.ProductType == b.ProductType && a.SellerName == b.SellerName && a.Price == b.Price &&
		a.SellingPrice == b.SellingPrice && a.Admin == 0 && a.Commission == 0 &&
		a.BuyerProductStatus == b.BuyerProductStatus && a.SellerProductStatus == b.SellerProductStatus &&
		a.StartCutOff == b.StartCutOff && a.EndCutOff == b.EndCutOff && a.Provider == b.Provider &&
		a.UnlimitedStock == b.UnlimitedStock && a.Multi == b.Multi && a.MinQuantity == b.MinQuantity && a.MaxQuantity == b.MaxQuantity
}

func (s *Service) saveProducts(ctx context.Context, t string, fresh []models.Product, rules MarginRules, d *SyncData) error {
	existing, err := database.For[models.Product](s.DB).Get(ctx)
	if err != nil {
		return err
	}
	bySku := make(map[string]models.Product, len(existing))
	for _, p := range existing {
		bySku[p.BuyerSKUCode] = p
	}
	inherit, err := s.serviceSlugs(ctx, existing)
	if err != nil {
		return err
	}
	var inserts []models.Product
	var synced []any
	changes := map[int64]map[string]any{}
	for _, p := range fresh {
		old, ok := bySku[p.BuyerSKUCode]
		if !ok {
			if slug := inherit[kelompok(p)]; slug != "" {
				p.Slug = slug
				if !IsBill(p) {
					p.SellingPrice = rules.Price(float64(p.Price), p.Category, slug)
				}
			}
			inserts = append(inserts, p)
			continue
		}
		synced = append(synced, old.ID)
		// Jam cut off yang diisi admin tidak ditimpa katalog.
		if old.CutOffManual {
			p.StartCutOff, p.EndCutOff = old.StartCutOff, old.EndCutOff
		}
		// Slug produk lama tetap dipakai, jadi kategori tokonya juga.
		if !IsBill(p) {
			p.SellingPrice = rules.Price(float64(p.Price), p.Category, old.Slug)
		}
		// Keterangan milik admin: diisi dari katalog hanya bila masih kosong.
		isi := p.Description != nil && (old.Description == nil || strings.TrimSpace(*old.Description) == "")
		if sameProduct(old, p) && !isi {
			continue
		}
		changes[old.ID] = syncedValues(p)
		if isi {
			changes[old.ID]["description"] = *p.Description
		}
		// Saldo dompet AidiPay yang dulu tersimpan sebagai game masuk nonaktif
		// otomatis; aktifkan sekali saat dibetulkan menjadi e-money.
		if p.Provider == ProviderAidiPay && old.ProductType == SyncGameFeature && old.Category == "Game" &&
			p.ProductType == SyncPrepaid {
			changes[old.ID]["is_active"] = true
		}
	}
	if _, err := database.For[models.Product](s.DB).UpdateMany(ctx, changes); err != nil {
		return err
	}
	d.Updated += len(changes)
	if len(inserts) > 0 {
		now := s.Now().UTC()
		for i := range inserts {
			if t == SyncPrepaid {
				inserts[i].LastSyncAt = &now
			}
		}
		n, err := database.For[models.Product](s.DB).CreateMany(ctx, inserts)
		if err != nil {
			return err
		}
		d.Inserted = int(n)
	}
	// Next mencatat last_sync_at untuk produk prabayar yang tersinkron.
	if t == SyncPrepaid {
		now := s.Now().UTC()
		for start := 0; start < len(synced); start += 500 {
			end := min(start+500, len(synced))
			if _, err := database.For[models.Product](s.DB).WhereIn("id", synced[start:end]...).
				Update(ctx, map[string]any{"last_sync_at": now}); err != nil {
				return err
			}
		}
	}
	return nil
}

// kelompok menyatukan produk sejenis: tipe katalog, kategori, brand dan jenis.
// Kosong bila terlalu umum untuk ditebak layanannya.
func kelompok(p models.Product) string {
	if (p.Category == "" || p.Category == "Umum") && (p.Brand == "" || p.Brand == "-") {
		return ""
	}
	return strings.Join([]string{p.ProductType, p.Category, p.Brand, p.Type}, "\x00")
}

// serviceSlugs memetakan kelompok produk ke slug layanan yang sudah dipakai
// admin, supaya nominal baru dari provider ikut tampil di layanan itu.
// Kelompok yang tersebar di dua layanan atau lebih tidak ditebak.
func (s *Service) serviceSlugs(ctx context.Context, existing []models.Product) (map[string]string, error) {
	services, err := database.For[models.Service](s.DB).Get(ctx)
	if err != nil {
		return nil, err
	}
	isService := map[string]bool{}
	for _, v := range services {
		isService[v.Slug] = true
	}
	out, mixed := map[string]string{}, map[string]bool{}
	for _, p := range existing {
		k := kelompok(p)
		if k == "" || !isService[p.Slug] || mixed[k] {
			continue
		}
		if prev, ok := out[k]; ok && prev != p.Slug {
			mixed[k] = true
			delete(out, k)
			continue
		}
		out[k] = p.Slug
	}
	return out, nil
}

func (s *Service) savePasca(ctx context.Context, fresh []models.Product, rules MarginRules, d *SyncData) error {
	existing, err := database.For[models.ProductPasca](s.DB).Get(ctx)
	if err != nil {
		return err
	}
	bySku := make(map[string]models.ProductPasca, len(existing))
	for _, p := range existing {
		bySku[p.BuyerSKUCode] = p
	}
	var inserts []models.ProductPasca
	changes := map[int64]map[string]any{}
	for _, p := range fresh {
		row := pascaFromProduct(p)
		old, ok := bySku[p.BuyerSKUCode]
		if !ok {
			inserts = append(inserts, row)
			continue
		}
		row.SellingPrice = rules.Price(float64(row.Price), row.Category, old.Slug)
		vals := map[string]any{
			"product_name": row.ProductName, "category": row.Category, "brand": row.Brand, "type": row.Type,
			"product_type": row.ProductType, "seller_name": row.SellerName, "price": row.Price, "selling_price": row.SellingPrice,
			"admin": int64(0), "commission": int64(0), "buyer_product_status": row.BuyerProductStatus,
			"seller_product_status": row.SellerProductStatus, "start_cut_off": row.StartCutOff, "end_cut_off": row.EndCutOff, "desc": row.Desc,
		}
		// slug dijaga (lihat syncedValues).
		row.ID, row.CreatedAt, row.UpdatedAt, row.Slug = old.ID, old.CreatedAt, old.UpdatedAt, old.Slug
		if row == old {
			continue
		}
		changes[old.ID] = vals
	}
	if _, err := database.For[models.ProductPasca](s.DB).UpdateMany(ctx, changes); err != nil {
		return err
	}
	d.Updated += len(changes)
	if len(inserts) > 0 {
		n, err := database.For[models.ProductPasca](s.DB).CreateMany(ctx, inserts)
		if err != nil {
			return err
		}
		d.Inserted = int(n)
	}
	return nil
}

// RefreshProviderCategories mengisi provider_categories (sumber dropdown
// kategori di halaman margin) dari hasil sync, lalu melengkapinya dari
// kategori yang sudah dipakai produk.
func (s *Service) RefreshProviderCategories(ctx context.Context, provider string, counts map[string]int) error {
	provider = NormalizeProvider(provider)
	now := s.Now().UTC()
	var rows []models.ProviderCategory
	for c, n := range counts {
		rows = append(rows, models.ProviderCategory{Provider: provider, Category: c, ProductCount: n, IsActive: true, LastSyncAt: &now})
	}
	if len(rows) > 0 {
		// updated_at ditambahkan Upsert sendiri (ditulis dua kali ditolak PostgreSQL).
		if _, err := database.For[models.ProviderCategory](s.DB).Upsert(ctx, rows,
			[]string{"provider", "category"}, []string{"product_count", "is_active", "last_sync_at"}); err != nil {
			return err
		}
	}
	_, err := s.BackfillProviderCategories(ctx, provider)
	return err
}

// BackfillProviderCategories mencatat kategori yang sudah dipakai produk
// tetapi belum ada di provider_categories. Mengembalikan jumlah yang baru.
func (s *Service) BackfillProviderCategories(ctx context.Context, provider string) (int, error) {
	provider = NormalizeProvider(provider)
	products, err := database.For[models.Product](s.DB).Select("id", "category").Get(ctx)
	if err != nil {
		return 0, err
	}
	used := map[string]int{}
	for _, p := range products {
		if c := strings.TrimSpace(p.Category); c != "" {
			used[c]++
		}
	}
	known, err := database.For[models.ProviderCategory](s.DB).Where("provider", provider).Get(ctx)
	if err != nil {
		return 0, err
	}
	have := map[string]models.ProviderCategory{}
	for _, k := range known {
		have[k.Category] = k
	}
	var rows []models.ProviderCategory
	counts := map[int64]map[string]any{}
	for c, n := range used {
		if k, ok := have[c]; ok {
			if n > k.ProductCount {
				counts[k.ID] = map[string]any{"product_count": n}
			}
			continue
		}
		rows = append(rows, models.ProviderCategory{Provider: provider, Category: c, ProductCount: n, IsActive: true})
	}
	if _, err := database.For[models.ProviderCategory](s.DB).UpdateMany(ctx, counts); err != nil {
		return 0, err
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Category < rows[j].Category })
	added, err := database.For[models.ProviderCategory](s.DB).CreateMany(ctx, rows)
	return int(added), err
}

// ProviderActive memberi tahu apakah baris providers.is_active bernilai TRUE.
func ProviderActive(ctx context.Context, db *database.DB, name string) bool {
	p, err := database.For[models.Provider](db).Where("name", name).First(ctx)
	return err == nil && p.IsActive
}

// SyncAll menyinkronkan semua jenis katalog yang aktif satu per satu.
// Dilewati jika provider vipreseller tidak aktif. PPOB AidiPay ikut bila
// providernya aktif dan kuncinya ada.
func (s *Service) SyncAll(ctx context.Context) error {
	if ProviderActive(ctx, s.DB, ProviderAidiPay) && s.AidiPayPPOB().Configured() {
		if r := s.SyncProducts(ctx, SyncPrepaid, ProviderAidiPay); r.OK {
			s.Log.Info("[SYNC] " + r.Message)
		} else {
			s.Log.Warn("[SYNC] " + r.Message)
		}
	}
	if !ProviderActive(ctx, s.DB, "vipreseller") {
		s.Log.Info("[SYNC] provider vipreseller tidak aktif, sync dilewati")
		return nil
	}
	if !s.VIP().Configured() {
		return nil
	}
	for _, t := range EnabledSyncTypes() {
		r := s.SyncProducts(ctx, t, "vipreseller")
		if r.OK {
			s.Log.Info("[SYNC] " + r.Message)
		} else {
			s.Log.Warn("[SYNC] " + r.Message)
		}
	}
	return nil
}
