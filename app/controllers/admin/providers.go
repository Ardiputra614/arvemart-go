package admin

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
)

// Provider (app/api/admin/providers, lib/admin-providers.ts).

var providerNames = []string{"vipreseller", "digiflazz"}

func (a *Admin) providers() *database.Query[models.Provider] {
	return database.For[models.Provider](a.App.DB)
}

// providerMap: kolom config dikirim sebagai objek JSON seperti driver Next.
func providerMap(p models.Provider) map[string]any {
	m := toMap(p)
	if p.Config != nil {
		var v any
		if json.Unmarshal([]byte(*p.Config), &v) == nil {
			m["config"] = v
		}
	}
	return m
}

func providerMaps(rows []models.Provider) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for _, p := range rows {
		out = append(out, providerMap(p))
	}
	return out
}

func (a *Admin) listProviders(c *web.Context) (Out, error) {
	rows, err := a.providers().OrderBy("id").Get(c.Context())
	if err != nil {
		return Out{}, err
	}
	return Out{Message: "Berhasil", Data: providerMaps(rows)}, nil
}

// providerValues sama dengan buildProviderPayload + validateProvider. config
// boleh objek JSON (API) atau teks JSON (form halaman).
func providerValues(in *Input) (map[string]any, error) {
	errs := map[string]string{}
	name := strings.ToLower(in.Str("name"))
	if name == "" {
		errs["name"] = "Provider name wajib diisi"
	} else if !slices.Contains(providerNames, name) {
		errs["name"] = "name harus salah satu dari: vipreseller, digiflazz"
	}
	if in.Str("display_name") == "" {
		errs["display_name"] = "Display name wajib diisi"
	}
	if in.Str("api_url") == "" {
		errs["api_url"] = "API URL wajib diisi"
	}
	config := "{}"
	switch v := in.Body["config"].(type) {
	case map[string]any:
		raw, _ := json.Marshal(v)
		config = string(raw)
	case string:
		if s := strings.TrimSpace(v); s != "" {
			var obj map[string]any
			if json.Unmarshal([]byte(s), &obj) != nil {
				errs["config"] = "Config harus objek JSON, misalnya {\"timeout\": 30}"
			} else {
				raw, _ := json.Marshal(obj)
				config = string(raw)
			}
		}
	}
	if len(errs) > 0 {
		return nil, invalid(errs)
	}
	active := true
	if in.Has("is_active") {
		active = in.Truthy("is_active", true)
	}
	return map[string]any{"name": name, "display_name": in.Str("display_name"), "is_active": active,
		"api_url": in.Str("api_url"), "config": config}, nil
}

func (a *Admin) createProvider(c *web.Context, in *Input) (Out, error) {
	vals, err := providerValues(in)
	if err != nil {
		return Out{}, err
	}
	if n, err := a.providers().Where("name", vals["name"]).Count(c.Context()); err != nil || n > 0 {
		if err != nil {
			return Out{}, err
		}
		return Out{}, failOn(http.StatusConflict, "name", `Provider "`+vals["name"].(string)+`" sudah terdaftar`)
	}
	cfg := vals["config"].(string)
	p := models.Provider{Name: vals["name"].(string), DisplayName: vals["display_name"].(string), IsActive: vals["is_active"].(bool),
		ApiURL: vals["api_url"].(string), Config: &cfg}
	if err := a.providers().Create(c.Context(), &p); err != nil {
		return Out{}, err
	}
	return Out{Status: http.StatusCreated, Message: "Provider berhasil ditambahkan", Data: providerMap(p)}, nil
}

func (a *Admin) updateProvider(c *web.Context, in *Input) (Out, error) {
	p, err := find(c.Context(), a.providers(), idParam(c, "id"), "Provider tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	vals, err := providerValues(in)
	if err != nil {
		return Out{}, err
	}
	if vals["name"] != p.Name {
		if n, _ := a.providers().Where("name", vals["name"]).Where("id", "!=", p.ID).Count(c.Context()); n > 0 {
			return Out{}, failOn(http.StatusConflict, "name", `Provider "`+vals["name"].(string)+`" sudah terdaftar`)
		}
	}
	if _, err := a.providers().Where("id", p.ID).Update(c.Context(), vals); err != nil {
		return Out{}, err
	}
	fresh, err := a.providers().Find(c.Context(), p.ID)
	return Out{Message: "Provider berhasil diperbarui", Data: providerMap(fresh)}, err
}

// deleteProvider hanya menonaktifkan, sama dengan Next.
func (a *Admin) deleteProvider(c *web.Context, _ *Input) (Out, error) {
	p, err := find(c.Context(), a.providers(), idParam(c, "id"), "Provider tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	if _, err := a.providers().Where("id", p.ID).Update(c.Context(), map[string]any{"is_active": false}); err != nil {
		return Out{}, err
	}
	return Out{Message: "Provider dinonaktifkan", NoData: true}, nil
}

func (a *Admin) toggleProvider(c *web.Context, _ *Input) (Out, error) {
	p, err := find(c.Context(), a.providers(), idParam(c, "id"), "Provider tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	if _, err := a.providers().Where("id", p.ID).Update(c.Context(), map[string]any{"is_active": !p.IsActive}); err != nil {
		return Out{}, err
	}
	fresh, err := a.providers().Find(c.Context(), p.ID)
	msg := "Provider dinonaktifkan"
	if fresh.IsActive {
		msg = "Provider diaktifkan"
	}
	return Out{Message: msg, Data: providerMap(fresh)}, err
}

func (a *Admin) ProvidersPage(c *web.Context) error {
	rows, err := a.providers().OrderBy("id").Get(c.Context())
	if err != nil {
		return err
	}
	l := List{Title: "Providers", Subtitle: "Provider produk. Sync otomatis hanya untuk provider yang aktif.",
		Buttons: []Action{{Label: "+ Tambah Provider", URL: "/admin/providers/new", Tone: "dark"}},
		Heads:   []string{"Provider", "API URL", "Status", "Aksi"}}
	for _, p := range rows {
		st := yesNo(p.IsActive, "Aktif", "Nonaktif")
		label := "Aktifkan"
		if p.IsActive {
			label = "Nonaktifkan"
		}
		l.Rows = append(l.Rows, Row{
			Cells: []Cell{{Text: p.DisplayName, Sub: p.Name}, {Sub: p.ApiURL}, {Badge: st.Text, Tone: st.Tone}},
			Actions: []Action{
				{Label: "Edit", URL: editURL("/admin/providers", p.ID), Tone: "warn"},
				{Label: label, URL: "/admin/providers/" + i64(p.ID) + "/toggle", Post: true, Tone: "plain"},
			},
		})
	}
	return a.render(c, "admin/list", "Providers", web.Map{"List": l})
}

func (a *Admin) providerForm(c *web.Context) (Form, error) {
	f := Form{Title: "Tambah Provider", Action: "/admin/providers", Back: "/admin/providers", Fields: []Field{
		{Name: "name", Label: "Nama provider", Type: "select", Options: []Opt{{"vipreseller", "vipreseller"}, {"digiflazz", "digiflazz"}}, Value: "vipreseller"},
		{Name: "display_name", Label: "Nama tampilan", Type: "text", Required: true},
		{Name: "api_url", Label: "API URL", Type: "text", Required: true, Placeholder: "https://api.example.com"},
		{Name: "config", Label: "Config (JSON)", Type: "json", Value: "{}", Rows: 5, Help: "Kunci API tetap di .env, bukan di sini."},
		{Name: "is_active", Label: "Aktif", Type: "checkbox", Checked: true},
	}}
	if id := idParam(c, "id"); id > 0 {
		p, err := find(c.Context(), a.providers(), id, "Provider tidak ditemukan")
		if err != nil {
			return f, web.Abort(http.StatusNotFound, "Provider tidak ditemukan")
		}
		f.Title, f.Action = "Edit Provider", "/admin/providers/"+i64(p.ID)
		f.Fields[0].Value, f.Fields[1].Value, f.Fields[2].Value = p.Name, p.DisplayName, p.ApiURL
		if p.Config != nil && *p.Config != "" {
			f.Fields[3].Value = *p.Config
		}
		f.Fields[4].Checked = p.IsActive
	}
	return f, nil
}

func (a *Admin) ProviderForm(c *web.Context) error {
	f, err := a.providerForm(c)
	if err != nil {
		return err
	}
	return a.showForm(c, f, nil, nil)
}
