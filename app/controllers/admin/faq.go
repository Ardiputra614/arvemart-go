package admin

import (
	"net/http"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/sanitasi"
)

// FAQ (app/api/admin/faq). Jawaban disimpan apa adanya.

func (a *Admin) faqs() *database.Query[models.Faq] { return database.For[models.Faq](a.App.DB) }

func (a *Admin) listFaqs(c *web.Context) (Out, error) {
	return list(a.faqs().OrderBy("order").OrderBy("id").Get(c.Context()))
}

func (a *Admin) createFaq(c *web.Context, in *Input) (Out, error) {
	q, ans := in.Str("question"), in.Str("answer")
	errs := map[string]string{}
	if q == "" {
		errs["question"] = "Pertanyaan wajib diisi"
	} else if len(q) > 255 {
		errs["question"] = "Pertanyaan maksimal 255 karakter"
	}
	if ans == "" {
		errs["answer"] = "Jawaban wajib diisi"
	}
	if len(errs) > 0 {
		return Out{}, invalid(errs)
	}
	row := models.Faq{Question: q, Answer: ans, Order: int(in.Int("order"))}
	if err := a.faqs().Create(c.Context(), &row); err != nil {
		return Out{}, err
	}
	return Out{Status: http.StatusCreated, Message: "FAQ berhasil ditambahkan", Data: row}, nil
}

func (a *Admin) updateFaq(c *web.Context, in *Input) (Out, error) {
	row, err := find(c.Context(), a.faqs(), idParam(c, "id"), "FAQ tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	vals := map[string]any{}
	if in.Has("question") {
		q := in.Str("question")
		if q == "" {
			return Out{}, invalid1("question", "Pertanyaan wajib diisi")
		}
		if len(q) > 255 {
			return Out{}, invalid1("question", "Pertanyaan maksimal 255 karakter")
		}
		vals["question"] = q
	}
	if in.Has("answer") {
		ans := in.Str("answer")
		if ans == "" {
			return Out{}, invalid1("answer", "Jawaban wajib diisi")
		}
		vals["answer"] = ans
	}
	if in.Has("order") {
		vals["order"] = in.Int("order")
	}
	if len(vals) == 0 {
		return Out{}, fail(http.StatusBadRequest, "Tidak ada data untuk diperbarui")
	}
	if _, err := a.faqs().Where("id", row.ID).Update(c.Context(), vals); err != nil {
		return Out{}, err
	}
	fresh, err := a.faqs().Find(c.Context(), row.ID)
	return Out{Message: "FAQ berhasil diperbarui", Data: fresh}, err
}

func (a *Admin) deleteFaq(c *web.Context, _ *Input) (Out, error) {
	row, err := find(c.Context(), a.faqs(), idParam(c, "id"), "FAQ tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	if _, err := a.faqs().Where("id", row.ID).Delete(c.Context()); err != nil {
		return Out{}, err
	}
	return Out{Message: "FAQ berhasil dihapus", NoData: true}, nil
}

func (a *Admin) FaqPage(c *web.Context) error {
	rows, err := a.faqs().OrderBy("order").OrderBy("id").Get(c.Context())
	if err != nil {
		return err
	}
	l := List{Title: "FAQ", Subtitle: "Pertanyaan yang sering ditanyakan",
		Buttons: []Action{{Label: "+ Tambah FAQ", URL: "/admin/faq/new", Tone: "dark"}},
		Heads:   []string{"Urutan", "Pertanyaan", "Jawaban", "Aksi"}}
	for _, r := range rows {
		ans := sanitasi.Teks(r.Answer, 0)
		if len([]rune(ans)) > 140 {
			ans = string([]rune(ans)[:140]) + "..."
		}
		l.Rows = append(l.Rows, Row{
			Cells: []Cell{{Text: itoa(r.Order)}, {Text: r.Question}, {Sub: ans}},
			Actions: []Action{
				{Label: "Edit", URL: editURL("/admin/faq", r.ID), Tone: "warn"},
				{Label: "Delete", URL: "/admin/faq/" + i64(r.ID) + "/delete", Post: true, Tone: "danger", Confirm: "Hapus FAQ ini?"},
			},
		})
	}
	return a.render(c, "admin/list", "FAQ", web.Map{"List": l})
}

func (a *Admin) faqForm(c *web.Context) (Form, error) {
	f := Form{Title: "Tambah FAQ", Action: "/admin/faq", Back: "/admin/faq", Fields: []Field{
		{Name: "question", Label: "Pertanyaan", Type: "text", Required: true, Wide: true},
		{Name: "answer", Label: "Jawaban", Type: "textarea", Required: true, Rows: 6},
		{Name: "order", Label: "Urutan", Type: "number", Value: "0"},
	}}
	if id := idParam(c, "id"); id > 0 {
		r, err := find(c.Context(), a.faqs(), id, "FAQ tidak ditemukan")
		if err != nil {
			return f, web.Abort(http.StatusNotFound, "FAQ tidak ditemukan")
		}
		f.Title, f.Action = "Edit FAQ", "/admin/faq/"+i64(r.ID)
		f.Fields[0].Value, f.Fields[1].Value, f.Fields[2].Value = r.Question, r.Answer, itoa(r.Order)
	}
	return f, nil
}

func (a *Admin) FaqForm(c *web.Context) error {
	f, err := a.faqForm(c)
	if err != nil {
		return err
	}
	return a.showForm(c, f, nil, nil)
}
