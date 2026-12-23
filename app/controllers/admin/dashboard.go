package admin

import (
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Dasbor admin (app/admin/dashboard, app/api/admin/dashboard).

// paidStatuses: Next menghitung payment_status 'success' saja, padahal
// pembayaran lunas tersimpan 'settlement', sehingga angkanya selalu 0.
// Di sini keduanya dihitung.
var paidStatuses = []any{"settlement", "success"}

// Stats adalah angka dasbor (bentuk JSON sama dengan Next, tanpa bungkus).
type Stats struct {
	TotalUsers    int64   `json:"total_users"`
	TotalOrders   int64   `json:"total_orders"`
	SuccessOrders int64   `json:"success_orders"`
	PendingOrders int64   `json:"pending_orders"`
	TotalRevenue  float64 `json:"total_revenue"`
	TotalProfit   float64 `json:"total_profit"`
	FailedOrders  int64   `json:"-"`
	SuccessRate   float64 `json:"-"`
}

func (a *Admin) sum(ctx context.Context, col string) (float64, error) {
	rows, err := a.App.DB.Query(ctx, "SELECT COALESCE(SUM("+col+"), 0) FROM transactions WHERE deleted_at IS NULL AND payment_status IN ('settlement', 'success')") // arves:ignore col hanya konstanta
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var v float64
	if rows.Next() {
		err = rows.Scan(&v)
	}
	return v, err
}

func (a *Admin) stats(ctx context.Context) (Stats, error) {
	var s Stats
	var err error
	if s.TotalUsers, err = a.users().Count(ctx); err != nil {
		return s, err
	}
	if s.SuccessOrders, err = a.txs().WhereIn("payment_status", paidStatuses...).Count(ctx); err != nil {
		return s, err
	}
	if s.PendingOrders, err = a.txs().WhereIn("payment_status", "pending", "waiting").Count(ctx); err != nil {
		return s, err
	}
	if s.FailedOrders, err = a.txs().WhereIn("payment_status", "failed", "expire", "expired", "cancel", "deny").Count(ctx); err != nil {
		return s, err
	}
	s.TotalOrders = s.SuccessOrders + s.PendingOrders
	if s.TotalRevenue, err = a.sum(ctx, "gross_amount"); err != nil {
		return s, err
	}
	if s.TotalProfit, err = a.sum(ctx, "profit"); err != nil {
		return s, err
	}
	if s.TotalOrders > 0 {
		s.SuccessRate = float64(s.SuccessOrders) * 100 / float64(s.TotalOrders)
	}
	return s, nil
}

// DashboardStats: GET /api/admin/dashboard/stats.
func (a *Admin) DashboardStats(c *web.Context) error {
	s, err := a.stats(c.Context())
	if err != nil {
		return a.jsonErr(c, err)
	}
	return c.JSON(http.StatusOK, s)
}

// recentRows adalah transaksi terbaru dengan nama kategori.
func (a *Admin) recentRows(ctx context.Context, limit int) ([]models.Transaction, map[int64]string, error) {
	rows, err := a.txs().OrderBy("-created_at").OrderBy("-id").Limit(limit).Get(ctx)
	if err != nil {
		return nil, nil, err
	}
	names := map[int64]string{}
	ids := []any{}
	for _, t := range rows {
		if t.CategoryID != nil {
			ids = append(ids, *t.CategoryID)
		}
	}
	if len(ids) > 0 {
		cats, err := database.For[models.Category](a.App.DB).WithTrashed().WhereIn("id", ids...).Get(ctx)
		if err != nil {
			return nil, nil, err
		}
		for _, ct := range cats {
			names[ct.ID] = ct.Name
		}
	}
	return rows, names, nil
}

func (a *Admin) recentTransactions(c *web.Context) (Out, error) {
	limit := atoi(c.Query("limit"), 10)
	if limit < 1 {
		limit = 10
	}
	rows, names, err := a.recentRows(c.Context(), min(limit, 50))
	if err != nil {
		return Out{}, err
	}
	data := make([]map[string]any, 0, len(rows))
	for _, t := range rows {
		m := pickCols(toMap(t), []string{"id", "order_id", "product_name", "product_type", "customer_no", "gross_amount", "profit", "payment_status", "created_at"})
		m["category_name"] = nil
		if t.CategoryID != nil {
			if n, ok := names[*t.CategoryID]; ok {
				m["category_name"] = n
			}
		}
		data = append(data, m)
	}
	return Out{Message: "Berhasil", Data: data}, nil
}

// RecentTx adalah satu baris transaksi terbaru di dasbor.
type RecentTx struct {
	models.Transaction
	Category string
	Abbr     string
	Status   Badge
	Gain     float64 // profit, 0 bila kosong
}

func statusBadge(s string) Badge {
	switch strings.ToLower(s) {
	case "settlement", "success":
		return Badge{"Sukses", "green"}
	case "pending", "waiting":
		return Badge{"Pending", "amber"}
	case "failed", "deny":
		return Badge{"Gagal", "red"}
	case "expire", "expired":
		return Badge{"Expired", "gray"}
	case "cancel":
		return Badge{"Dibatalkan", "gray"}
	}
	return Badge{s, "gray"}
}

func abbr(productType string) string {
	switch productType {
	case "prepaid":
		return "PRE"
	case "postpaid":
		return "PAS"
	case "socialmedia":
		return "SOS"
	case "gamefeature":
		return "GAM"
	}
	if len(productType) >= 3 {
		return strings.ToUpper(productType[:3])
	}
	return "TRX"
}

func (a *Admin) DashboardPage(c *web.Context) error {
	s, err := a.stats(c.Context())
	if err != nil {
		return err
	}
	rows, names, err := a.recentRows(c.Context(), 10)
	if err != nil {
		return err
	}
	recent := make([]RecentTx, 0, len(rows))
	for _, t := range rows {
		r := RecentTx{Transaction: t, Abbr: abbr(deref(t.ProductType)), Status: statusBadge(t.PaymentStatus), Category: deref(t.CategoryName)}
		if t.Profit != nil {
			r.Gain = *t.Profit
		}
		if t.CategoryID != nil && names[*t.CategoryID] != "" {
			r.Category = names[*t.CategoryID]
		}
		recent = append(recent, r)
	}
	now := time.Now().In(toko.Jakarta)
	on, err := auth.TwoFactorOn(c.Context(), a.App.DB, me(c).ID)
	if err != nil {
		return err
	}
	return a.render(c, "admin/dashboard", "Dashboard", web.Map{
		"S": s, "Rate": fmt.Sprintf("%.1f", s.SuccessRate), "RateInt": int(s.SuccessRate), "Recent": recent, "TwoFactorOff": !on,
		"Updated": now.Format("15.04"), "From": now.Format("2006-01") + "-01", "To": now.Format("2006-01-02"),
	})
}

// Report mengunduh laporan transaksi CSV (pengganti "Generate Report" xlsx
// di Next, yang memanggil /api/admin/report yang tidak pernah ada).
func (a *Admin) Report(c *web.Context) error {
	from, to, ok := reportRange(c.Query("from"), c.Query("to"))
	if !ok {
		c.Session().Flash("error", "Pilih tanggal mulai dan akhir yang benar (maksimal 1 tahun)")
		return c.Redirect("/admin/dashboard")
	}
	return a.writeReport(c, from, to, c.Query("from"), c.Query("to"))
}

// reportRange membaca periode laporan (hari WIB, maksimal 1 tahun).
func reportRange(fromStr, toStr string) (from, to time.Time, ok bool) {
	from, ok1 := parseDate(fromStr)
	to, ok2 := parseDate(toStr)
	if !ok1 || !ok2 || to.Before(from) || to.Sub(from) > 366*24*time.Hour {
		return from, to, false
	}
	return from, to, true
}

func (a *Admin) reportRows(ctx context.Context, from, to time.Time) ([]models.Transaction, error) {
	return a.txs().Where("created_at", ">=", from).Where("created_at", "<", to.AddDate(0, 0, 1)).OrderBy("created_at").Limit(50000).Get(ctx)
}

// reportTotals adalah angka ringkas laporan, dipakai CSV dan aplikasi.
type reportTotals struct {
	Orders, Success, Pending, Failed int
	Revenue, Profit                  float64
}

func (s *reportTotals) add(t models.Transaction) {
	s.Orders++
	switch statusBadge(t.PaymentStatus).Text {
	case "Sukses":
		s.Success++
		s.Revenue += t.GrossAmount
		if t.Profit != nil {
			s.Profit += *t.Profit
		}
	case "Pending":
		s.Pending++
	default:
		s.Failed++
	}
}

func (s reportTotals) successRate() float64 {
	if s.Success+s.Pending == 0 {
		return 0
	}
	return float64(s.Success) * 100 / float64(s.Success+s.Pending)
}

// writeReport menulis CSV laporan periode from..to.
func (a *Admin) writeReport(c *web.Context, from, to time.Time, fromStr, toStr string) error {
	rows, err := a.reportRows(c.Context(), from, to)
	if err != nil {
		return err
	}
	var sum reportTotals
	for _, t := range rows {
		sum.add(t)
	}
	name := fmt.Sprintf("laporan_%s_sd_%s.csv", from.In(toko.Jakarta).Format("2006-01-02"), to.In(toko.Jakarta).Format("2006-01-02"))
	c.SetHeader("Content-Type", "text/csv; charset=utf-8")
	c.SetHeader("Content-Disposition", `attachment; filename="`+name+`"`)
	w := csv.NewWriter(c.Response)
	_ = w.WriteAll([][]string{
		{"LAPORAN TRANSAKSI - " + models.Profil(c.Context()).ApplicationName},
		{"Periode", fromStr + " s/d " + toStr},
		{"Dibuat pada", tanggal(time.Now())},
		{"Total Revenue", ftoa(sum.Revenue)}, {"Total Profit", ftoa(sum.Profit)},
		{"Total Transaksi", itoa(sum.Orders)}, {"Transaksi Sukses", itoa(sum.Success)}, {"Transaksi Pending", itoa(sum.Pending)},
		{"Transaksi Gagal", itoa(sum.Failed)}, {"Success Rate", fmt.Sprintf("%.1f%%", sum.successRate())}, {},
		{"No", "Tanggal", "Order ID", "No. Pelanggan", "No. WA", "Produk", "Tipe Produk", "Kategori", "Gross Amount", "Selling Price",
			"Purchase Price", "Profit", "Admin Fee", "Status Bayar", "Status Provider", "Metode Bayar", "Serial Number"},
	})
	for i, t := range rows {
		p := 0.0
		if t.Profit != nil {
			p = *t.Profit
		}
		_ = w.Write(csvSafe([]string{itoa(i + 1), tanggal(t.CreatedAt), t.OrderID, t.CustomerNo, t.WaPembeli, deref(t.ProductName),
			deref(t.ProductType), deref(t.CategoryName), ftoa(t.GrossAmount), ftoa(t.SellingPrice), ftoa(t.PurchasePrice), ftoa(p),
			ftoa(t.AdminFee), statusBadge(t.PaymentStatus).Text, t.DigiflazzStatus, deref(t.PaymentType), deref(t.SerialNumber)}))
	}
	w.Flush()
	return w.Error()
}

// csvSafe mencegah formula injection saat CSV dibuka di spreadsheet.
func csvSafe(cols []string) []string {
	for i, s := range cols {
		if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
			if _, err := fmt.Sscanf(s, "%g", new(float64)); err != nil || s[0] != '-' {
				cols[i] = "'" + s
			}
		}
	}
	return cols
}
