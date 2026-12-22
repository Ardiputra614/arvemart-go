package admin

import (
	"net/http"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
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
