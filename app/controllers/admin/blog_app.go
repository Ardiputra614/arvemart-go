package admin

import (
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
)

// Blog untuk aplikasi admin (/api/app/blog). Aksinya sama dengan web admin
// (blog.go); yang khusus di sini hanya daftar tanpa isi (hemat kuota HP) dan
// satu artikel lengkap untuk dibaca sebelum disetujui.

// appArticle adalah artikel untuk aplikasi; dari_penulis menandai tulisan dari
// akun penulis (token).
func appArticle(r models.BlogArticle, cats map[int64]models.BlogCategory) map[string]any {
	m := withCat(toMap(r), r.CategoryID, cats)
	m["dari_penulis"] = r.WriterID != nil
	return m
}

func (a *Admin) appListArticles(c *web.Context) (Out, error) {
	const limit = 20
	page := max(1, atoi(c.Query("page"), 1))
	q := a.articleQuery(c)
	total, err := q.Count(c.Context())
	if err != nil {
		return Out{}, err
	}
	rows, err := q.Limit(limit).Offset((page - 1) * limit).Get(c.Context())
	if err != nil {
		return Out{}, err
	}
	cats, err := a.blogCatNames(c.Context())
	if err != nil {
		return Out{}, err
	}
	drafts, err := a.articles().Where("status", "draft").Count(c.Context())
	if err != nil {
		return Out{}, err
	}
	data := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		m := appArticle(r, cats)
		delete(m, "content")
		data = append(data, m)
	}
	last := max(1, int((total+limit-1)/limit))
	return Out{Message: "Berhasil", Data: data, Extra: web.Map{"meta": web.Map{
		"page": page, "total": total, "total_page": last, "draf": drafts}}}, nil
}

func (a *Admin) appShowArticle(c *web.Context) (Out, error) {
	r, err := find(c.Context(), a.articles(), idParam(c, "id"), "Artikel tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	cats, err := a.blogCatNames(c.Context())
	if err != nil {
		return Out{}, err
	}
	return Out{Message: "Berhasil", Data: appArticle(r, cats)}, nil
}
