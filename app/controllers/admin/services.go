package admin

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Layanan (app/api/admin/services). Logo dan ikon ke folder "services".

var (
	serviceText = []string{"name", "description", "how_to_topup", "notes", "customer_no_format", "example_format",
		"field1_label", "field1_placeholder", "field2_label", "field2_placeholder"}
	serviceLogo = imgCols{field: "logo", remove: "remove_logo", folder: "services", url: "logo", pid: "logo_public_id"}
	serviceIcon = imgCols{field: "icon", remove: "remove_icon", folder: "services", url: "icon", pid: "icon_public_id"}
	// Gambar lebar di atas halaman pesan.
	serviceBanner = imgCols{field: "banner", remove: "remove_banner", folder: "services", url: "banner", pid: "banner_public_id"}
	// reservedSlugs adalah awal URL milik halaman lain; layanan /{slug}
	// tidak boleh menutupinya.
	reservedSlugs = []string{"admin", "api", "login", "register", "logout", "profile", "history", "cek-transaksi", "daftar-harga", "verify",
		"verify-email", "forgot-password", "reset-password", "transaction", "realtime", "uploads", "assets", "blog",
		"faq", "sitemap.xml", "robots.txt", "health", "healthz", "livez", "readyz", "metrics", "privacy-policy", "terms-condition", "refund-policy"}
)

func (a *Admin) services() *database.Query[models.Service] {
	return database.For[models.Service](a.App.DB)
}

// serviceRows memuat layanan dengan category_name (LEFT JOIN di Next).
func (a *Admin) serviceRows(c *web.Context, search string, categoryID int64) ([]map[string]any, []models.Service, error) {
	q := a.services().OrderBy("name")
	if search != "" {
		q = q.WhereContains(search, "name")
	}
	if categoryID > 0 {
		q = q.Where("category_id", categoryID)
	}
	rows, err := q.Get(c.Context())
	if err != nil {
		return nil, nil, err
	}
	cats, err := database.For[models.Category](a.App.DB).WithTrashed().Get(c.Context())
	if err != nil {
		return nil, nil, err
	}
	names := map[int64]string{}
	for _, ct := range cats {
		names[ct.ID] = ct.Name
	}
	out := make([]map[string]any, 0, len(rows))
	for _, s := range rows {
		m := toMap(s)
		if n, ok := names[s.CategoryID]; ok {
			m["category_name"] = n
		} else {
			m["category_name"] = nil
		}
		out = append(out, m)
	}
	return out, rows, nil
}

// AfterCreateService membawa admin ke halaman produk layanan yang baru dibuat.
func (a *Admin) AfterCreateService(_ *web.Context, out Out) string {
	if s, ok := out.Data.(models.Service); ok {
		return "/admin/services/" + i64(s.ID) + "/products"
	}
	return "/admin/services"
}

// ToServiceProducts menjalankan aksi lalu kembali ke halaman produk layanan.
func (a *Admin) ToServiceProducts(op Op) web.Handler {
	return a.Act(op, func(c *web.Context, _ Out) string {
		return "/admin/services/" + i64(idParam(c, "id")) + "/products"
	})
}

// autoServices: tombol "Buat otomatis dari produk" di halaman Service.
func (a *Admin) autoServices(c *web.Context, _ *Input) (Out, error) {
	r, err := a.Svc.AutoServices(c.Context(), reservedSlugs)
	a.audit(c, AuditProductService, "service", "auto", nil, r, nil) // juga bila berhenti di tengah
	if err != nil {
		return Out{}, err
	}
	if r.Linked > 0 {
		if err := a.repriceStore(c); err != nil {
			return Out{}, err
		}
	}
	msg := fmt.Sprintf("%d layanan baru, %d produk dimasukkan", r.Created, r.Linked)
	if r.Skipped > 0 {
		msg += fmt.Sprintf(", %d dilewati (atur lewat tombol Produk)", r.Skipped)
	}
	return Out{Message: msg, Data: r}, nil
}

// tidyServices: tombol "Rapikan layanan otomatis". Hanya mengisi bagian
// yang belum diatur admin (lihat toko.TidyServices).
func (a *Admin) tidyServices(c *web.Context, _ *Input) (Out, error) {
	r, err := a.Svc.TidyServices(c.Context())
	a.audit(c, AuditProductService, "service", "tidy", nil, r, nil)
	if err != nil {
		return Out{}, err
	}
	if r.Moved > 0 {
		if err := a.repriceStore(c); err != nil {
			return Out{}, err
		}
	}
	if len(r.Names) == 0 {
		return Out{Message: "Semua layanan sudah rapi, tidak ada yang diubah", Data: r}, nil
	}
	msg := fmt.Sprintf("%d layanan dirapikan: %d format isian, %d keterangan, %d pindah kategori (%s)",
		len(r.Names), r.Inputs, r.Texts, r.Moved, strings.Join(r.Names, ", "))
	return Out{Message: msg, Data: r}, nil
}

// mergeServices: tombol "Gabungkan layanan sejenis" (lihat toko.MergePlan).
func (a *Admin) mergeServices(c *web.Context, _ *Input) (Out, error) {
	plan, err := a.Svc.MergeServices(c.Context())
	a.audit(c, AuditProductService, "service", "merge", nil, plan.Groups, nil) // juga bila berhenti di tengah
	if err != nil {
		return Out{}, err
	}
	msg := "Tidak ada layanan yang perlu digabung"
	if len(plan.Groups) > 0 {
		var names []string
		for _, g := range plan.Groups {
			names = append(names, g.Name)
		}
		msg = fmt.Sprintf("%d layanan digabung: %s", len(names), strings.Join(names, ", "))
	}
	if len(plan.Skipped) > 0 {
		msg += ". Dilewati: " + strings.Join(plan.Skipped, "; ")
	}
	return Out{Message: msg}, nil
}

// unmergeService: tombol "Pisahkan lagi" di layanan hasil gabungan.
func (a *Admin) unmergeService(c *web.Context, _ *Input) (Out, error) {
	names, err := a.Svc.UnmergeService(c.Context(), idParam(c, "id"))
	if database.IsNotFound(err) {
		return Out{}, notFound("Service tidak ditemukan")
	}
	if err != nil {
		return Out{}, err
	}
	a.audit(c, AuditProductService, "service", "unmerge", nil, names, nil)
	if len(names) == 0 {
		return Out{Message: "Service ini bukan hasil gabungan"}, nil
	}
	return Out{Message: "Dipisahkan lagi: " + strings.Join(names, ", ")}, nil
}

// aidipayZona: saklar "Nyalakan/Tahan AidiPay" untuk game berzona.
func (a *Admin) aidipayZona(c *web.Context, in *Input) (Out, error) {
	s, err := a.services().Where("id", idParam(c, "id")).First(c.Context())
	if database.IsNotFound(err) {
		return Out{}, notFound("Service tidak ditemukan")
	}
	if err != nil {
		return Out{}, err
	}
	on := in.Str("on") == "1"
	if _, err := a.services().Where("id", s.ID).Update(c.Context(), map[string]any{"aidipay_zona": on}); err != nil {
		return Out{}, err
	}
	a.audit(c, AuditProductService, "service", s.ID, nil, map[string]any{"layanan": s.Name, "aidipay_zona": on}, nil)
	if on {
		return Out{Message: "Nominal AidiPay " + s.Name + " sekarang dijual"}, nil
	}
	return Out{Message: "Nominal AidiPay " + s.Name + " ditahan"}, nil
}

// servicePriority membaca isian prioritas tampil (0 sampai 9999).
func servicePriority(in *Input, vals map[string]any) *Err {
	if !in.Has("display_priority") {
		return nil
	}
	raw := strings.TrimSpace(in.Str("display_priority"))
	if raw == "" {
		vals["display_priority"] = 0
		return nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 || n > 9999 {
		return invalid1("display_priority", "Prioritas harus angka 0 sampai 9999")
	}
	vals["display_priority"] = n
	return nil
}

func (a *Admin) listServices(c *web.Context) (Out, error) {
	cat, _ := strconv.ParseInt(c.Query("category_id"), 10, 64)
	data, _, err := a.serviceRows(c, c.Query("search"), cat)
	if err != nil {
		return Out{}, err
	}
	return Out{Message: "Berhasil", Data: data}, nil
}

func serviceTextValues(in *Input, vals map[string]any) *Err {
	for _, k := range serviceText {
		if in.Has(k) {
			vals[k] = in.StrOrNil(k)
		}
	}
	if v, ok := vals["customer_no_format"]; ok {
		if v == nil {
			vals["customer_no_format"] = "satu_input"
		} else if !slices.Contains([]string{"satu_input", "dua_input"}, v.(string)) {
			return invalid1("customer_no_format", "customer_no_format harus satu_input atau dua_input")
		}
	}
	for _, k := range []string{"name", "field1_label", "field1_placeholder", "field2_label", "field2_placeholder"} {
		if s, ok := vals[k].(string); ok && len(s) > 255 {
			return invalid1(k, "Maksimal 255 karakter")
		}
	}
	return nil
}

func (a *Admin) uniqueServiceSlug(c *web.Context, name string) string {
	slug := toko.Slug(name)
	if slug == "" {
		slug = "layanan"
	}
	taken, _ := a.services().WithTrashed().Where("slug", slug).Count(c.Context())
	if taken > 0 || slices.Contains(reservedSlugs, slug) {
		suffix := strconv.FormatInt(time.Now().UnixMilli(), 36)
		slug += "-" + suffix[len(suffix)-4:]
	}
	return slug
}

func (a *Admin) createService(c *web.Context, in *Input) (Out, error) {
	errs := map[string]string{}
	if in.Str("name") == "" {
		errs["name"] = "Nama service wajib diisi"
	}
	if in.Int("category_id") <= 0 {
		errs["category_id"] = "Kategori wajib dipilih"
	}
	if in.Str("field1_label") == "" {
		errs["field1_label"] = "Label field 1 wajib diisi"
	}
	if in.Str("field1_placeholder") == "" {
		errs["field1_placeholder"] = "Placeholder field 1 wajib diisi"
	}
	if len(errs) > 0 {
		return Out{}, invalid(errs)
	}
	vals := map[string]any{}
	if e := serviceTextValues(in, vals); e != nil {
		return Out{}, e
	}
	if e := servicePriority(in, vals); e != nil {
		return Out{}, e
	}
	logo, _, err := a.changeImage(c, in, serviceLogo, "", "", vals)
	if err != nil {
		return Out{}, err
	}
	icon, _, err := a.changeImage(c, in, serviceIcon, "", "", vals)
	if err != nil {
		a.drop(c, logo)
		return Out{}, err
	}
	banner, _, err := a.changeImage(c, in, serviceBanner, "", "", vals)
	if err != nil {
		a.drop(c, logo)
		a.drop(c, icon)
		return Out{}, err
	}
	s := models.Service{Name: in.Str("name"), Slug: a.uniqueServiceSlug(c, in.Str("name")), CategoryID: in.Int("category_id"),
		CustomerNoFormat: "satu_input", Field1Label: in.Str("field1_label"), Field1Placeholder: in.Str("field1_placeholder"),
		IsActive: !in.IsFalse("is_active"), IsPopular: in.Has("is_popular") && in.Truthy("is_popular", false)}
	if f, ok := vals["customer_no_format"].(string); ok {
		s.CustomerNoFormat = f
	}
	if n, ok := vals["display_priority"].(int); ok {
		s.DisplayPriority = n
	}
	str := func(k string) *string {
		if v, ok := vals[k].(string); ok {
			return &v
		}
		return nil
	}
	s.Description, s.HowToTopup, s.Notes, s.ExampleFormat = str("description"), str("how_to_topup"), str("notes"), str("example_format")
	s.Field2Label, s.Field2Placeholder = str("field2_label"), str("field2_placeholder")
	s.Logo, s.LogoPublicID, s.Icon, s.IconPublicID = str("logo"), str("logo_public_id"), str("icon"), str("icon_public_id")
	s.Banner, s.BannerPublicID = str("banner"), str("banner_public_id")
	if err := a.services().Create(c.Context(), &s); err != nil {
		a.drop(c, logo)
		a.drop(c, icon)
		a.drop(c, banner)
		return Out{}, err
	}
	return Out{Status: http.StatusCreated, Message: "Service berhasil ditambahkan", Data: s}, nil
}

func (a *Admin) updateService(c *web.Context, in *Input) (Out, error) {
	s, err := find(c.Context(), a.services(), idParam(c, "id"), "Service tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	vals := map[string]any{}
	if in.Has("category_id") && in.Int("category_id") > 0 {
		vals["category_id"] = in.Int("category_id")
	}
	if in.Has("is_active") {
		vals["is_active"] = !in.IsFalse("is_active")
	}
	if in.Has("is_popular") {
		vals["is_popular"] = in.Truthy("is_popular", false)
	}
	if e := serviceTextValues(in, vals); e != nil {
		return Out{}, e
	}
	if e := servicePriority(in, vals); e != nil {
		return Out{}, e
	}
	for _, k := range []string{"name", "field1_label", "field1_placeholder"} {
		if v, ok := vals[k]; ok && v == nil {
			return Out{}, invalid1(k, "Wajib diisi")
		}
	}
	logo, staleLogo, err := a.changeImage(c, in, serviceLogo, deref(s.Logo), deref(s.LogoPublicID), vals)
	if err != nil {
		return Out{}, err
	}
	icon, staleIcon, err := a.changeImage(c, in, serviceIcon, deref(s.Icon), deref(s.IconPublicID), vals)
	if err != nil {
		a.drop(c, logo)
		return Out{}, err
	}
	banner, staleBanner, err := a.changeImage(c, in, serviceBanner, deref(s.Banner), deref(s.BannerPublicID), vals)
	if err != nil {
		a.drop(c, logo)
		a.drop(c, icon)
		return Out{}, err
	}
	if len(vals) == 0 {
		return Out{}, fail(http.StatusBadRequest, "Tidak ada data untuk diperbarui")
	}
	if _, err := a.services().Where("id", s.ID).Update(c.Context(), vals); err != nil {
		a.drop(c, logo)
		a.drop(c, icon)
		a.drop(c, banner)
		return Out{}, err
	}
	a.drop(c, staleLogo)
	a.drop(c, staleIcon)
	a.drop(c, staleBanner)
	if id, ok := vals["category_id"].(int64); ok && id != s.CategoryID {
		if err := a.reprice(c, "slug", s.Slug); err != nil {
			return Out{}, err
		}
	}
	fresh, err := a.services().Find(c.Context(), s.ID)
	return Out{Message: "Service berhasil diperbarui", Data: fresh}, err
}

func (a *Admin) deleteService(c *web.Context, _ *Input) (Out, error) {
	s, err := find(c.Context(), a.services(), idParam(c, "id"), "Service tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	if _, err := a.services().Where("id", s.ID).Delete(c.Context()); err != nil {
		return Out{}, err
	}
	return Out{Message: "Service berhasil dihapus", NoData: true}, nil
}

func (a *Admin) categoryOptions(c *web.Context, all string) ([]Opt, error) {
	cats, err := a.categories().OrderBy("name").Get(c.Context())
	if err != nil {
		return nil, err
	}
	out := []Opt{}
	if all != "" {
		out = append(out, Opt{"", all})
	}
	for _, ct := range cats {
		out = append(out, Opt{i64(ct.ID), ct.Name})
	}
	return out, nil
}

func (a *Admin) ServicesPage(c *web.Context) error {
	cat, _ := strconv.ParseInt(c.Query("category_id"), 10, 64)
	data, rows, err := a.serviceRows(c, c.Query("search"), cat)
	if err != nil {
		return err
	}
	catOpts, err := a.categoryOptions(c, "")
	if err != nil {
		return err
	}
	counts, err := a.slugCounts(c)
	if err != nil {
		return err
	}
	ada, err := a.Svc.SlugBisaDibeli(c.Context())
	if err != nil {
		return err
	}
	// Layanan yang punya nominal game dari AidiPay (untuk saklar zona).
	apRows, err := database.For[models.Product](a.App.DB).Select("slug").Where("product_type", toko.SyncGameFeature).
		WhereRaw("provider = ? OR alt_provider = ?", toko.ProviderAidiPay, toko.ProviderAidiPay).Get(c.Context())
	if err != nil {
		return err
	}
	// Saklar zona hanya berarti bila game memakai AidiPay.
	aturan, err := a.Svc.AturanKategori(c.Context())
	if err != nil {
		return err
	}
	apGame := map[string]bool{}
	for _, p := range apRows {
		apGame[p.Slug] = aturan["game"].Utama == toko.ProviderAidiPay || aturan["game"].Cadangan == toko.ProviderAidiPay
	}
	status := c.Query("status")
	plan, err := a.Svc.MergePlan(c.Context())
	if err != nil {
		return err
	}
	merges, err := database.For[models.ServiceMerge](a.App.DB).Get(c.Context())
	if err != nil {
		return err
	}
	merged := map[int64]bool{}
	for _, m := range merges {
		merged[m.TargetID] = true
	}
	l := List{Title: "Service Management", Subtitle: "Layanan yang tampil di toko (halaman /{slug})",
		Buttons: []Action{
			{Label: "Buat otomatis dari produk", URL: "/admin/services/auto", Post: true, Tone: "warn",
				Confirm: "Buat layanan dari brand produk yang belum punya layanan, lalu masukkan produknya? Layanan baru langsung tampil di toko. Yang sudah ada tidak diubah."},
			{Label: "Rapikan layanan otomatis", URL: "/admin/services/tidy", Post: true, Tone: "warn",
				Confirm: "Isi format nomor tujuan (satu atau dua input), deskripsi, cara top up dan catatan, lalu pindahkan layanan dari kategori Umum/Lainnya ke kategori yang cocok? Hanya bagian yang belum kamu atur: isian yang masih bawaan, teks yang masih kosong, dan kategori umum. Yang sudah kamu ubah tidak disentuh."},
			{Label: "+ Tambah Service", URL: "/admin/services/new", Tone: "dark"}},
		Filters:      []Filter{{Name: "search", Label: "Cari service...", Value: c.Query("search")}, {Name: "category_id", Label: "Semua Kategori", Type: "select", Value: c.Query("category_id"), Options: catOpts}, {Name: "status", Label: "Semua Status", Type: "select", Value: status, Options: []Opt{{"active", "Aktif"}, {"inactive", "Nonaktif"}}}},
		FilterAction: "/admin/services",
		Heads:        []string{"Service", "Kategori", "Format", "Status", "Dilihat", "Aksi"}}
	for i, s := range rows {
		if status == "active" && !s.IsActive || status == "inactive" && s.IsActive {
			continue
		}
		st := yesNo(s.IsActive, "Aktif", "Nonaktif")
		cell := Cell{Text: s.Name, Sub: "/" + s.Slug, Img: deref(s.Logo), Link: "/" + s.Slug}
		if s.IsPopular {
			cell.Extra = []Badge{{"Populer", "amber"}}
		}
		if s.DisplayPriority > 0 {
			cell.Extra = append(cell.Extra, Badge{"Prioritas " + itoa(s.DisplayPriority), "blue"})
		}
		if s.IsActive && !ada[s.Slug] {
			cell.Extra = append(cell.Extra, Badge{"Tidak tampil: belum ada produk aktif", "red"})
		}
		format := "Satu input"
		if s.CustomerNoFormat == "dua_input" {
			format = "Dua input"
		}
		catName, _ := data[i]["category_name"].(string)
		var zona []Action
		if apGame[s.Slug] && toko.Berzona(s) {
			url := "/admin/services/" + i64(s.ID) + "/aidipay-zona"
			if s.AidiPayZona {
				zona = []Action{{Label: "Tahan AidiPay", URL: url, Post: true, Tone: "plain", Fields: map[string]string{"on": "0"},
					Confirm: "Berhenti menjual nominal AidiPay " + s.Name + " di toko?"}}
			} else {
				cell.Extra = append(cell.Extra, Badge{"AidiPay ditahan: zona belum diuji", "amber"})
				zona = []Action{{Label: "Nyalakan AidiPay", URL: url, Post: true, Tone: "warn", Fields: map[string]string{"on": "1"},
					Confirm: "Sudah ada satu pesanan uji AidiPay " + s.Name + " lewat menu Topup yang masuk ke akun yang benar? Sesudah dinyalakan, pembeli bisa membeli nominal AidiPay."}}
			}
		}
		var unmerge []Action
		if merged[s.ID] {
			unmerge = []Action{{Label: "Pisahkan lagi", URL: "/admin/services/" + i64(s.ID) + "/unmerge", Post: true, Tone: "plain",
				Confirm: "Pisahkan lagi layanan yang digabung ke " + s.Name + "?"}}
		}
		l.Rows = append(l.Rows, Row{
			Cells: []Cell{cell, {Text: catName}, {Text: format, Sub: s.Field1Label}, {Badge: st.Text, Tone: st.Tone}, {Text: itoa(s.ViewCount)}},
			Actions: append([]Action{
				{Label: fmt.Sprintf("Produk (%d)", counts[s.Slug]), URL: "/admin/services/" + i64(s.ID) + "/products", Tone: "dark"},
				{Label: "Edit", URL: editURL("/admin/services", s.ID), Tone: "warn"},
				{Label: "Delete", URL: "/admin/services/" + i64(s.ID) + "/delete", Post: true, Tone: "danger", Confirm: "Hapus service " + s.Name + "?"},
			}, append(zona, unmerge...)...),
		})
	}
	if len(plan.Groups) > 0 {
		var labels []string
		for _, g := range plan.Groups {
			labels = append(labels, g.Label())
		}
		l.Buttons = append([]Action{{Label: fmt.Sprintf("Gabungkan layanan sejenis (%d)", len(labels)), URL: "/admin/services/merge", Post: true, Tone: "warn",
			Confirm: "Gabungkan layanan yang sama menjadi satu? " + strings.Join(labels, "; ") + ". Bisa dibatalkan dengan tombol Pisahkan lagi."}}, l.Buttons...)
	}
	return a.render(c, "admin/list", "Service", web.Map{"List": l})
}

func (a *Admin) serviceForm(c *web.Context) (Form, error) {
	catOpts, err := a.categoryOptions(c, "Pilih Kategori")
	if err != nil {
		return Form{}, err
	}
	f := Form{Title: "Tambah Service", Action: "/admin/services", Back: "/admin/services", Multipart: true, Fields: []Field{
		{Name: "name", Label: "Nama service", Type: "text", Required: true},
		{Name: "category_id", Label: "Kategori", Type: "select", Options: catOpts, Required: true},
		{Name: "customer_no_format", Label: "Format nomor tujuan", Type: "select", Options: []Opt{{"satu_input", "Satu input"}, {"dua_input", "Dua input (misalnya User ID + Zone ID)"}}, Value: "satu_input"},
		{Name: "example_format", Label: "Contoh format", Type: "text"},
		{Name: "field1_label", Label: "Label field 1", Type: "text", Required: true, Value: "User ID"},
		{Name: "field1_placeholder", Label: "Placeholder field 1", Type: "text", Required: true, Value: "Masukkan User ID"},
		{Name: "field2_label", Label: "Label field 2", Type: "text", Help: "Hanya untuk format dua input"},
		{Name: "field2_placeholder", Label: "Placeholder field 2", Type: "text"},
		{Name: "description", Label: "Deskripsi", Type: "textarea", Rows: 3},
		{Name: "how_to_topup", Label: "Cara top up", Type: "textarea", Rows: 4},
		{Name: "notes", Label: "Catatan", Type: "textarea", Rows: 3},
		{Name: "logo", Label: "Logo (maks. 5MB)", Type: "file", Remove: "remove_logo"},
		{Name: "icon", Label: "Ikon item di kartu nominal, misalnya diamond atau UC (maks. 5MB)", Type: "file", Remove: "remove_icon"},
		{Name: "banner", Label: "Banner halaman pesan (disarankan 1600 x 500, maks. 5MB)", Type: "file", Remove: "remove_banner"},
		{Name: "is_active", Label: "Aktif", Type: "checkbox", Checked: true},
		{Name: "is_popular", Label: "Populer", Type: "checkbox"},
		{Name: "display_priority", Label: "Prioritas tampil", Type: "number", Min: "0", Value: "0",
			Help: "Angka lebih besar tampil lebih dulu di kategori dan daftar populer. 0 = urutan biasa."},
	}}
	if id := idParam(c, "id"); id > 0 {
		s, err := find(c.Context(), a.services(), id, "Service tidak ditemukan")
		if err != nil {
			return f, web.Abort(http.StatusNotFound, "Service tidak ditemukan")
		}
		f.Title, f.Action = "Edit Service", "/admin/services/"+i64(s.ID)
		f.Subtitle = "URL: /" + s.Slug
		vals := []string{s.Name, i64(s.CategoryID), s.CustomerNoFormat, deref(s.ExampleFormat), s.Field1Label, s.Field1Placeholder,
			deref(s.Field2Label), deref(s.Field2Placeholder), deref(s.Description), deref(s.HowToTopup), deref(s.Notes)}
		for i, v := range vals {
			f.Fields[i].Value = v
		}
		f.Fields[11].Img, f.Fields[12].Img, f.Fields[13].Img = deref(s.Logo), deref(s.Icon), deref(s.Banner)
		f.Fields[14].Checked, f.Fields[15].Checked = s.IsActive, s.IsPopular
		f.Fields[16].Value = itoa(s.DisplayPriority)
	}
	return f, nil
}

func (a *Admin) ServiceForm(c *web.Context) error {
	f, err := a.serviceForm(c)
	if err != nil {
		return err
	}
	return a.showForm(c, f, nil, nil)
}
