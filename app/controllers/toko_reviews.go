package controllers

import (
	"context"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/view"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Ulasan layanan: hanya pembeli dengan pesanan sukses, satu ulasan per
// pesanan. Admin bisa menyembunyikan (Admin > Ulasan), tidak bisa membuat.

const reviewMax = 500

// ReviewForm adalah bagian ulasan di halaman detail pesanan.
type ReviewForm struct {
	Show  bool // tampilkan form
	Done  *models.ServiceReview
	Stars []int
}

// ReviewList adalah ringkasan ulasan di halaman layanan.
type ReviewList struct {
	Average string
	Count   int64
	Items   []ReviewItem
}

// ReviewItem adalah satu ulasan yang tampil.
type ReviewItem struct {
	Name, Comment, Date, Stars string
}

var reviewStars = []int{5, 4, 3, 2, 1}

// buyer memberi tahu apakah pengunjung adalah pembeli pesanan ini. Berbeda
// dengan owns, admin tidak dihitung, jadi admin tidak bisa mengulas pesanan
// orang lain.
func buyer(c *web.Context, t models.Transaction) bool {
	if t.UserID != nil {
		u := currentUser(c)
		return u != nil && u.ID == *t.UserID
	}
	return slices.Contains(sessionOrderList(c), t.OrderID)
}

// reviewable: pesanan pembeli sendiri, lunas dan produknya sudah terkirim.
// Transaksi buatan admin (top up cash) tidak bisa diulas.
func reviewable(c *web.Context, t models.Transaction) bool {
	paid := t.PaymentStatus == "settlement" || t.PaymentStatus == "capture"
	sent := t.DigiflazzStatus == "success" || t.DigiflazzStatus == "Sukses"
	return paid && sent && !t.IsAdmin && buyer(c, t)
}

// reviewService mencari layanan pesanan lewat slug produknya (0 bila sudah
// tidak ada). serviceForTx tidak dipakai karena mendahulukan kategori, yang
// bisa memuat banyak layanan.
func reviewService(ctx context.Context, t models.Transaction) (int64, error) {
	if t.ProductID == nil {
		return 0, nil
	}
	p, err := database.For[models.Product](database.Default()).WithTrashed().Find(ctx, *t.ProductID)
	if err != nil {
		return 0, notFoundOK(err)
	}
	s, err := database.For[models.Service](database.Default()).Where("slug", p.Slug).First(ctx)
	return s.ID, notFoundOK(err)
}

func reviewForm(c *web.Context, t models.Transaction) ReviewForm {
	if !reviewable(c, t) {
		return ReviewForm{}
	}
	r, err := database.For[models.ServiceReview](database.Default()).Where("transaction_id", t.ID).First(c.Context())
	if err == nil {
		return ReviewForm{Done: &r}
	}
	if !database.IsNotFound(err) {
		return ReviewForm{}
	}
	if id, err := reviewService(c.Context(), t); err != nil || id == 0 {
		return ReviewForm{}
	}
	return ReviewForm{Show: true, Stars: reviewStars}
}

func notFoundOK(err error) error {
	if database.IsNotFound(err) {
		return nil
	}
	return err
}

// maskName menyamarkan nama: "Budi Santoso" menjadi "Bu***".
func maskName(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) == 0 {
		return "Pembeli"
	}
	return string(r[:min(2, len(r))]) + "***"
}

// Review: POST /history/{orderid}/review.
func (h TokoPages) Review(c *web.Context) error {
	orderID := c.Param("orderid")
	back := "/history/" + url.PathEscape(orderID)
	no := func(msg string) error {
		c.Session().Flash("error", msg)
		return c.Redirect(back)
	}
	t, err := h.Svc.LoadOrder(c.Context(), orderID)
	if database.IsNotFound(err) || (err == nil && !reviewable(c, t)) {
		return no("Ulasan hanya untuk pesanan kamu yang sudah berhasil")
	}
	if err != nil {
		return err
	}
	rating, err := strconv.Atoi(c.Form("rating"))
	if err != nil || rating < 1 || rating > 5 {
		return no("Pilih jumlah bintang")
	}
	comment := strings.TrimSpace(c.Form("comment"))
	if utf8.RuneCountInString(comment) > reviewMax {
		return no("Ulasan paling panjang 500 huruf")
	}
	serviceID, err := reviewService(c.Context(), t)
	if err != nil {
		return err
	}
	if serviceID == 0 {
		return no("Layanan pesanan ini sudah tidak ada")
	}
	reviews := database.For[models.ServiceReview](database.Default())
	done, err := reviews.Where("transaction_id", t.ID).Exists(c.Context())
	if err != nil {
		return err
	}
	if done {
		return no("Pesanan ini sudah diulas")
	}
	r := models.ServiceReview{ServiceID: serviceID, TransactionID: t.ID, Name: maskName(deref(t.CustomerName)), Rating: rating, Comment: comment}
	// Index unik transaction_id menolak kiriman ganda yang datang bersamaan.
	if err := reviews.Create(c.Context(), &r); err != nil {
		return err
	}
	c.Session().Flash("status", "Terima kasih, ulasan kamu tersimpan")
	return c.Redirect(back)
}

// serviceReviews merangkum ulasan yang tampil: rata-rata, jumlah dan yang
// terbaru.
func serviceReviews(ctx context.Context, serviceID int64) (ReviewList, error) {
	var out ReviewList
	// Ulasan layanan yang digabung ke sini ikut tampil.
	ids, err := toko.MergedIDs(ctx, database.Default(), serviceID)
	if err != nil {
		return out, err
	}
	q := func() *database.Query[models.ServiceReview] {
		return database.For[models.ServiceReview](database.Default()).WhereIn("service_id", ids...).Where("is_hidden", false)
	}
	count, err := q().Count(ctx)
	if err != nil || count == 0 {
		return out, err
	}
	sum, err := q().Sum(ctx, "rating")
	if err != nil {
		return out, err
	}
	rows, err := q().OrderBy("-id").Limit(10).Get(ctx)
	if err != nil {
		return out, err
	}
	out.Count = count
	out.Average = strings.Replace(strconv.FormatFloat(math.Round(float64(sum)/float64(count)*10)/10, 'f', 1, 64), ".", ",", 1)
	for _, r := range rows {
		n := min(max(r.Rating, 1), 5)
		out.Items = append(out.Items, ReviewItem{Name: r.Name, Comment: r.Comment,
			Date: view.Date(r.CreatedAt.In(toko.Jakarta), "id", false), Stars: strings.Repeat("★", n) + strings.Repeat("☆", 5-n)})
	}
	return out, nil
}
