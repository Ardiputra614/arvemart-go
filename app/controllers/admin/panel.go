package admin

import (
	"context"
	"encoding/json"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"testing/fstest"
	"time"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/panel"
	"github.com/Ardiputra614/arves-go/router"
	"github.com/Ardiputra614/arves-go/validate"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/sanitasi"
	"arvemart-go/app/services/toko"
)

// Tabel sederhana (kategori, FAQ, provider, voucher, kategori blog) memakai
// ARVES Panel: daftar, cari, urutkan, form, ekspor CSV dan pulihkan data
// terhapus tidak ditulis sendiri. Halaman lain (transaksi, produk, margin,
// monitor, dan seterusnya) tetap buatan sendiri dan tampil di menu yang sama.
// API JSON /api/admin/* tidak lewat sini; aturan isiannya dibuat sama.

// Panel merakit panel di /admin.
func (a *Admin) Panel() *panel.Panel {
	auth.Define("panel.access", func(c *web.Context, _ int64, _ any) bool {
		u := me(c)
		return u.IsActive && u.IsAdmin()
	})
	// Provider dipakai transaksi lama, jadi hanya bisa dinonaktifkan.
	auth.Define("providers.delete", func(*web.Context, int64, any) bool { return false })
	// Ulasan hanya datang dari pembeli; admin hanya bisa menyembunyikan.
	auth.Define("reviews.create", func(*web.Context, int64, any) bool { return false })
	auth.Define("reviews.delete", func(*web.Context, int64, any) bool { return false })

	p := panel.New(a.App, panel.Config{Title: "AdminPanel", Home: "/admin/dashboard", Views: panelViews(), Data: a.panelData})
	add := map[string]func(*panel.Panel, NavItem){
		"/admin/categories": a.panelKategori, "/admin/faq": a.panelFAQ, "/admin/providers": a.panelProvider,
		"/admin/vouchers": a.panelVoucher, "/admin/blog/categories": a.panelKategoriBlog,
		"/admin/reviews": a.panelUlasan,
	}
	for _, n := range navItems {
		switch fn := add[n.Href]; {
		case n.Href == "/admin/dashboard":
		case fn != nil:
			fn(p, n)
		default:
			p.AddLink(panel.Link{Label: n.Label, Href: n.Href, Icon: panelIcon(n.Icon)})
		}
	}
	return p
}

// ViewFS adalah folder resources/views, diisi saat app dirakit.
var ViewFS fs.FS

// panelViews: layout panel dan potongan admin yang dipakainya, supaya halaman
// panel tampil sama dengan halaman admin lain.
func panelViews() fs.FS {
	out := fstest.MapFS{}
	for to, from := range map[string]string{
		"layouts/app.html":           "panel/app.html",
		"components/admin-side.html": "components/admin-side.html",
		"components/admin-head.html": "components/admin-head.html",
		"components/admin-icon.html": "components/admin-icon.html",
	} {
		data, err := fs.ReadFile(ViewFS, from)
		if err != nil {
			panic("panel: " + err.Error())
		}
		out[to] = &fstest.MapFile{Data: data}
	}
	return out
}

func (a *Admin) panelData(c *web.Context) (any, error) {
	u := me(c)
	return web.Map{"Nav": navFor(c.Request.URL.Path), "Me": u, "Initial": initial(u.Name), "Token": c.Session().Token,
		"AppName": models.Profil(c.Context()).ApplicationName,
		"CSS":     a.App.Views.Asset("app.css"), "PanelCSS": a.App.Views.Asset("panel-admin.css")}, nil
}

// MountPanel memasang panel di r, grup yang sudah dijaga Guard.
func (a *Admin) MountPanel(r *router.Router) { a.Panel().MountOn(r) }

func panelIcon(name string) string {
	switch name {
	case "cart", "card", "ticket", "wallet", "percent":
		return "receipt"
	case "message", "chat":
		return "inbox"
	case "feather", "help", "panel":
		return "file"
	case "box":
		return "package"
	}
	return name
}

func slugOf(n NavItem) string { return strings.TrimPrefix(n.Href, "/admin/") }

// hitung menghitung baris T per id induk, untuk kolom jumlah di daftar.
func hitung[T any](db *database.DB, col string) func(context.Context, []int64) (map[int64]string, error) {
	return func(ctx context.Context, ids []int64) (map[int64]string, error) {
		in := make([]any, len(ids))
		for i, id := range ids {
			in[i] = id
		}
		n, err := database.For[T](db).WhereIn(col, in...).CountBy(ctx, col)
		if err != nil {
			return nil, err
		}
		out := map[int64]string{}
		for _, id := range ids {
			out[id] = strconv.FormatInt(n[strconv.FormatInt(id, 10)], 10)
		}
		return out, nil
	}
}

func (a *Admin) panelKategori(p *panel.Panel, n NavItem) {
	panel.Add(p, panel.Resource[models.Category]{
		Slug: slugOf(n), Label: "Kategori", Icon: "folder", OrderBy: []string{"name"}, PerPage: 25,
		Table: []*panel.Column{panel.Text("name").Label("Nama").Searchable().Sortable(), panel.Bool("is_active").Label("Aktif"),
			panel.Computed("Layanan", hitung[models.Service](a.App.DB, "category_id")), panel.Date("created_at").Label("Dibuat").Sortable()},
		Form: []*panel.Field{
			panel.TextInput("name").Label("Nama kategori").Required().Max(255),
			panel.Toggle("is_active").Label("Aktif").Default("1").Help("Kategori nonaktif tidak tampil di toko."),
		},
		// Bukan Unique(): itu ikut menghitung kategori yang sudah dihapus,
		// sehingga kategori bernama sama tidak bisa diubah sama sekali.
		Check: func(ctx context.Context, cat *models.Category) (validate.Errors, error) {
			taken, err := a.namaKategoriDipakai(ctx, cat.ID, cat.Name)
			if err != nil || !taken {
				return nil, err
			}
			return validate.Errors{"name": {"sudah dipakai kategori lain"}}, nil
		},
	})
}

func (a *Admin) panelFAQ(p *panel.Panel, n NavItem) {
	panel.Add(p, panel.Resource[models.Faq]{
		Slug: slugOf(n), Label: "FAQ", Icon: "file", OrderBy: []string{"order", "id"}, PerPage: 25,
		Table: []*panel.Column{panel.Text("order").Label("Urutan").Sortable(), panel.Text("question").Label("Pertanyaan").Searchable(),
			panel.Text("answer").Label("Jawaban").Searchable().Format(func(s string) string { return sanitasi.Teks(s, 140) })},
		Form: []*panel.Field{
			panel.TextInput("question").Label("Pertanyaan").Required().Max(255),
			panel.Textarea("answer").Label("Jawaban").Required().Rows(8),
			panel.NumberInput("order").Label("Urutan").Default("0"),
		},
	})
}

func (a *Admin) panelProvider(p *panel.Panel, n NavItem) {
	panel.Add(p, panel.Resource[models.Provider]{
		Slug: slugOf(n), Label: "Provider", Icon: "package", OrderBy: []string{"id"},
		Table: []*panel.Column{panel.Text("display_name").Label("Provider").Searchable(), panel.Text("name").Label("Kode"),
			panel.Text("priority").Label("Urutan"),
			panel.Text("api_url").Label("API URL"), panel.Bool("is_active").Label("Aktif")},
		Form: []*panel.Field{
			panel.Select("name", providerNames...).Label("Kode provider").Required().Unique(),
			panel.TextInput("display_name").Label("Nama tampilan").Required().Max(255),
			panel.URLInput("api_url").Label("API URL").Required().Max(255),
			panel.Textarea("config").Label("Config (JSON)").Default("{}").Rows(5).Help("Kunci API tetap di .env, bukan di sini.").Rule(jsonObject),
			panel.NumberInput("priority").Label("Urutan").Default("0").Help("Tidak dipakai untuk pesanan. Utama dan cadangan diatur di menu Provider per kategori."),
			panel.Toggle("is_active").Label("Aktif").Default("1").Help("Sync otomatis hanya untuk provider yang aktif. Produk provider yang tidak aktif disembunyikan dari toko, kecuali punya pasangan di provider yang aktif."),
		},
		Check: func(_ context.Context, it *models.Provider) (validate.Errors, error) {
			if it.Config == nil {
				kosong := "{}"
				it.Config = &kosong
			}
			return nil, nil
		},
	})
}

func jsonObject(s string) string {
	var m map[string]any
	if json.Unmarshal([]byte(s), &m) != nil || m == nil {
		return `harus objek JSON, misalnya {"timeout": 30}`
	}
	return ""
}

// ribuan mengenali 2.000 yang bisa terbaca sebagai dua koma nol.
var ribuan = regexp.MustCompile(`^\d{1,3}\.\d{3}$`)

func (a *Admin) panelVoucher(p *panel.Panel, n NavItem) {
	db := a.App.DB
	persen := panel.Option{Value: "percentage", Label: "Persen (%)"}
	nominal := panel.Option{Value: "fixed", Label: "Nominal (Rp)"}
	hari := func() string { return time.Now().In(toko.Jakarta).Format("2006-01-02") }
	panel.Add(p, panel.Resource[models.Voucher]{
		Slug: slugOf(n), Label: "Voucher", Icon: "receipt",
		Table: []*panel.Column{panel.Text("code").Label("Kode").Searchable().Sortable(), panel.Computed("Diskon", a.diskon),
			panel.Money("min_purchase").Label("Min. belanja"), panel.Text("used_count").Label("Dipakai"), panel.Text("max_uses").Label("Maksimal"),
			panel.Date("valid_from").Label("Mulai").Sortable(), panel.Date("valid_until").Label("Sampai").Sortable(), panel.Bool("is_active").Label("Aktif")},
		Filters: []*panel.Filter{panel.SelectFilter("discount_type").Label("Tipe").Options(persen, nominal)},
		Form: []*panel.Field{
			panel.TextInput("code").Label("Kode").Required().Max(50).Help("Otomatis huruf besar."),
			panel.Select("discount_type").Options(persen, nominal).Label("Tipe diskon").Required().Default("percentage"),
			panel.NumberInput("discount_value").Label("Nilai diskon").Required().Help("Persen maksimal 100. Nominal ditulis tanpa titik, misalnya 2000.").
				Rule(func(v string) string {
					if ribuan.MatchString(v) {
						return "tulis tanpa titik, misalnya 2000"
					}
					return ""
				}),
			panel.MoneyInput("min_purchase").Label("Minimal belanja").Min(0).Default("0"),
			panel.NumberInput("max_uses").Label("Maksimal pemakaian").Required().Default("1"),
			panel.DateInput("valid_from").Local().Label("Berlaku mulai").Required().DefaultFrom(hari),
			panel.DateInput("valid_until").Local().Label("Berlaku sampai").Required(),
			panel.Toggle("is_active").Label("Aktif").Default("1"),
		},
		// Aturannya sama dengan API: validateVoucher.
		Check: func(ctx context.Context, v *models.Voucher) (validate.Errors, error) {
			v.Code = strings.ToUpper(v.Code)
			e := validate.Errors{}
			for col, msg := range validateVoucher(*v, !v.ValidUntil.IsZero()) {
				e[col] = []string{msg}
			}
			taken, err := database.For[models.Voucher](db).Where("code", v.Code).Where("id", "!=", v.ID).Exists(ctx)
			if taken {
				e["code"] = []string{"Kode voucher sudah dipakai"}
			}
			return e, err
		},
	})
}

// diskon menulis nilai voucher sesuai tipenya: 10% atau Rp 2.000.
func (a *Admin) diskon(ctx context.Context, ids []int64) (map[int64]string, error) {
	in := make([]any, len(ids))
	for i, id := range ids {
		in[i] = id
	}
	rows, err := a.vouchers().WithTrashed().WhereIn("id", in...).Get(ctx)
	out := map[int64]string{}
	for _, v := range rows {
		out[v.ID] = "Rp " + rupiah(v.DiscountValue)
		if v.DiscountType == "percentage" {
			out[v.ID] = ftoa(v.DiscountValue) + "%"
		}
	}
	return out, err
}

func (a *Admin) panelUlasan(p *panel.Panel, n NavItem) {
	panel.Add(p, panel.Resource[models.ServiceReview]{
		Slug: slugOf(n), Label: "Ulasan", Icon: "inbox", PerPage: 25,
		Table: []*panel.Column{panel.Computed("Layanan", a.layananUlasan), panel.Text("name").Label("Pembeli").Searchable(),
			panel.Text("rating").Label("Bintang").Sortable(), panel.Text("comment").Label("Ulasan").Searchable(),
			panel.Bool("is_hidden").Label("Disembunyikan"), panel.Date("created_at").Label("Dikirim").Sortable()},
		Form: []*panel.Field{
			panel.Toggle("is_hidden").Label("Sembunyikan").Help("Ulasan yang disembunyikan tidak tampil dan tidak dihitung di toko. Isinya tidak bisa diubah."),
		},
	})
}

// layananUlasan menulis nama layanan tiap ulasan.
func (a *Admin) layananUlasan(ctx context.Context, ids []int64) (map[int64]string, error) {
	in := make([]any, len(ids))
	for i, id := range ids {
		in[i] = id
	}
	rows, err := database.For[models.ServiceReview](a.App.DB).WhereIn("id", in...).Get(ctx)
	if err != nil {
		return nil, err
	}
	sids := make([]any, len(rows))
	for i, r := range rows {
		sids[i] = r.ServiceID
	}
	services, err := database.For[models.Service](a.App.DB).WithTrashed().WhereIn("id", sids...).Get(ctx)
	names := map[int64]string{}
	for _, s := range services {
		names[s.ID] = s.Name
	}
	out := map[int64]string{}
	for _, r := range rows {
		out[r.ID] = names[r.ServiceID]
	}
	return out, err
}

func (a *Admin) panelKategoriBlog(p *panel.Panel, n NavItem) {
	tipe := []panel.Option{{Value: "both", Label: "Artikel dan cerita"}, {Value: "article", Label: "Artikel"}, {Value: "story", Label: "Cerita"}}
	panel.Add(p, panel.Resource[models.BlogCategory]{
		Slug: slugOf(n), Label: "Kategori blog", Icon: "folder", OrderBy: []string{"order", "id"}, PerPage: 25,
		Table: []*panel.Column{panel.Text("name").Label("Nama").Searchable().Sortable(), panel.Text("slug").Label("Slug"),
			panel.Text("type").Label("Dipakai untuk").Format(func(s string) string {
				for _, o := range tipe {
					if o.Value == s {
						return o.Label
					}
				}
				return s
			}),
			panel.Computed("Artikel", hitung[models.BlogArticle](a.App.DB, "category_id")), panel.Text("order").Label("Urutan").Sortable(), panel.Bool("is_active").Label("Aktif")},
		Filters: []*panel.Filter{panel.SelectFilter("type").Label("Dipakai untuk").Options(tipe...)},
		Form: []*panel.Field{
			panel.TextInput("name").Label("Nama").Required().Max(255),
			panel.SlugInput("slug", "name").Label("Slug").Required().Max(255).Unique().Help("Kosongkan untuk dibuat dari nama."),
			panel.Select("type").Options(tipe...).Label("Dipakai untuk").Required().Default("both"),
			panel.Textarea("description").Label("Deskripsi"),
			panel.NumberInput("order").Label("Urutan").Default("0"),
			panel.Toggle("is_active").Label("Aktif").Default("1"),
		},
		CanDelete: func(ctx context.Context, cat models.BlogCategory) error {
			msg, err := a.blogCatUsed(ctx, cat.ID)
			if err == nil && msg != "" {
				return panel.Refuse(msg)
			}
			return err
		},
	})
}
