package konten

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// Status artikel dan story yang tampil untuk publik.
const StatusTerbit = "published"

// Kolom yang dibaca untuk daftar (tanpa isi artikel supaya ringan).
var (
	kolomDaftarArtikel = []string{"id", "title", "slug", "excerpt", "cover_image", "category_id",
		"author_name", "status", "is_featured", "view_count", "published_at", "created_at", "updated_at"}
	kolomDaftarStory = []string{"id", "title", "slug", "description", "cover_image", "category_id",
		"author_name", "status", "view_count", "total_pages", "avg_rating", "rating_count",
		"published_at", "created_at", "updated_at"}
)

// Filter adalah parameter daftar artikel/story (sama dengan query Next:
// page, limit, search, category).
type Filter struct {
	Page     int
	Limit    int
	Search   string
	Category string // slug kategori
}

// Rapikan menormalkan nilai seperti Next: page minimal 1, limit 1..50
// (bawaan 12).
func (f Filter) Rapikan() Filter {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.Limit < 1 {
		f.Limit = 12
	}
	if f.Limit > 50 {
		f.Limit = 50
	}
	f.Search = strings.TrimSpace(f.Search)
	if len([]rune(f.Search)) > 100 {
		f.Search = string([]rune(f.Search)[:100])
	}
	f.Category = strings.TrimSpace(f.Category)
	return f
}

// ArtikelItem adalah satu baris daftar artikel, bentuk JSON-nya sama dengan
// GET /api/blog/articles di Next.
type ArtikelItem struct {
	ID           int64      `json:"id"`
	Title        string     `json:"title"`
	Slug         string     `json:"slug"`
	Excerpt      *string    `json:"excerpt"`
	CoverImage   *string    `json:"cover_image"`
	CategoryID   int64      `json:"category_id"`
	AuthorName   string     `json:"author_name"`
	Status       string     `json:"status"`
	IsFeatured   bool       `json:"is_featured"`
	ViewCount    int64      `json:"view_count"`
	PublishedAt  *time.Time `json:"published_at"`
	CreatedAt    time.Time  `json:"created_at"`
	CategoryName *string    `json:"category_name"`
	CategorySlug *string    `json:"category_slug"`
	UpdatedAt    time.Time  `json:"-"`
}

// StoryItem adalah satu baris daftar story (GET /api/blog/stories).
type StoryItem struct {
	ID           int64      `json:"id"`
	Title        string     `json:"title"`
	Slug         string     `json:"slug"`
	Description  *string    `json:"description"`
	CoverImage   *string    `json:"cover_image"`
	CategoryID   int64      `json:"category_id"`
	AuthorName   string     `json:"author_name"`
	Status       string     `json:"status"`
	ViewCount    int64      `json:"view_count"`
	TotalPages   int        `json:"total_pages"`
	AvgRating    float64    `json:"avg_rating"`
	RatingCount  int        `json:"rating_count"`
	PublishedAt  *time.Time `json:"published_at"`
	CreatedAt    time.Time  `json:"created_at"`
	CategoryName *string    `json:"category_name"`
	CategorySlug *string    `json:"category_slug"`
	UpdatedAt    time.Time  `json:"-"`
}

// Hasil adalah satu halaman daftar beserta angka paginasi.
type Hasil[T any] struct {
	Items     []T
	Page      int
	Limit     int
	Total     int64
	TotalPage int
}

// Kategoris membaca kategori aktif, diurutkan seperti Next ("order", id).
// tipe kosong berarti semua; denganBoth juga menyertakan kategori bertipe
// "both" (dipakai halaman, supaya kategori campuran ikut muncul).
func Kategoris(ctx context.Context, db *database.DB, tipe string, denganBoth bool) ([]models.BlogCategory, error) {
	q := database.For[models.BlogCategory](db).Where("is_active", true)
	switch {
	case tipe != "" && denganBoth:
		q = q.WhereIn("type", tipe, "both")
	case tipe != "":
		q = q.Where("type", tipe)
	}
	return q.OrderBy("order").OrderBy("id").Get(ctx)
}

// petaKategori memuat semua kategori (termasuk yang terhapus, sama seperti
// LEFT JOIN di Next) untuk mengisi nama dan slug kategori.
func petaKategori(ctx context.Context, db *database.DB) (map[int64]models.BlogCategory, error) {
	rows, err := database.For[models.BlogCategory](db).WithTrashed().Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]models.BlogCategory, len(rows))
	for _, r := range rows {
		out[r.ID] = r
	}
	return out, nil
}

// kategoriID mencari id kategori dari slug. ok=false jika slug tidak ada.
func kategoriID(ctx context.Context, db *database.DB, slug string) (int64, bool, error) {
	k, err := database.For[models.BlogCategory](db).WithTrashed().Where("slug", slug).First(ctx)
	if database.IsNotFound(err) {
		return 0, false, nil
	}
	return k.ID, err == nil, err
}

func namaKategori(peta map[int64]models.BlogCategory, id int64) (*string, *string) {
	k, ok := peta[id]
	if !ok {
		return nil, nil
	}
	name, slug := k.Name, k.Slug
	return &name, &slug
}

// DaftarArtikel membaca artikel terbit untuk halaman /blog dan API.
func DaftarArtikel(ctx context.Context, db *database.DB, f Filter) (Hasil[ArtikelItem], error) {
	f = f.Rapikan()
	out := Hasil[ArtikelItem]{Page: f.Page, Limit: f.Limit, TotalPage: 1, Items: []ArtikelItem{}}
	q := database.For[models.BlogArticle](db).Select(kolomDaftarArtikel...).
		Where("status", StatusTerbit).WhereNotNull("published_at")
	if f.Category != "" {
		id, ok, err := kategoriID(ctx, db, f.Category)
		if err != nil || !ok {
			return out, err
		}
		q = q.Where("category_id", id)
	}
	if f.Search != "" {
		q = q.WhereContains(f.Search, "title", "excerpt", "content")
	}
	page, err := q.OrderBy("-published_at").OrderBy("-id").Paginate(ctx, f.Page, f.Limit)
	if err != nil {
		return out, err
	}
	peta, err := petaKategori(ctx, db)
	if err != nil {
		return out, err
	}
	for _, a := range page.Items {
		it := ArtikelItem{ID: a.ID, Title: a.Title, Slug: a.Slug, Excerpt: a.Excerpt, CoverImage: a.CoverImage,
			CategoryID: a.CategoryID, AuthorName: a.AuthorName, Status: a.Status, IsFeatured: a.IsFeatured,
			ViewCount: a.ViewCount, PublishedAt: a.PublishedAt, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt}
		it.CategoryName, it.CategorySlug = namaKategori(peta, a.CategoryID)
		out.Items = append(out.Items, it)
	}
	out.Total = page.Total
	out.TotalPage = totalHalaman(page.Total, f.Limit)
	return out, nil
}

// DaftarStory membaca story terbit untuk /blog/story dan API.
func DaftarStory(ctx context.Context, db *database.DB, f Filter) (Hasil[StoryItem], error) {
	f = f.Rapikan()
	out := Hasil[StoryItem]{Page: f.Page, Limit: f.Limit, TotalPage: 1, Items: []StoryItem{}}
	q := database.For[models.BlogStory](db).Select(kolomDaftarStory...).
		Where("status", StatusTerbit).WhereNotNull("published_at")
	if f.Category != "" {
		id, ok, err := kategoriID(ctx, db, f.Category)
		if err != nil || !ok {
			return out, err
		}
		q = q.Where("category_id", id)
	}
	if f.Search != "" {
		q = q.WhereContains(f.Search, "title", "description")
	}
	page, err := q.OrderBy("-published_at").OrderBy("-id").Paginate(ctx, f.Page, f.Limit)
	if err != nil {
		return out, err
	}
	peta, err := petaKategori(ctx, db)
	if err != nil {
		return out, err
	}
	for _, s := range page.Items {
		it := StoryItem{ID: s.ID, Title: s.Title, Slug: s.Slug, Description: s.Description, CoverImage: s.CoverImage,
			CategoryID: s.CategoryID, AuthorName: s.AuthorName, Status: s.Status, ViewCount: s.ViewCount,
			TotalPages: s.TotalPages, AvgRating: s.AvgRating, RatingCount: s.RatingCount,
			PublishedAt: s.PublishedAt, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt}
		it.CategoryName, it.CategorySlug = namaKategori(peta, s.CategoryID)
		out.Items = append(out.Items, it)
	}
	out.Total = page.Total
	out.TotalPage = totalHalaman(page.Total, f.Limit)
	return out, nil
}

func totalHalaman(total int64, limit int) int {
	return max(1, int(math.Ceil(float64(total)/float64(limit))))
}

// ArtikelDetail adalah artikel lengkap dengan nama dan slug kategori, bentuk
// JSON-nya sama dengan GET /api/blog/articles/[slug] (a.* + kategori).
type ArtikelDetail struct {
	models.BlogArticle
	CategoryName *string `json:"category_name"`
	CategorySlug *string `json:"category_slug"`
}

// StoryDetail adalah story lengkap dengan nama dan slug kategori.
type StoryDetail struct {
	models.BlogStory
	CategoryName *string `json:"category_name"`
	CategorySlug *string `json:"category_slug"`
}

// ErrTidakAda dipakai saat artikel/story tidak ada atau belum terbit.
var ErrTidakAda = errors.New("konten tidak ditemukan")

// ArtikelBySlug membaca artikel terbit (seperti Next: status published).
func ArtikelBySlug(ctx context.Context, db *database.DB, slug string) (ArtikelDetail, error) {
	a, err := database.For[models.BlogArticle](db).Where("slug", slug).Where("status", StatusTerbit).First(ctx)
	if database.IsNotFound(err) {
		return ArtikelDetail{}, ErrTidakAda
	}
	if err != nil {
		return ArtikelDetail{}, err
	}
	d := ArtikelDetail{BlogArticle: a}
	k, err := database.For[models.BlogCategory](db).WithTrashed().Find(ctx, a.CategoryID)
	if err == nil {
		d.CategoryName, d.CategorySlug = &k.Name, &k.Slug
	} else if !database.IsNotFound(err) {
		return d, err
	}
	return d, nil
}

// StoryBySlug membaca story terbit beserta halamannya (urut page_num).
func StoryBySlug(ctx context.Context, db *database.DB, slug string) (StoryDetail, []models.BlogStoryPage, error) {
	s, err := database.For[models.BlogStory](db).Where("slug", slug).Where("status", StatusTerbit).First(ctx)
	if database.IsNotFound(err) {
		return StoryDetail{}, nil, ErrTidakAda
	}
	if err != nil {
		return StoryDetail{}, nil, err
	}
	d := StoryDetail{BlogStory: s}
	k, err := database.For[models.BlogCategory](db).WithTrashed().Find(ctx, s.CategoryID)
	if err == nil {
		d.CategoryName, d.CategorySlug = &k.Name, &k.Slug
	} else if !database.IsNotFound(err) {
		return d, nil, err
	}
	pages, err := database.For[models.BlogStoryPage](db).Where("story_id", s.ID).
		OrderBy("page_num").OrderBy("id").Get(ctx)
	if pages == nil {
		pages = []models.BlogStoryPage{}
	}
	return d, pages, err
}

// ---- View ----

// reBot mengenali crawler dan pratinjau link supaya tidak dihitung pembaca.
var reBot = regexp.MustCompile(`(?i)bot|crawl|spider|slurp|preview|facebookexternalhit|whatsapp|telegram|curl|wget|python-requests|go-http-client|headless|lighthouse`)

// JedaView adalah rentang waktu satu IP dihitung satu kali.
const JedaView = 24 * time.Hour

// Target menunjuk artikel atau story (salah satu).
type Target struct {
	ArticleID   *int64
	StoryID     *int64
	StoryPageID *int64
}

func (t Target) kosong() bool { return t.ArticleID == nil && t.StoryID == nil }

// CatatView mencatat satu pembaca di blog_views dan menambah view_count.
// Satu IP hanya dihitung sekali per artikel/story dalam JedaView, dan
// crawler tidak dihitung, jadi angka pembaca tidak dobel saat halaman
// dimuat ulang atau API view dipanggil lagi. baru=true jika dihitung.
func CatatView(ctx context.Context, db *database.DB, t Target, ip, userAgent, referer string) (bool, error) {
	if t.kosong() || ip == "" || reBot.MatchString(userAgent) {
		return false, nil
	}
	q := database.For[models.BlogView](db).Where("ip_address", ip).Where("created_at", ">=", time.Now().Add(-JedaView))
	if t.ArticleID != nil {
		q = q.Where("article_id", *t.ArticleID)
	} else {
		q = q.Where("story_id", *t.StoryID)
	}
	if ada, err := q.Exists(ctx); err != nil || ada {
		return false, err
	}
	v := models.BlogView{ArticleID: t.ArticleID, StoryID: t.StoryID, IPAddress: potong(ip, 100),
		UserAgent: opsional(potong(userAgent, 255)), Referer: opsional(potong(referer, 255)), CreatedAt: time.Now().UTC()}
	if t.ArticleID != nil {
		v.StoryID = nil
	}
	if err := database.For[models.BlogView](db).Create(ctx, &v); err != nil {
		return false, err
	}
	perintah, id := "UPDATE blog_articles SET view_count = COALESCE(view_count, 0) + 1 WHERE id = ?", t.ArticleID
	if t.ArticleID == nil {
		perintah, id = "UPDATE blog_stories SET view_count = COALESCE(view_count, 0) + 1 WHERE id = ?", t.StoryID
	}
	_, err := db.Exec(ctx, SQL(db, perintah), *id)
	return err == nil, err
}

// ---- Rating ----

// Rating adalah ringkasan rating (bentuk data GET /api/blog/ratings).
type Rating struct {
	Avg   float64 `json:"avg"`
	Count int64   `json:"count"`
}

// RingkasanRating menghitung rata-rata dan jumlah rating.
func RingkasanRating(ctx context.Context, db *database.DB, t Target) (Rating, error) {
	q := "SELECT COALESCE(AVG(rating), 0), COUNT(*) FROM blog_ratings WHERE article_id = ? AND deleted_at IS NULL"
	if t.ArticleID == nil {
		q = "SELECT COALESCE(AVG(rating), 0), COUNT(*) FROM blog_ratings WHERE story_id = ? AND deleted_at IS NULL"
	}
	_, id := kolomTarget(t)
	var r Rating
	var avg float64
	rows, err := db.Query(ctx, SQL(db, q), id)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	if rows.Next() {
		if err := rows.Scan(&avg, &r.Count); err != nil {
			return r, err
		}
	}
	r.Avg = math.Round(avg*100) / 100
	return r, rows.Err()
}

// RatingIP mengembalikan rating yang sudah diberikan IP ini (0 jika belum).
func RatingIP(ctx context.Context, db *database.DB, t Target, ip string) int {
	kolom, id := kolomTarget(t)
	r, err := database.For[models.BlogRating](db).Where(kolom, id).Where("ip_address", ip).First(ctx)
	if err != nil {
		return 0
	}
	return r.Rating
}

// SimpanRating menyimpan rating 1-5. Satu IP satu rating per konten seperti
// Next: rating berikutnya dari IP yang sama mengganti yang lama. Untuk
// story, avg_rating dan rating_count di blog_stories ikut diperbarui.
func SimpanRating(ctx context.Context, db *database.DB, t Target, ip string, nilai int) error {
	if t.kosong() || nilai < 1 || nilai > 5 {
		return errors.New("rating harus angka 1-5")
	}
	kolom, id := kolomTarget(t)
	q := database.For[models.BlogRating](db)
	lama, err := q.Where(kolom, id).Where("ip_address", ip).First(ctx)
	switch {
	case err == nil:
		_, err = q.Where("id", lama.ID).Update(ctx, map[string]any{"rating": nilai})
	case database.IsNotFound(err):
		r := models.BlogRating{IPAddress: potong(ip, 100), Rating: nilai, CreatedAt: time.Now().UTC()}
		if t.ArticleID != nil {
			r.ArticleID = t.ArticleID
		} else {
			r.StoryID = t.StoryID
		}
		err = q.Create(ctx, &r)
	}
	if err != nil {
		return err
	}
	if t.ArticleID == nil {
		sum, err := RingkasanRating(ctx, db, t)
		if err != nil {
			return err
		}
		_, err = database.For[models.BlogStory](db).Where("id", *t.StoryID).
			Update(ctx, map[string]any{"avg_rating": sum.Avg, "rating_count": sum.Count})
		return err
	}
	return nil
}

func kolomTarget(t Target) (string, int64) {
	if t.ArticleID != nil {
		return "article_id", *t.ArticleID
	}
	if t.StoryID != nil {
		return "story_id", *t.StoryID
	}
	return "article_id", 0
}

// ---- Komentar ----

// KomentarFilter memilih komentar: halaman story, story, atau artikel
// (prioritas sama dengan Next). TanpaHalaman ikut menampilkan komentar story
// yang tidak terikat halaman (dipakai halaman 1 story).
type KomentarFilter struct {
	ArticleID    *int64
	StoryID      *int64
	StoryPageID  *int64
	TanpaHalaman bool
}

// MaksKomentar membatasi jumlah komentar yang dibaca sekaligus.
const MaksKomentar = 500

// KomentarDisetujui membaca komentar yang disetujui, urut paling lama dulu.
func KomentarDisetujui(ctx context.Context, db *database.DB, f KomentarFilter) ([]models.BlogComment, error) {
	q := database.For[models.BlogComment](db).Where("is_approved", true)
	switch {
	case f.StoryPageID != nil && f.TanpaHalaman && f.StoryID != nil:
		q = q.Where("story_id", *f.StoryID).
			WhereRaw("story_page_id = ? OR story_page_id IS NULL", *f.StoryPageID)
	case f.StoryPageID != nil:
		q = q.Where("story_page_id", *f.StoryPageID)
	case f.StoryID != nil:
		q = q.Where("story_id", *f.StoryID)
	case f.ArticleID != nil:
		q = q.Where("article_id", *f.ArticleID)
	}
	rows, err := q.OrderBy("created_at").OrderBy("id").Limit(MaksKomentar).Get(ctx)
	if rows == nil {
		rows = []models.BlogComment{}
	}
	return rows, err
}

// KomentarBaru adalah isian komentar dari pengunjung.
type KomentarBaru struct {
	Target
	UserName string
	Email    string
	Content  string
	Website  string // honeypot: diisi bot, kosong untuk manusia
}

// Kesalahan input komentar (ditampilkan ke pengunjung).
var (
	ErrNamaKosong     = errors.New("user_name wajib diisi")
	ErrIsiKosong      = errors.New("content wajib diisi")
	ErrTargetKosong   = errors.New("article_id atau story_id wajib diisi")
	ErrTerlaluPanjang = errors.New("komentar terlalu panjang (maksimal 2000 karakter)")
	ErrKomentarSama   = errors.New("komentar yang sama sudah dikirim")
	ErrEmail          = errors.New("email tidak valid")
)

// Batas isian komentar.
const (
	MaksNama     = 100
	MaksIsi      = 2000
	MaksLinkAman = 2
)

var reEmail = regexp.MustCompile(`^[^\s@<>]+@[^\s@<>]+\.[^\s@<>]+$`)
var reLink = regexp.MustCompile(`(?i)https?://|www\.`)

// HasilKomentar memberi tahu apa yang terjadi pada komentar.
type HasilKomentar struct {
	Komentar models.BlogComment
	Disimpan bool // false jika dibuang diam-diam (honeypot)
	Moderasi bool // true jika menunggu persetujuan admin
}

// KirimKomentar memeriksa dan menyimpan komentar. Seperti Next, komentar
// biasa langsung tampil (is_approved = 1). Anti spam sederhana: honeypot,
// batas panjang, komentar dengan banyak link menunggu moderasi, dan isi
// yang sama untuk konten yang sama ditolak selama 1 jam. Batas kiriman per
// IP dipasang di rute (rate limit).
func KirimKomentar(ctx context.Context, db *database.DB, in KomentarBaru) (HasilKomentar, error) {
	nama := strings.TrimSpace(in.UserName)
	isi := strings.TrimSpace(strings.ReplaceAll(in.Content, "\r\n", "\n"))
	email := strings.TrimSpace(in.Email)
	switch {
	case nama == "":
		return HasilKomentar{}, ErrNamaKosong
	case isi == "":
		return HasilKomentar{}, ErrIsiKosong
	case in.Target.kosong():
		return HasilKomentar{}, ErrTargetKosong
	case len([]rune(isi)) > MaksIsi:
		return HasilKomentar{}, ErrTerlaluPanjang
	case email != "" && (len(email) > 191 || !reEmail.MatchString(email)):
		return HasilKomentar{}, ErrEmail
	}
	nama = potong(nama, MaksNama)
	if strings.TrimSpace(in.Website) != "" {
		return HasilKomentar{}, nil // bot: pura-pura berhasil
	}
	if err := cekTarget(ctx, db, in.Target); err != nil {
		return HasilKomentar{}, err
	}
	kolom, id := kolomTarget(in.Target)
	sama, err := database.For[models.BlogComment](db).Where(kolom, id).Where("content", isi).
		Where("created_at", ">=", time.Now().Add(-time.Hour)).Exists(ctx)
	if err != nil {
		return HasilKomentar{}, err
	}
	if sama {
		return HasilKomentar{}, ErrKomentarSama
	}
	k := models.BlogComment{ArticleID: in.ArticleID, StoryID: in.StoryID, StoryPageID: in.StoryPageID,
		UserName: nama, Email: opsional(email), Content: isi,
		IsApproved: len(reLink.FindAllStringIndex(isi+" "+nama, -1)) <= MaksLinkAman}
	if err := database.For[models.BlogComment](db).Create(ctx, &k); err != nil {
		return HasilKomentar{}, err
	}
	return HasilKomentar{Komentar: k, Disimpan: true, Moderasi: !k.IsApproved}, nil
}

// cekTarget memastikan artikel/story ada dan terbit, dan halaman story
// milik story itu, supaya komentar tidak bisa ditempel ke konten sembarang.
func cekTarget(ctx context.Context, db *database.DB, t Target) error {
	if t.ArticleID != nil {
		ok, err := database.For[models.BlogArticle](db).Where("id", *t.ArticleID).Where("status", StatusTerbit).Exists(ctx)
		if err == nil && !ok {
			err = ErrTidakAda
		}
		return err
	}
	ok, err := database.For[models.BlogStory](db).Where("id", *t.StoryID).Where("status", StatusTerbit).Exists(ctx)
	if err == nil && !ok {
		return ErrTidakAda
	}
	if err != nil || t.StoryPageID == nil {
		return err
	}
	ok, err = database.For[models.BlogStoryPage](db).Where("id", *t.StoryPageID).Where("story_id", *t.StoryID).Exists(ctx)
	if err == nil && !ok {
		return ErrTidakAda
	}
	return err
}

// ---- Bantuan ----

// SQL mengganti tanda ? dengan placeholder database (PostgreSQL memakai $1).
// Hanya untuk teks SQL tetap di kode, bukan dari input pengguna.
func SQL(db *database.DB, q string) string {
	if db.Dialect.Placeholder(1) == "?" {
		return q
	}
	var b strings.Builder
	n := 0
	for _, r := range q {
		if r == '?' {
			n++
			b.WriteString(db.Dialect.Placeholder(n))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func potong(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func opsional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
