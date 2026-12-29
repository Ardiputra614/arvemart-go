package controllers

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/konten"
	"arvemart-go/app/models"
)

// KontenAPIController menyediakan API JSON publik yang sama path dan bentuk
// jawabannya dengan arvemart-nextjs: /api/blog/*, /api/faq, /api/banners
// dan /api/profil-aplikasi. Galat berbentuk {"success": false, "message"}.
//
// POST dari browser wajib membawa header X-CSRF-Token (dari
// <meta name="csrf-token">), karena ARVES GO memeriksa CSRF untuk semua
// POST yang memakai cookie sesi.
type KontenAPIController struct{ App *foundation.App }

func knGagal(c *web.Context, status int, pesan string) error {
	return c.JSON(status, web.Map{"success": false, "message": pesan})
}

// knID membaca id dari JSON (angka atau teks); nil jika kosong/salah.
func knID(v any) *int64 {
	var n int64
	switch x := v.(type) {
	case float64:
		if x <= 0 || x != float64(int64(x)) {
			return nil
		}
		n = int64(x)
	case string:
		p, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		if err != nil || p <= 0 {
			return nil
		}
		n = p
	case json.Number:
		p, err := x.Int64()
		if err != nil || p <= 0 {
			return nil
		}
		n = p
	default:
		return nil
	}
	return &n
}

func knIDQuery(c *web.Context, name string) *int64 {
	if s := c.Query(name); s != "" {
		return knID(s)
	}
	return nil
}

func knFilter(c *web.Context) konten.Filter {
	return konten.Filter{Page: knAngka(c.Query("page")), Limit: knAngka(c.Query("limit")),
		Search: c.Query("search"), Category: c.Query("category")}.Rapikan()
}

// knKategoriJSON adalah kolom yang dikirim Next untuk kategori.
type knKategoriJSON struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Type        string  `json:"type"`
	Description *string `json:"description"`
	Image       *string `json:"image"`
	IsActive    bool    `json:"is_active"`
	Order       int     `json:"order"`
}

// Categories: GET /api/blog/categories?type=article|story
func (h KontenAPIController) Categories(c *web.Context) error {
	rows, err := konten.Kategoris(c.Context(), h.App.DB, strings.TrimSpace(c.Query("type")), false)
	if err != nil {
		return knGagal(c, 500, "Gagal memuat kategori")
	}
	data := make([]knKategoriJSON, 0, len(rows))
	for _, k := range rows {
		data = append(data, knKategoriJSON{ID: k.ID, Name: k.Name, Slug: k.Slug, Type: k.Type,
			Description: k.Description, Image: k.Image, IsActive: k.IsActive, Order: k.Order})
	}
	return c.JSON(200, web.Map{"message": "Berhasil", "data": data})
}

func knMeta(page, limit int, total int64, totalPage int) web.Map {
	return web.Map{"page": page, "limit": limit, "total": total, "total_page": totalPage}
}

// Articles: GET /api/blog/articles?page=&limit=&search=&category=
func (h KontenAPIController) Articles(c *web.Context) error {
	r, err := konten.DaftarArtikel(c.Context(), h.App.DB, knFilter(c))
	if err != nil {
		return knGagal(c, 500, "Gagal memuat artikel")
	}
	return c.JSON(200, web.Map{"message": "Berhasil", "data": r.Items, "meta": knMeta(r.Page, r.Limit, r.Total, r.TotalPage)})
}

// Article: GET /api/blog/articles/{slug}. Seperti Next, membuka artikel
// menambah view_count, tetapi satu IP hanya dihitung sekali per 24 jam.
func (h KontenAPIController) Article(c *web.Context) error {
	a, err := konten.ArtikelBySlug(c.Context(), h.App.DB, c.Param("slug"))
	if errors.Is(err, konten.ErrTidakAda) {
		return knGagal(c, 404, "Artikel tidak ditemukan")
	}
	if err != nil {
		return knGagal(c, 500, "Gagal memuat artikel")
	}
	if baru, err := konten.CatatView(c.Context(), h.App.DB, konten.Target{ArticleID: &a.ID}, knIP(c),
		c.Header("User-Agent"), c.Header("Referer")); err == nil && baru {
		a.ViewCount++
	}
	return c.JSON(200, web.Map{"message": "Berhasil", "data": a})
}

// Stories: GET /api/blog/stories?page=&limit=&search=&category=
func (h KontenAPIController) Stories(c *web.Context) error {
	r, err := konten.DaftarStory(c.Context(), h.App.DB, knFilter(c))
	if err != nil {
		return knGagal(c, 500, "Gagal memuat story")
	}
	return c.JSON(200, web.Map{"message": "Berhasil", "data": r.Items, "meta": knMeta(r.Page, r.Limit, r.Total, r.TotalPage)})
}

// knHalamanJSON adalah kolom halaman story yang dikirim Next.
type knHalamanJSON struct {
	ID        int64     `json:"id"`
	StoryID   int64     `json:"story_id"`
	PageNum   int       `json:"page_num"`
	Title     *string   `json:"title"`
	Content   string    `json:"content"`
	Image     *string   `json:"image"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Story: GET /api/blog/stories/{slug} -> {message, data, pages}
func (h KontenAPIController) Story(c *web.Context) error {
	s, pages, err := konten.StoryBySlug(c.Context(), h.App.DB, c.Param("slug"))
	if errors.Is(err, konten.ErrTidakAda) {
		return knGagal(c, 404, "Story tidak ditemukan")
	}
	if err != nil {
		return knGagal(c, 500, "Gagal memuat story")
	}
	if baru, err := konten.CatatView(c.Context(), h.App.DB, konten.Target{StoryID: &s.ID}, knIP(c),
		c.Header("User-Agent"), c.Header("Referer")); err == nil && baru {
		s.ViewCount++
	}
	out := make([]knHalamanJSON, 0, len(pages))
	for _, p := range pages {
		out = append(out, knHalamanJSON{ID: p.ID, StoryID: p.StoryID, PageNum: p.PageNum, Title: p.Title,
			Content: p.Content, Image: p.Image, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt})
	}
	return c.JSON(200, web.Map{"message": "Berhasil", "data": s, "pages": out})
}

// Comments: GET /api/blog/comments?article_id=|story_id=|story_page_id=
// Hanya komentar yang disetujui. Email komentator tidak pernah dikirim
// (kunci "email" tetap ada, nilainya null) supaya tidak bocor ke publik.
func (h KontenAPIController) Comments(c *web.Context) error {
	f := konten.KomentarFilter{ArticleID: knIDQuery(c, "article_id"), StoryID: knIDQuery(c, "story_id"), StoryPageID: knIDQuery(c, "story_page_id")}
	rows, err := konten.KomentarDisetujui(c.Context(), h.App.DB, f)
	if err != nil {
		return knGagal(c, 500, "Gagal memuat komentar")
	}
	for i := range rows {
		rows[i].Email = nil
	}
	return c.JSON(200, web.Map{"message": "Berhasil", "data": rows})
}

type knBodyKomentar struct {
	UserName    any `json:"user_name" form:"user_name"`
	Email       any `json:"email" form:"email"`
	Content     any `json:"content" form:"content"`
	ArticleID   any `json:"article_id" form:"article_id"`
	StoryID     any `json:"story_id" form:"story_id"`
	StoryPageID any `json:"story_page_id" form:"story_page_id"`
	Website     any `json:"website" form:"website"`
}

func knTeks(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return ""
}

// StoreComment: POST /api/blog/comments
func (h KontenAPIController) StoreComment(c *web.Context) error {
	var b knBodyKomentar
	if err := c.Bind(&b); err != nil {
		return knGagal(c, 400, "Data JSON tidak valid")
	}
	t := konten.Target{ArticleID: knID(b.ArticleID), StoryID: knID(b.StoryID), StoryPageID: knID(b.StoryPageID)}
	if t.ArticleID != nil {
		t.StoryID, t.StoryPageID = nil, nil
	}
	hasil, err := konten.KirimKomentar(c.Context(), h.App.DB, konten.KomentarBaru{Target: t,
		UserName: knTeks(b.UserName), Email: knTeks(b.Email), Content: knTeks(b.Content), Website: knTeks(b.Website)})
	switch {
	case errors.Is(err, konten.ErrTidakAda):
		return knGagal(c, 404, "Artikel atau story tidak ditemukan")
	case errors.Is(err, konten.ErrKomentarSama):
		return knGagal(c, 409, "Komentar yang sama sudah dikirim")
	case err != nil && (errors.Is(err, konten.ErrNamaKosong) || errors.Is(err, konten.ErrIsiKosong) ||
		errors.Is(err, konten.ErrTargetKosong) || errors.Is(err, konten.ErrTerlaluPanjang) || errors.Is(err, konten.ErrEmail)):
		return knGagal(c, 400, err.Error())
	case err != nil:
		return knGagal(c, 500, "Gagal menyimpan komentar")
	}
	if !hasil.Disimpan {
		return c.JSON(201, web.Map{"message": "Komentar berhasil dikirim", "data": nil})
	}
	k := hasil.Komentar
	k.Email = nil
	pesan := "Komentar berhasil dikirim"
	if hasil.Moderasi {
		pesan = "Komentar berhasil dikirim dan menunggu moderasi"
	}
	return c.JSON(201, web.Map{"message": pesan, "data": k})
}

// Ratings: GET /api/blog/ratings?article_id=|story_id= -> {avg, count}
func (h KontenAPIController) Ratings(c *web.Context) error {
	t := konten.Target{ArticleID: knIDQuery(c, "article_id")}
	if t.ArticleID == nil {
		t.StoryID = knIDQuery(c, "story_id")
	}
	if t.ArticleID == nil && t.StoryID == nil {
		return knGagal(c, 400, "article_id atau story_id wajib diisi")
	}
	r, err := konten.RingkasanRating(c.Context(), h.App.DB, t)
	if err != nil {
		return knGagal(c, 500, "Gagal memuat rating")
	}
	return c.JSON(200, web.Map{"message": "Berhasil", "data": r})
}

type knBodyRating struct {
	ArticleID any `json:"article_id" form:"article_id"`
	StoryID   any `json:"story_id" form:"story_id"`
	Rating    any `json:"rating" form:"rating"`
}

// StoreRating: POST /api/blog/ratings {article_id|story_id, rating 1-5}.
// Satu IP satu rating per konten; kiriman berikutnya mengganti yang lama.
func (h KontenAPIController) StoreRating(c *web.Context) error {
	var b knBodyRating
	if err := c.Bind(&b); err != nil {
		return knGagal(c, 400, "Data JSON tidak valid")
	}
	t := konten.Target{ArticleID: knID(b.ArticleID)}
	if t.ArticleID == nil {
		t.StoryID = knID(b.StoryID)
	}
	if t.ArticleID == nil && t.StoryID == nil {
		return knGagal(c, 400, "article_id atau story_id wajib diisi")
	}
	nilai, err := strconv.ParseFloat(knTeks(b.Rating), 64)
	if err != nil || nilai < 1 || nilai > 5 {
		return knGagal(c, 400, "rating harus angka 1-5")
	}
	if !h.terbit(c, t) {
		return knGagal(c, 404, "Artikel atau story tidak ditemukan")
	}
	bulat := int(nilai + 0.5)
	if err := konten.SimpanRating(c.Context(), h.App.DB, t, knIP(c), bulat); err != nil {
		return knGagal(c, 500, "Gagal menyimpan rating")
	}
	return c.JSON(201, web.Map{"message": "Rating tersimpan", "data": web.Map{"rating": nilai}})
}

// StoreView: POST /api/blog/views {article_id|story_id}. Mencatat pembaca;
// IP yang sama dalam 24 jam tidak dihitung lagi.
func (h KontenAPIController) StoreView(c *web.Context) error {
	var b knBodyRating
	if err := c.Bind(&b); err != nil {
		return knGagal(c, 400, "Data JSON tidak valid")
	}
	t := konten.Target{ArticleID: knID(b.ArticleID)}
	if t.ArticleID == nil {
		t.StoryID = knID(b.StoryID)
	}
	if t.ArticleID == nil && t.StoryID == nil {
		return knGagal(c, 400, "article_id atau story_id wajib diisi")
	}
	if !h.terbit(c, t) {
		return knGagal(c, 404, "Artikel atau story tidak ditemukan")
	}
	if _, err := konten.CatatView(c.Context(), h.App.DB, t, knIP(c), c.Header("User-Agent"), c.Header("Referer")); err != nil {
		return knGagal(c, 500, "Gagal menyimpan view")
	}
	return c.JSON(201, web.Map{"message": "Berhasil"})
}

// terbit memastikan target artikel/story ada dan terbit.
func (h KontenAPIController) terbit(c *web.Context, t konten.Target) bool {
	if t.ArticleID != nil {
		ok, err := database.For[models.BlogArticle](h.App.DB).Where("id", *t.ArticleID).Where("status", konten.StatusTerbit).Exists(c.Context())
		return err == nil && ok
	}
	ok, err := database.For[models.BlogStory](h.App.DB).Where("id", *t.StoryID).Where("status", konten.StatusTerbit).Exists(c.Context())
	return err == nil && ok
}

// FAQ: GET /api/faq -> {code: 200, data: [...]}
func (h KontenAPIController) FAQ(c *web.Context) error {
	rows, err := database.For[models.Faq](h.App.DB).OrderBy("order").OrderBy("id").Get(c.Context())
	if err != nil {
		return c.JSON(500, web.Map{"code": 500, "message": "Gagal mengambil data FAQ"})
	}
	if rows == nil {
		rows = []models.Faq{}
	}
	return c.JSON(200, web.Map{"code": 200, "data": rows})
}

// Banners: GET /api/banners -> banner aktif, urut order lalu id terbaru.
func (h KontenAPIController) Banners(c *web.Context) error {
	rows, err := konten.BannerAktif(c.Context(), h.App.DB)
	if err != nil {
		return c.JSON(500, web.Map{"message": "Gagal mengambil data"})
	}
	return c.JSON(200, web.Map{"message": "Berhasil", "data": rows})
}

// Profil: GET /api/profil-aplikasi -> profil toko TANPA saldo dan saldo_vip
// (Next mengirim semua kolom, termasuk saldo provider, ke publik).
func (h KontenAPIController) Profil(c *web.Context) error {
	p, err := database.For[models.ProfilAplikasi](h.App.DB).OrderBy("id").First(c.Context())
	if err != nil {
		return c.JSON(404, web.Map{"code": 404, "message": "Data tidak ditemukan!"})
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return err
	}
	delete(data, "saldo")
	delete(data, "saldo_vip")
	delete(data, "saldo_aidipay")
	delete(data, "batas_harga_modal")
	return c.JSON(200, web.Map{"code": 200, "data": data})
}
