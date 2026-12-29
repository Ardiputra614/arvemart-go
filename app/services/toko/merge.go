package toko

// Gabung layanan: layanan yang sama tetapi terpisah per wilayah
// ("PUBG Mobile (Indonesia)", "PUBG Mobile (Global)") atau beda ejaan
// ("Shopee Pay", "ShopeePay") dijadikan satu layanan.
// Produk hanya berpindah slug; kode produk, harga dan pesanan lama tidak
// berubah. Layanan asal dihapus sementara (soft delete) dan dicatat di
// service_merges, jadi bisa dipisahkan lagi.

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// MergeGroup adalah layanan yang akan digabung ke Target.
type MergeGroup struct {
	Name    string // nama layanan sesudah digabung
	Target  models.Service
	Sources []models.Service
}

// Label menulis isi kelompok, misalnya "A + B menjadi C".
func (g MergeGroup) Label() string {
	names := []string{g.Target.Name}
	for _, s := range g.Sources {
		names = append(names, s.Name)
	}
	return strings.Join(names, " + ") + " menjadi " + g.Name
}

// MergePlan adalah hasil pemeriksaan: yang bisa digabung dan yang dilewati.
type MergePlan struct {
	Groups  []MergeGroup
	Skipped []string
}

// mergeMoved disimpan di service_merges.moved untuk membatalkan gabungan.
type mergeMoved struct {
	IDs        []int64  `json:"ids"`
	Categories []string `json:"categories"` // kategori produk yang hanya ada di layanan asal
}

// gameName adalah nama game sebuah layanan tanpa wilayah.
func gameName(name string) (base, region string) {
	base, region, _ = SplitRegion(name)
	if g, ok := findGame(base); ok && g.name != "" {
		base = g.name
	}
	return base, region
}

func categoryKey(v string) string { return strings.ToUpper(strings.Join(strings.Fields(v), " ")) }

// MergePlan mencari layanan yang namanya sama selain wilayah dan ejaannya.
func (s *Service) MergePlan(ctx context.Context) (MergePlan, error) {
	var plan MergePlan
	services, err := database.For[models.Service](s.DB).OrderBy("id").Get(ctx)
	if err != nil {
		return plan, err
	}
	products, err := database.For[models.Product](s.DB).Select("id", "slug", "category", "product_type").Get(ctx)
	if err != nil {
		return plan, err
	}
	bySlug := map[string][]models.Product{}
	for _, p := range products {
		bySlug[p.Slug] = append(bySlug[p.Slug], p)
	}
	groups := map[string][]models.Service{}
	var keys []string
	for _, v := range services {
		if slices.ContainsFunc(bySlug[v.Slug], func(p models.Product) bool { return p.ProductType == SyncSocialMedia }) {
			continue
		}
		base, _ := gameName(v.Name)
		key := KunciMerek(base)
		if groups[key] == nil {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], v)
	}
	slices.Sort(keys)
	for _, key := range keys {
		list := groups[key]
		if len(list) < 2 {
			continue
		}
		if reason := unmergeable(list, bySlug); reason != "" {
			var names []string
			for _, v := range list {
				names = append(names, v.Name)
			}
			plan.Skipped = append(plan.Skipped, strings.Join(names, " + ")+": "+reason)
			continue
		}
		// Tujuan: yang namanya tanpa wilayah, lalu yang paling sering dilihat.
		slices.SortStableFunc(list, func(a, b models.Service) int {
			_, ra := gameName(a.Name)
			_, rb := gameName(b.Name)
			if (ra == "") != (rb == "") {
				if ra == "" {
					return -1
				}
				return 1
			}
			return cmp.Compare(b.ViewCount, a.ViewCount)
		})
		name, _ := gameName(list[0].Name)
		plan.Groups = append(plan.Groups, MergeGroup{Name: name, Target: list[0], Sources: list[1:]})
	}
	return plan, nil
}

// unmergeable memberi alasan sebuah kelompok tidak aman digabung.
func unmergeable(list []models.Service, bySlug map[string][]models.Product) string {
	first := list[0]
	label2 := func(v models.Service) string {
		if v.Field2Label == nil {
			return ""
		}
		return *v.Field2Label
	}
	// Beda ejaan saja: kategori dan label isian ikut layanan tujuan, asalkan
	// jumlah isiannya sama.
	ejaan := !slices.ContainsFunc(list, func(v models.Service) bool { _, r := gameName(v.Name); return r != "" })
	tagihan := func(v models.Service) bool {
		return slices.ContainsFunc(bySlug[v.Slug], func(p models.Product) bool { return strings.EqualFold(p.ProductType, SyncPostpaid) })
	}
	for _, v := range list {
		if tagihan(v) != tagihan(first) && len(bySlug[v.Slug]) > 0 && len(bySlug[first.Slug]) > 0 {
			return "yang satu tagihan, yang lain isi ulang"
		}
		if !ejaan && v.CategoryID != first.CategoryID {
			return "kategori tokonya berbeda"
		}
		if v.CustomerNoFormat != first.CustomerNoFormat || !ejaan && (v.Field1Label != first.Field1Label || label2(v) != label2(first)) {
			return "isian akunnya berbeda"
		}
		// Sesudah digabung, wilayah hanya terbaca dari kategori produk.
		_, region := gameName(v.Name)
		if region == "" {
			continue
		}
		for _, p := range bySlug[v.Slug] {
			if _, r, _ := SplitRegion(p.Category); r != region {
				return "ada produk " + v.Name + " yang kategorinya tidak menyebut wilayah yang sama"
			}
		}
	}
	return ""
}

// MergeServices menjalankan MergePlan.
func (s *Service) MergeServices(ctx context.Context) (MergePlan, error) {
	plan, err := s.MergePlan(ctx)
	if err != nil {
		return plan, err
	}
	for _, g := range plan.Groups {
		if err := s.DB.Transaction(ctx, func(tx *database.DB) error { return mergeGroup(ctx, tx, g) }); err != nil {
			return plan, err
		}
	}
	return plan, nil
}

func mergeGroup(ctx context.Context, tx *database.DB, g MergeGroup) error {
	own, err := database.For[models.Product](tx).Select("id", "category").Where("slug", g.Target.Slug).Get(ctx)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, p := range own {
		seen[categoryKey(p.Category)] = true
	}
	for _, src := range g.Sources {
		products, err := database.For[models.Product](tx).Select("id", "category").Where("slug", src.Slug).Get(ctx)
		if err != nil {
			return err
		}
		var moved mergeMoved
		var ids []any
		for _, p := range products {
			moved.IDs, ids = append(moved.IDs, p.ID), append(ids, p.ID)
			if !seen[categoryKey(p.Category)] && !slices.Contains(moved.Categories, p.Category) {
				moved.Categories = append(moved.Categories, p.Category)
			}
		}
		for part := range slices.Chunk(ids, 500) {
			if _, err := database.For[models.Product](tx).WhereIn("id", part...).Update(ctx, map[string]any{"slug": g.Target.Slug}); err != nil {
				return err
			}
		}
		raw, err := json.Marshal(moved)
		if err != nil {
			return err
		}
		m := models.ServiceMerge{SourceID: src.ID, TargetID: g.Target.ID, OldName: g.Target.Name, NewName: g.Name, Moved: string(raw)}
		if err := database.For[models.ServiceMerge](tx).Create(ctx, &m); err != nil {
			return err
		}
		if _, err := database.For[models.Service](tx).Where("id", src.ID).Delete(ctx); err != nil {
			return err
		}
	}
	if g.Name != g.Target.Name {
		if _, err := database.For[models.Service](tx).Where("id", g.Target.ID).Update(ctx, map[string]any{"name": g.Name}); err != nil {
			return err
		}
	}
	return nil
}

// UnmergeService memisahkan lagi semua layanan yang digabung ke targetID dan
// mengembalikan nama-namanya.
func (s *Service) UnmergeService(ctx context.Context, targetID int64) ([]string, error) {
	var names []string
	err := s.DB.Transaction(ctx, func(tx *database.DB) error {
		target, err := database.For[models.Service](tx).Find(ctx, targetID)
		if err != nil {
			return err
		}
		rows, err := database.For[models.ServiceMerge](tx).Where("target_id", targetID).OrderBy("-id").Get(ctx)
		if err != nil {
			return err
		}
		back := func(slug, col string, values []any) error {
			for part := range slices.Chunk(values, 500) {
				if _, err := database.For[models.Product](tx).Where("slug", target.Slug).WhereIn(col, part...).
					Update(ctx, map[string]any{"slug": slug}); err != nil {
					return err
				}
			}
			return nil
		}
		name := target.Name
		cats := map[string][]any{} // slug asal -> kategori yang hanya miliknya
		for _, m := range rows {
			src, err := database.For[models.Service](tx).WithTrashed().Find(ctx, m.SourceID)
			if err != nil {
				return err
			}
			if _, err := database.For[models.Service](tx).OnlyTrashed().Where("id", src.ID).Restore(ctx); err != nil {
				return err
			}
			var moved mergeMoved
			if err := json.Unmarshal([]byte(m.Moved), &moved); err != nil {
				return err
			}
			var ids []any
			for _, id := range moved.IDs {
				ids = append(ids, id)
			}
			if err := back(src.Slug, "id", ids); err != nil {
				return err
			}
			for _, c := range moved.Categories {
				cats[src.Slug] = append(cats[src.Slug], c)
			}
			if name == m.NewName { // admin belum mengganti namanya
				name = m.OldName
			}
			if _, err := database.For[models.ServiceMerge](tx).Where("id", m.ID).Delete(ctx); err != nil {
				return err
			}
			names = append(names, src.Name)
		}
		// Baru sesudah semua id kembali: produk baru hasil sinkron, per kategori.
		for slug, values := range cats {
			if err := back(slug, "category", values); err != nil {
				return err
			}
		}
		if name != target.Name {
			_, err = database.For[models.Service](tx).Where("id", target.ID).Update(ctx, map[string]any{"name": name})
		}
		return err
	})
	return names, err
}

// MergedIDs adalah id layanan id beserta semua yang pernah digabung ke sana.
func MergedIDs(ctx context.Context, db *database.DB, id int64) ([]any, error) {
	rows, err := database.For[models.ServiceMerge](db).Get(ctx)
	if err != nil {
		return nil, err
	}
	ids := []int64{id}
	for i := 0; i < len(ids); i++ {
		for _, m := range rows {
			if m.TargetID == ids[i] && !slices.Contains(ids, m.SourceID) {
				ids = append(ids, m.SourceID)
			}
		}
	}
	out := make([]any, len(ids))
	for i, v := range ids {
		out[i] = v
	}
	return out, nil
}

// MergedSlug mencari slug layanan tujuan untuk link lama yang sudah digabung;
// "" bila slug itu tidak pernah digabung.
func MergedSlug(ctx context.Context, db *database.DB, slug string) (string, error) {
	old, err := database.For[models.Service](db).OnlyTrashed().Where("slug", slug).First(ctx)
	if database.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	id := old.ID
	for range 5 { // gabungan bertingkat
		m, err := database.For[models.ServiceMerge](db).Where("source_id", id).First(ctx)
		if database.IsNotFound(err) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		t, err := database.For[models.Service](db).Find(ctx, m.TargetID)
		if err == nil {
			return t.Slug, nil
		}
		if !database.IsNotFound(err) {
			return "", err
		}
		id = m.TargetID
	}
	return "", nil
}
