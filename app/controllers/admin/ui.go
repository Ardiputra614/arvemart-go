package admin

import (
	"fmt"
	"net/url"
	"strconv"

	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/services/wa"
)

// Bagian tampilan umum untuk halaman daftar dan form admin. Isi selalu
// teks biasa (di-escape template), jadi data dari database aman ditampilkan.

// Opt adalah satu pilihan di select.
type Opt struct {
	Value, Label string
}

// Cell adalah satu sel tabel.
type Cell struct {
	Text  string // teks utama
	Sub   string // teks kecil di bawahnya
	Badge string // label berwarna (dipakai bila Text kosong atau di samping)
	Tone  string // green, red, amber, blue, gray, indigo, pink
	Img   string // URL gambar kecil
	Link  string // tautan teks utama
	Mono  bool
	Extra []Badge // badge tambahan
}

// Badge adalah label kecil berwarna.
type Badge struct{ Text, Tone string }

// Action adalah tombol: tautan GET, atau form POST bila Post true.
type Action struct {
	Label   string
	URL     string
	Post    bool
	Confirm string // teks konfirmasi sebelum dikirim
	Tone    string // primary, danger, warn, plain
	Fields  map[string]string
}

// Row adalah satu baris tabel.
type Row struct {
	Cells   []Cell
	Actions []Action
}

// Filter adalah satu kotak filter di atas tabel (form GET).
type Filter struct {
	Name, Label, Type, Value string // Type: search, select, date
	Options                  []Opt
}

// Pager adalah navigasi halaman.
type Pager struct {
	Page, Last int
	Total      int64
	Prev, Next string
}

// List adalah data halaman daftar umum (view admin/list).
type List struct {
	Title, Subtitle string
	Note            string
	Buttons         []Action
	Filters         []Filter
	FilterAction    string
	Heads           []string
	Rows            []Row
	Empty           string
	Pager           *Pager
}

// Field adalah satu isian form.
type Field struct {
	Name, Label, Type string // text, number, email, password, textarea, editor, select, checkbox, file, date, time, datetime, hidden, json
	Value             string
	Checked           bool
	Options           []Opt
	Help, Placeholder string
	Required          bool
	Img               string // gambar sekarang (untuk file)
	Remove            string // nama checkbox hapus gambar
	Wide              bool   // memakai lebar penuh
	Step, Min         string
	Rows              int
	Upload            string // URL upload gambar editor
}

// Form adalah data halaman form umum (view admin/form).
type Form struct {
	Title, Subtitle string
	Action          string
	Back            string
	Submit          string
	Multipart       bool
	Fields          []Field
	Errors          map[string]string
	Note            string
}

// withInput mengisi ulang nilai form dari input yang gagal disimpan.
func (f *Form) withInput(in *Input) {
	if in == nil {
		return
	}
	for i := range f.Fields {
		fl := &f.Fields[i]
		switch fl.Type {
		case "file", "password":
			continue
		case "checkbox":
			fl.Checked = in.Truthy(fl.Name, false)
		default:
			if in.Has(fl.Name) {
				fl.Value = in.Raw(fl.Name)
			}
		}
	}
}

// showForm menampilkan form; bila err berisi kesalahan validasi, isian dan
// pesan per field ikut tampil dengan status 422.
func (a *Admin) showForm(c *web.Context, f Form, in *Input, err error) error {
	f.Errors = map[string]string{}
	data := web.Map{"Form": f, "Error": ""}
	if err != nil {
		e, ok := asErr(err)
		if !ok {
			a.log().Error("[ADMIN] "+err.Error(), "path", c.Request.URL.Path)
			e = fail(500, "Terjadi kesalahan server")
		}
		f.withInput(in)
		f.Errors = map[string]string{}
		for k, v := range e.Fields {
			f.Errors[k] = v
		}
		if e.Field != "" {
			f.Errors[e.Field] = e.Msg
		}
		data["Form"] = f
		data["Error"] = e.Msg
		c.Status(e.Status)
	}
	return a.render(c, "admin/form", f.Title, data)
}

// pager membuat navigasi halaman dengan query yang sama.
func pager(c *web.Context, base string, page, perPage int, total int64) *Pager {
	last := int((total + int64(perPage) - 1) / int64(perPage))
	if last < 1 {
		last = 1
	}
	p := &Pager{Page: page, Last: last, Total: total}
	link := func(n int) string {
		q := url.Values{}
		for k, v := range c.Request.URL.Query() {
			q[k] = v
		}
		q.Set("page", strconv.Itoa(n))
		return query(base, q)
	}
	if page > 1 {
		p.Prev = link(page - 1)
	}
	if page < last {
		p.Next = link(page + 1)
	}
	return p
}

func yesNo(b bool, yes, no string) Badge {
	if b {
		return Badge{yes, "green"}
	}
	return Badge{no, "red"}
}

func boolStr(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func i64(n int64) string    { return strconv.FormatInt(n, 10) }
func itoa(n int) string     { return strconv.Itoa(n) }
func ftoa(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func editURL(base string, id int64) string { return fmt.Sprintf("%s/%d/edit", base, id) }

// rupiah memformat angka dengan titik ribuan (tanpa "Rp").
func rupiah(v float64) string { return wa.Rupiah(v) }
