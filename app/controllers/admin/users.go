package admin

import (
	"net/http"
	"net/mail"
	"slices"
	"strings"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
)

// Pengguna (app/api/admin/users). Password tidak pernah ikut di jawaban
// (json:"-" di model). Setiap tambah, ubah dan hapus dicatat di audit_logs
// seperti Next.

var roles = []string{"user", "reseller", "admin", "superadmin", models.RoleWriter}

func (a *Admin) users() *database.Query[models.User] { return database.For[models.User](a.App.DB) }

// listUsers: GET /api/admin/users menjawab array langsung (frontend Next
// membaca res.data).
func (a *Admin) ListUsersAPI(c *web.Context) error {
	rows, err := a.users().OrderBy("id").Get(c.Context())
	if err != nil {
		return a.jsonErr(c, err)
	}
	if rows == nil {
		rows = []models.User{}
	}
	return c.JSON(http.StatusOK, rows)
}

func validEmail(e string) bool {
	if len(e) > 255 || strings.ContainsAny(e, " \t\r\n") {
		return false
	}
	addr, err := mail.ParseAddress(e)
	return err == nil && addr.Address == e && strings.Contains(e[strings.LastIndex(e, "@"):], ".")
}

func (a *Admin) emailTaken(c *web.Context, email string, except int64) bool {
	q := a.users().WithTrashed().Where("email", email)
	if except > 0 {
		q = q.Where("id", "!=", except)
	}
	n, _ := q.Count(c.Context())
	return n > 0
}

func (a *Admin) createUser(c *web.Context, in *Input) (Out, error) {
	name, email, hp := in.Str("name"), strings.ToLower(in.Str("email")), in.Str("no_hp")
	pass, role := in.Raw("password"), in.Str("role")
	if !in.Has("role") || role == "" {
		role = "user"
	}
	errs := map[string]string{}
	if name == "" {
		errs["name"] = "Nama wajib diisi"
	} else if len(name) > 255 {
		errs["name"] = "Nama terlalu panjang"
	}
	if email == "" {
		errs["email"] = "Email wajib diisi"
	} else if !validEmail(email) {
		errs["email"] = "Format email tidak valid"
	}
	if hp == "" {
		errs["no_hp"] = "Nomor HP wajib diisi"
	} else if len(hp) > 30 {
		errs["no_hp"] = "Nomor HP terlalu panjang"
	}
	if msg := models.PasswordError(pass); msg != "" {
		errs["password"] = msg
	}
	if !slices.Contains(roles, role) {
		errs["role"] = "Role harus salah satu dari: user, reseller, admin, superadmin, penulis"
	}
	if len(errs) > 0 {
		return Out{}, invalid(errs)
	}
	if a.emailTaken(c, email, 0) {
		return Out{}, invalid1("email", "Email sudah terdaftar")
	}
	hash, err := auth.Hash(pass)
	if err != nil {
		return Out{}, err
	}
	u := models.User{Name: name, Email: email, NoHp: hp, Password: hash, Role: role,
		IsActive: in.Truthy("is_active", true), EmailVerified: in.Truthy("email_verified", false)}
	if err := a.users().Create(c.Context(), &u); err != nil {
		return Out{}, err
	}
	a.audit(c, AuditUserCreate, "user", u.ID, nil, u, web.Map{"createdByRole": "admin"})
	return Out{Status: http.StatusCreated, Message: "User berhasil dibuat", Data: u}, nil
}

func (a *Admin) updateUser(c *web.Context, in *Input) (Out, error) {
	u, err := find(c.Context(), a.users(), idParam(c, "id"), "User tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	self := u.ID == me(c).ID
	vals := map[string]any{}
	if in.Has("name") {
		n := in.Str("name")
		if n == "" {
			return Out{}, invalid1("name", "Nama wajib diisi")
		}
		vals["name"] = n
	}
	if in.Has("email") {
		e := strings.ToLower(in.Str("email"))
		if e == "" {
			return Out{}, invalid1("email", "Email wajib diisi")
		}
		if !validEmail(e) {
			return Out{}, invalid1("email", "Format email tidak valid")
		}
		if a.emailTaken(c, e, u.ID) {
			return Out{}, invalid1("email", "Email sudah terdaftar")
		}
		vals["email"] = e
	}
	if in.Has("no_hp") {
		vals["no_hp"] = in.Str("no_hp")
	}
	if in.Has("role") {
		r := in.Str("role")
		if !slices.Contains(roles, r) {
			return Out{}, invalid1("role", "Role harus salah satu dari: user, reseller, admin, superadmin, penulis")
		}
		if self && r != models.RoleSuperadmin {
			return Out{}, invalid1("role", "Tidak bisa menurunkan role akun sendiri")
		}
		vals["role"] = r
	}
	if in.Has("is_active") {
		act := in.Truthy("is_active", false)
		if self && !act {
			return Out{}, invalid1("is_active", "Tidak bisa menonaktifkan akun sendiri")
		}
		vals["is_active"] = act
	}
	if in.Has("email_verified") {
		vals["email_verified"] = in.Truthy("email_verified", false)
	}
	if p := in.Raw("password"); p != "" {
		if msg := models.PasswordError(p); msg != "" {
			return Out{}, invalid1("password", msg)
		}
		hash, err := auth.Hash(p)
		if err != nil {
			return Out{}, err
		}
		vals["password"] = hash
	}
	if len(vals) == 0 {
		return Out{}, fail(http.StatusBadRequest, "Tidak ada data untuk diperbarui")
	}
	if _, err := a.users().Where("id", u.ID).Update(c.Context(), vals); err != nil {
		return Out{}, err
	}
	// Password atau hak berubah, atau akun ditutup: sesi lamanya tidak
	// berlaku lagi. Browser admin yang sedang dipakai tetap masuk.
	if vals["password"] != nil || vals["role"] != nil && vals["role"] != u.Role || vals["is_active"] == false {
		if err := a.endSessions(c, u.ID); err != nil {
			return Out{}, err
		}
	}
	fresh, err := a.users().Find(c.Context(), u.ID)
	if err != nil {
		return Out{}, err
	}
	a.audit(c, AuditUserUpdate, "user", u.ID, u, fresh, nil)
	return Out{Message: "User berhasil diperbarui", Data: fresh}, nil
}

// endSessions mengeluarkan semua perangkat milik satu pengguna, kecuali
// browser ini bila akunnya milik admin yang sedang masuk.
func (a *Admin) endSessions(c *web.Context, id int64) error {
	// Token aplikasi Android ikut dicabut.
	if _, err := auth.RevokeTokens(c.Context(), a.App.DB, id); err != nil {
		return err
	}
	if id == me(c).ID {
		_, err := auth.LogoutOthers(c, a.App.DB)
		return err
	}
	return auth.LogoutEverywhere(c.Context(), a.App.DB, id)
}

func (a *Admin) deleteUser(c *web.Context, _ *Input) (Out, error) {
	u, err := find(c.Context(), a.users(), idParam(c, "id"), "User tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	if u.ID == me(c).ID {
		return Out{}, fail(http.StatusBadRequest, "Tidak bisa menghapus akun sendiri")
	}
	if _, err := a.users().Where("id", u.ID).Update(c.Context(), map[string]any{"is_active": false}); err != nil {
		return Out{}, err
	}
	if _, err := a.users().Where("id", u.ID).Delete(c.Context()); err != nil {
		return Out{}, err
	}
	if err := a.endSessions(c, u.ID); err != nil {
		return Out{}, err
	}
	a.audit(c, AuditUserDelete, "user", u.ID, u, nil, nil)
	return Out{Message: "User berhasil dihapus", NoData: true}, nil
}

func (a *Admin) UsersPage(c *web.Context) error {
	page := max(1, atoi(c.Query("page"), 1))
	const per = 25
	q := a.users()
	if s := c.Query("search"); s != "" {
		q = q.WhereContains(s, "name", "email", "no_hp")
	}
	if r := c.Query("role"); r != "" {
		q = q.Where("role", r)
	}
	total, err := q.Count(c.Context())
	if err != nil {
		return err
	}
	rows, err := q.OrderBy("id").Limit(per).Offset((page - 1) * per).Get(c.Context())
	if err != nil {
		return err
	}
	l := List{Title: "Users", Subtitle: "Akun pembeli dan admin",
		Buttons:      []Action{{Label: "+ Tambah User", URL: "/admin/users/new", Tone: "dark"}},
		Filters:      []Filter{{Name: "search", Label: "Cari nama, email, HP...", Value: c.Query("search")}, {Name: "role", Label: "Semua Role", Type: "select", Value: c.Query("role"), Options: opts(roles...)}},
		FilterAction: "/admin/users",
		Heads:        []string{"Nama", "No HP", "Role", "Status", "Terdaftar", "Aksi"},
		Pager:        pager(c, "/admin/users", page, per, total)}
	for _, u := range rows {
		st := yesNo(u.IsActive, "Aktif", "Nonaktif")
		ver := Badge{"Terverifikasi", "blue"}
		if !u.EmailVerified {
			ver = Badge{"Belum verifikasi", "amber"}
		}
		tone := "gray"
		if u.Role == models.RoleSuperadmin {
			tone = "indigo"
		}
		acts := []Action{{Label: "Edit", URL: editURL("/admin/users", u.ID), Tone: "warn"}}
		if u.ID != me(c).ID {
			acts = append(acts, Action{Label: "Delete", URL: "/admin/users/" + i64(u.ID) + "/delete", Post: true, Tone: "danger", Confirm: "Hapus user " + u.Email + "?"})
		}
		l.Rows = append(l.Rows, Row{
			Cells:   []Cell{{Text: u.Name, Sub: u.Email}, {Text: u.NoHp}, {Badge: u.Role, Tone: tone}, {Extra: []Badge{st, ver}}, {Sub: tanggal(u.CreatedAt)}},
			Actions: acts,
		})
	}
	return a.render(c, "admin/list", "Users", web.Map{"List": l})
}

func (a *Admin) userForm(c *web.Context) (Form, error) {
	f := Form{Title: "Tambah User", Action: "/admin/users", Back: "/admin/users", Fields: []Field{
		{Name: "name", Label: "Nama", Type: "text", Required: true},
		{Name: "email", Label: "Email", Type: "email", Required: true},
		{Name: "no_hp", Label: "No HP", Type: "text", Required: true},
		{Name: "role", Label: "Role", Type: "select", Options: opts(roles...), Value: "user"},
		{Name: "password", Label: "Password", Type: "password", Required: true, Help: "Minimal 8 karakter"},
		{Name: "is_active", Label: "Aktif", Type: "checkbox", Checked: true},
		{Name: "email_verified", Label: "Email terverifikasi", Type: "checkbox"},
	}}
	if id := idParam(c, "id"); id > 0 {
		u, err := find(c.Context(), a.users(), id, "User tidak ditemukan")
		if err != nil {
			return f, web.Abort(http.StatusNotFound, "User tidak ditemukan")
		}
		f.Title, f.Action = "Edit User", "/admin/users/"+i64(u.ID)
		f.Fields[0].Value, f.Fields[1].Value, f.Fields[2].Value, f.Fields[3].Value = u.Name, u.Email, u.NoHp, u.Role
		f.Fields[4].Required, f.Fields[4].Help = false, "Kosongkan jika tidak diganti"
		f.Fields[5].Checked, f.Fields[6].Checked = u.IsActive, u.EmailVerified
	}
	return f, nil
}

func (a *Admin) UserForm(c *web.Context) error {
	f, err := a.userForm(c)
	if err != nil {
		return err
	}
	return a.showForm(c, f, nil, nil)
}
