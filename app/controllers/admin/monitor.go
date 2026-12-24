package admin

import (
	"context"
	"math"
	"net/http"
	"time"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Monitor job topup (app/api/admin/monitor): transaksi yang masih diproses,
// riwayat retry, ringkasan dan paksa proses ulang lewat toko.ForceRetry.

var jobCols = []string{"id", "order_id", "product_name", "product_type", "customer_no", "provider", "provider_name", "digiflazz_status",
	"retry_count", "last_error_code", "status_message", "next_retry_at", "created_at", "updated_at"}

func jobType(t models.Transaction) string {
	if deref(t.LastErrorCode) == "CUTOFF" {
		return "cutoff"
	}
	return "retry"
}

// jobMap adalah satu job dengan keterangan retry, sama dengan Next.
func jobMap(t models.Transaction, cols []string, withMax bool) map[string]any {
	m := pickCols(txFull(t), cols)
	meta := toko.MetaFor(t)
	m["is_retryable"], m["will_retry"], m["next_retry_at"] = meta.IsRetryable, meta.WillRetry, meta.NextRetryAt
	if withMax {
		m["max_attempts"] = toko.MaxRetries
	}
	m["error_description"] = nil
	if rc := deref(t.LastErrorCode); rc != "" {
		m["error_description"] = toko.ErrorDescription(rc)
	}
	m["job_type"] = jobType(t)
	return m
}

func (a *Admin) pendingJobs(ctx context.Context, limit int) ([]models.Transaction, error) {
	return a.txs().WhereIn("digiflazz_status", "pending", "processing").OrderBy("created_at").OrderBy("id").Limit(limit).Get(ctx)
}

func (a *Admin) retryJobs(ctx context.Context, limit int) ([]models.Transaction, error) {
	return a.txs().WhereRaw("retry_count > 0 OR next_retry_at IS NOT NULL").OrderBy("-updated_at").OrderBy("-id").Limit(limit).Get(ctx)
}

func limitParam(c *web.Context, def, maxN int) int {
	n := atoi(c.Query("limit"), def)
	if n < 1 {
		n = def
	}
	return min(n, maxN)
}

func (a *Admin) listPendingJobs(c *web.Context) (Out, error) {
	rows, err := a.pendingJobs(c.Context(), limitParam(c, 25, 100))
	if err != nil {
		return Out{}, err
	}
	data := make([]map[string]any, 0, len(rows))
	for _, t := range rows {
		data = append(data, jobMap(t, jobCols, false))
	}
	return Out{Message: "Berhasil", Data: data}, nil
}

func (a *Admin) listRetryJobs(c *web.Context) (Out, error) {
	rows, err := a.retryJobs(c.Context(), limitParam(c, 50, 200))
	if err != nil {
		return Out{}, err
	}
	data := make([]map[string]any, 0, len(rows))
	for _, t := range rows {
		data = append(data, jobMap(t, jobCols, true))
	}
	return Out{Message: "Berhasil", Data: data}, nil
}

func (a *Admin) showJob(c *web.Context) (Out, error) {
	t, err := a.findTx(c.Context(), c.Param("orderId"))
	if database404(err) {
		return Out{}, notFound("Job tidak ditemukan")
	}
	if err != nil {
		return Out{}, err
	}
	cols := append([]string{"transaction_id", "digiflazz_request", "digiflazz_response"}, jobCols...)
	return Out{Message: "Berhasil", Data: jobMap(t, cols, true)}, nil
}

func database404(err error) bool {
	e, ok := asErr(err)
	return ok && e.Status == http.StatusNotFound
}

// Summary adalah ringkasan monitor (bentuk sama dengan Next).
type Summary struct {
	TotalPending       int64     `json:"total_pending"`
	PendingDigiflazz   int64     `json:"pending_digiflazz"`
	PendingVIPReseller int64     `json:"pending_vip_reseller"`
	TotalSuccess       int64     `json:"total_success"`
	TotalFailed        int64     `json:"total_failed"`
	TotalCutoff        int64     `json:"total_cutoff"`
	AverageRetryCount  float64   `json:"average_retry_count"`
	TotalRetryJobs     int64     `json:"total_retry_jobs"`
	NextHourRetryJobs  int64     `json:"next_hour_retry_jobs"`
	OverdueJobs        int64     `json:"overdue_jobs"`
	Timestamp          time.Time `json:"timestamp"`
}

func (a *Admin) summary(ctx context.Context) (Summary, error) {
	now := time.Now().UTC()
	s := Summary{Timestamp: now}
	active := func() *dbq { return a.txs().WhereIn("digiflazz_status", "pending", "processing") }
	counts := []struct {
		dst *int64
		q   *dbq
	}{
		{&s.TotalPending, active()},
		{&s.PendingDigiflazz, active().Where("provider", "digiflazz")},
		{&s.PendingVIPReseller, active().Where("provider", "vipreseller")},
		{&s.TotalSuccess, a.txs().Where("digiflazz_status", "success")},
		{&s.TotalFailed, a.txs().WhereIn("digiflazz_status", "failed", "cancelled")},
		{&s.TotalCutoff, a.txs().Where("last_error_code", "CUTOFF")},
		{&s.TotalRetryJobs, a.txs().WhereNotNull("next_retry_at").Where("next_retry_at", ">", now)},
		{&s.NextHourRetryJobs, a.txs().Where("next_retry_at", ">=", now).Where("next_retry_at", "<=", now.Add(time.Hour))},
		{&s.OverdueJobs, a.txs().Where("next_retry_at", "<", now)},
	}
	for _, c := range counts {
		n, err := c.q.Count(ctx)
		if err != nil {
			return s, err
		}
		*c.dst = n
	}
	rows, err := a.App.DB.Query(ctx, "SELECT COALESCE(AVG(retry_count), 0) FROM transactions WHERE retry_count > 0 AND deleted_at IS NULL")
	if err != nil {
		return s, err
	}
	defer rows.Close()
	if rows.Next() {
		var avg float64
		if err := rows.Scan(&avg); err != nil {
			return s, err
		}
		s.AverageRetryCount = math.Round(avg*100) / 100
	}
	return s, rows.Err()
}

func (a *Admin) monitorSummary(c *web.Context) (Out, error) {
	s, err := a.summary(c.Context())
	return Out{Message: "Berhasil", Data: s}, err
}

// forceRetry memaksa proses ulang satu transaksi aktif. Parameter boleh id
// (seperti forceRetryTopup di Next) atau order_id (yang dikirim halaman
// monitor Next).
func (a *Admin) forceRetry(c *web.Context, _ *Input) (Out, error) {
	t, err := a.findTx(c.Context(), c.Param("orderId"))
	if database404(err) {
		return Out{}, notFound("Job tidak ditemukan")
	}
	if err != nil {
		return Out{}, err
	}
	fresh, ok, err := a.Svc.ForceRetry(context.WithoutCancel(c.Context()), t.ID)
	if err != nil {
		return Out{}, asAdminErr(err)
	}
	if !ok {
		return Out{}, fail(http.StatusConflict, `Transaksi `+fresh.OrderID+` sudah berstatus "`+fresh.DigiflazzStatus+`" dan tidak di-retry`)
	}
	a.audit(c, AuditTxForceRetry, "transaction", t.OrderID, nil, nil, web.Map{"digiflazz_status": t.DigiflazzStatus, "retry_count": t.RetryCount})
	meta := toko.MetaFor(fresh)
	return Out{Message: "Retry dipicu untuk order " + fresh.OrderID, Data: web.Map{"order_id": fresh.OrderID, "max_attempts": toko.MaxRetries,
		"is_retryable": meta.IsRetryable, "will_retry": meta.WillRetry, "next_retry_at": meta.NextRetryAt}}, nil
}

type dbq = database.Query[models.Transaction]

// JobRow adalah satu baris job di halaman monitor.
type JobRow struct {
	models.Transaction
	Meta    toko.RetryMeta
	ErrDesc string
	Type    string
}

func jobRows(rows []models.Transaction) []JobRow {
	out := make([]JobRow, 0, len(rows))
	for _, t := range rows {
		j := JobRow{Transaction: t, Meta: toko.MetaFor(t), Type: jobType(t)}
		if rc := deref(t.LastErrorCode); rc != "" {
			j.ErrDesc = toko.ErrorDescription(rc)
		}
		out = append(out, j)
	}
	return out
}

func (a *Admin) MonitorPage(c *web.Context) error {
	pending, err := a.pendingJobs(c.Context(), 25)
	if err != nil {
		return err
	}
	retries, err := a.retryJobs(c.Context(), 50)
	if err != nil {
		return err
	}
	s, err := a.summary(c.Context())
	if err != nil {
		return err
	}
	tab := c.Query("tab")
	if tab != "retry" && tab != "stats" {
		tab = "pending"
	}
	return a.render(c, "admin/monitor", "Job Monitor", web.Map{
		"Tab": tab, "Pending": jobRows(pending), "Retries": jobRows(retries), "S": s, "Max": toko.MaxRetries,
	})
}

// JobPage adalah detail satu job (modal "Job Details" di Next).
func (a *Admin) JobPage(c *web.Context) error {
	t, err := a.findTx(c.Context(), c.Param("orderId"))
	if err != nil {
		return web.Abort(http.StatusNotFound, "Job tidak ditemukan")
	}
	blocks := []TxJSON{}
	if s := pretty(t.DigiflazzRequest); s != "" {
		blocks = append(blocks, TxJSON{"Request provider", s})
	}
	if s := pretty(t.DigiflazzResponse); s != "" {
		blocks = append(blocks, TxJSON{"Response provider", s})
	}
	desc := ""
	if rc := deref(t.LastErrorCode); rc != "" {
		desc = "· " + toko.ErrorDescription(rc)
	}
	return a.render(c, "admin/job", "Job "+t.OrderID, web.Map{"T": t, "Max": toko.MaxRetries, "ErrDesc": desc, "Type": jobType(t), "JSON": blocks})
}
