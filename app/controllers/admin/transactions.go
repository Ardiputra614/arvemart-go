package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Transaksi (app/api/admin/transactions) dan halaman detail dengan aksi
// admin: perbaiki data tujuan (aturan di toko.EditBlock) dan proses ulang.

var jsonCols = []string{"digiflazz_request", "digiflazz_response", "digiflazz_callback", "ipaymu_response", "midtrans_response", "tripay_response", "aidipay_response"}

// txListCols adalah kolom daftar transaksi admin, sama dengan Next.
var txListCols = []string{"id", "order_id", "transaction_id", "user_id", "customer_no", "customer_name", "product_name", "product_type",
	"category_name", "buyer_sku_code", "gross_amount", "selling_price", "purchase_price", "profit", "profit_margin", "fee", "admin_fee",
	"application_fee", "payment_type", "payment_method_name", "payment_status", "digiflazz_status", "status_message", "serial_number",
	"ref_id", "provider", "provider_name", "provider_trx_id", "retry_count", "last_error_code", "voucher_code", "voucher_discount",
	"is_admin", "admin_note", "paid_at", "created_at", "updated_at"}

func (a *Admin) txs() *database.Query[models.Transaction] {
	return database.For[models.Transaction](a.App.DB)
}

// txFull adalah transaksi lengkap; kolom JSON dikirim sebagai objek.
func txFull(t models.Transaction) map[string]any {
	m := toMap(t)
	for _, k := range jsonCols {
		if s, ok := m[k].(string); ok {
			var v any
			if json.Unmarshal([]byte(s), &v) == nil {
				m[k] = v
			}
		}
	}
	return m
}

func pickCols(m map[string]any, cols []string) map[string]any {
	out := make(map[string]any, len(cols))
	for _, k := range cols {
		out[k] = m[k]
	}
	return out
}

func (a *Admin) txQuery(c *web.Context) *database.Query[models.Transaction] {
	q := a.txs()
	if s := strings.TrimSpace(c.Query("search")); s != "" {
		q = q.WhereContains(s, "order_id", "customer_no", "customer_name", "product_name", "buyer_sku_code")
	}
	for _, k := range []string{"payment_status", "product_type", "provider", "digiflazz_status"} {
		if v := strings.TrimSpace(c.Query(k)); v != "" {
			q = q.Where(k, v)
		}
	}
	if from, ok := parseDate(c.Query("from")); ok {
		q = q.Where("created_at", ">=", from)
	}
	if to, ok := parseDate(c.Query("to")); ok {
		q = q.Where("created_at", "<", to.AddDate(0, 0, 1))
	}
	return q
}

func (a *Admin) listTransactions(c *web.Context) (Out, error) {
	page := max(1, atoi(c.Query("page"), 1))
	limit := atoi(c.Query("limit"), 25)
	if limit < 1 {
		limit = 25
	}
	limit = min(limit, 100)
	rows, err := a.txQuery(c).OrderBy("-created_at").OrderBy("-id").Limit(limit).Offset((page - 1) * limit).Get(c.Context())
	if err != nil {
		return Out{}, err
	}
	data := make([]map[string]any, 0, len(rows))
	for _, t := range rows {
		data = append(data, pickCols(toMap(t), txListCols))
	}
	return Out{Message: "Berhasil", Data: data, Extra: web.Map{"meta": web.Map{"page": page, "limit": limit}}}, nil
}

// findTx mencari transaksi dari order_id atau id.
func (a *Admin) findTx(ctx context.Context, key string) (models.Transaction, error) {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 100 {
		return models.Transaction{}, notFound("Transaksi tidak ditemukan")
	}
	t, err := a.txs().Where("order_id", key).First(ctx)
	if database.IsNotFound(err) {
		if id, perr := strconv.ParseInt(key, 10, 64); perr == nil && id > 0 {
			t, err = a.txs().Where("id", id).First(ctx)
		}
	}
	if database.IsNotFound(err) {
		return t, notFound("Transaksi tidak ditemukan")
	}
	return t, err
}

func (a *Admin) showTransaction(c *web.Context) (Out, error) {
	t, err := a.findTx(c.Context(), c.Param("id"))
	if err != nil {
		return Out{}, err
	}
	data := txFull(t)
	data["edit"] = a.editForm(c.Context(), t)
	data["manual"] = a.txForm(c.Context(), t)
	return Out{Message: "Berhasil", Data: data}, nil
}

// EditForm adalah isian perbaikan data tujuan untuk halaman admin dan
// aplikasi. Dua isian hanya untuk Game Feature, yang zone-nya disimpan
// terpisah; prepaid disimpan tergabung sehingga tidak bisa dipecah lagi.
type EditForm struct {
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason"`
	Dual    bool   `json:"dual"`
	Label1  string `json:"label1"`
	Value1  string `json:"value1"`
	Label2  string `json:"label2"`
	Value2  string `json:"value2"`
}

// txService mencari layanan toko milik pesanan: slug produknya dulu, karena
// satu kategori bisa berisi banyak layanan.
func (a *Admin) txService(ctx context.Context, t models.Transaction) *models.Service {
	if t.ProductID != nil {
		if p, err := a.products().Where("id", *t.ProductID).First(ctx); err == nil {
			if s, err := a.services().Where("slug", p.Slug).First(ctx); err == nil {
				return &s
			}
		}
	}
	if t.CategoryID != nil {
		if rows, err := a.services().Where("category_id", *t.CategoryID).Limit(2).Get(ctx); err == nil && len(rows) == 1 {
			return &rows[0]
		}
	}
	return nil
}

func (a *Admin) editForm(ctx context.Context, t models.Transaction) EditForm {
	f := EditForm{Reason: toko.EditBlock(t), Label1: "Nomor tujuan", Value1: t.CustomerNo}
	f.Allowed = f.Reason == ""
	productType := deref(t.ProductType)
	no, zone := toko.SplitZone(productType, t.CustomerNo)
	s := a.txService(ctx, t)
	if s != nil && s.Field1Label != "" {
		f.Label1 = s.Field1Label
	}
	dual := s != nil && s.CustomerNoFormat == "dua_input"
	if productType == toko.SyncGameFeature && (dual || zone != "") {
		f.Dual, f.Value1, f.Value2, f.Label2 = true, no, zone, "Server / Zone ID"
		if s != nil && deref(s.Field2Label) != "" {
			f.Label2 = *s.Field2Label
		}
	} else if dual && deref(s.Field2Label) != "" {
		f.Label1 += " + " + *s.Field2Label + " (digabung tanpa spasi)"
	}
	return f
}

// ---- aksi admin ----

// newTarget menyusun data tujuan baru: satu isian customer_no, atau field1
// dan field2 untuk Game Feature.
func newTarget(in *Input, t models.Transaction, f EditForm) (string, error) {
	if !in.Has("field1") && !in.Has("field2") {
		if no := in.Str("customer_no"); no != "" {
			return no, nil
		}
		return "", failOn(http.StatusBadRequest, "customer_no", "Masukkan nomor tujuan baru")
	}
	one, two := in.Str("field1"), in.Str("field2")
	if one == "" {
		return "", failOn(http.StatusBadRequest, "field1", "Isi "+f.Label1)
	}
	if f.Dual && two == "" {
		return "", failOn(http.StatusBadRequest, "field2", "Isi "+f.Label2)
	}
	return toko.JoinCustomerNo(deref(t.ProductType), one, two), nil
}

// retryWithNumber memperbaiki data tujuan lalu memproses ulang (form di
// detail transaksi dan aplikasi admin).
func (a *Admin) retryWithNumber(c *web.Context, in *Input) (Out, error) {
	t, err := a.findTx(c.Context(), c.Param("id"))
	if err != nil {
		return Out{}, err
	}
	no, err := newTarget(in, t, a.editForm(c.Context(), t))
	if err != nil {
		return Out{}, err
	}
	if len(no) > 100 {
		return Out{}, failOn(http.StatusBadRequest, "customer_no", "Data tujuan terlalu panjang")
	}
	fresh, err := a.Svc.RetryWithNumber(context.WithoutCancel(c.Context()), t, no, in.Str("provider"))
	if err != nil {
		return Out{}, asAdminErr(err)
	}
	a.audit(c, "transaction.retry_with_number", "transaction", t.OrderID, web.Map{"customer_no": t.CustomerNo}, web.Map{"customer_no": fresh.CustomerNo}, nil)
	return Out{Message: "Data diperbarui, transaksi diproses ulang", Data: txFull(fresh)}, nil
}

// asAdminErr menampilkan penolakan dari layanan toko apa adanya.
func asAdminErr(err error) error {
	if ce, ok := toko.IsCheckoutError(err); ok {
		return fail(ce.Status, ce.Message)
	}
	return err
}

// confirmProvider mencatat nomor transaksi VIP untuk pesanan yang jawaban
// provider-nya tidak pernah diterima (kode VIP_CHECK).
func (a *Admin) confirmProvider(c *web.Context, in *Input) (Out, error) {
	t, err := a.findTx(c.Context(), c.Param("id"))
	if err != nil {
		return Out{}, err
	}
	trx := in.Str("provider_trx_id")
	if trx == "" || len(trx) > 100 {
		return Out{}, failOn(http.StatusBadRequest, "provider_trx_id", "Isi nomor transaksi dari VIP-Reseller")
	}
	ok, err := a.Svc.ConfirmProvider(c.Context(), t.ID, trx)
	if err != nil {
		return Out{}, err
	}
	if !ok {
		return Out{}, fail(http.StatusConflict, "Transaksi ini tidak sedang menunggu pengecekan")
	}
	a.audit(c, "transaction.confirm_provider", "transaction", t.OrderID, nil, web.Map{"provider_trx_id": trx}, nil)
	return Out{Message: "Nomor transaksi dicatat, statusnya dicek otomatis", Data: web.Map{"order_id": t.OrderID, "provider_trx_id": trx}}, nil
}

func (a *Admin) TransactionsPage(c *web.Context) error {
	page := max(1, atoi(c.Query("page"), 1))
	const per = 10
	q := a.txQuery(c)
	total, err := q.Count(c.Context())
	if err != nil {
		return err
	}
	rows, err := q.OrderBy("-created_at").OrderBy("-id").Limit(per).Offset((page - 1) * per).Get(c.Context())
	if err != nil {
		return err
	}
	stats, err := a.txStats(c.Context())
	if err != nil {
		return err
	}
	return a.render(c, "admin/transactions", "Transaction", web.Map{
		"Rows": rows, "Stats": stats, "Pager": pager(c, "/admin/transaction", page, per, total),
		"Search": c.Query("search"), "Status": c.Query("payment_status"), "Type": c.Query("product_type"),
		"From": c.Query("from"), "To": c.Query("to"),
		"Statuses": []string{"pending", "settlement", "success", "failed", "expire"},
		"Types":    []string{"prepaid", "postpaid", "socialmedia", "gamefeature"},
	})
}

// TxStats adalah kartu ringkasan di halaman transaksi.
type TxStats struct {
	Total, Success, Pending int64
	Revenue                 float64
}

func (a *Admin) txStats(ctx context.Context) (TxStats, error) {
	var s TxStats
	var err error
	if s.Total, err = a.txs().Count(ctx); err != nil {
		return s, err
	}
	if s.Success, err = a.txs().Where("payment_status", "settlement").Count(ctx); err != nil {
		return s, err
	}
	if s.Pending, err = a.txs().Where("payment_status", "pending").Count(ctx); err != nil {
		return s, err
	}
	s.Revenue, err = a.txs().Where("payment_status", "settlement").Sum(ctx, "gross_amount")
	return s, err
}

// TxJSON adalah blok JSON (request/response provider) untuk detail.
type TxJSON struct {
	Label, Text string
}

func pretty(p *string) string {
	if p == nil || *p == "" {
		return ""
	}
	var v any
	if json.Unmarshal([]byte(*p), &v) != nil {
		return *p
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

func (a *Admin) TransactionPage(c *web.Context) error {
	t, err := a.findTx(c.Context(), c.Param("id"))
	if err != nil {
		return web.Abort(http.StatusNotFound, "Transaksi tidak ditemukan")
	}
	blocks := []TxJSON{}
	for _, b := range []struct {
		label string
		val   *string
	}{{"Request provider", t.DigiflazzRequest}, {"Response provider", t.DigiflazzResponse}, {"Callback provider", t.DigiflazzCallback}, {"Response iPaymu", t.IpaymuResponse}, {"Response Midtrans", t.MidtransResponse}, {"Response Tripay", t.TripayResponse}, {"Response AidiPay", t.AidiPayResponse}} {
		if s := pretty(b.val); s != "" {
			blocks = append(blocks, TxJSON{b.label, s})
		}
	}
	rc := deref(t.LastErrorCode)
	done := t.DigiflazzStatus == "success" || t.DigiflazzStatus == "Sukses"
	active := t.DigiflazzStatus == "pending" || t.DigiflazzStatus == "processing"
	meta := toko.MetaFor(t)
	return a.render(c, "admin/transaction", "Transaksi "+t.OrderID, web.Map{
		"T": t, "JSON": blocks, "RC": rc, "RCText": toko.ErrorDescription(rc),
		"Edit":       a.editForm(c.Context(), t),
		"ShowReason": !done && t.PaymentStatus == "settlement",
		"CanForce":   !done && active && rc != "54" && rc != "02",
		"Accepted":   rc == toko.CodeVIPPending,
		"NeedsCheck": !done && rc == toko.CodeVIPCheck,
		"Meta":       meta,
		"Manual":     a.txForm(c.Context(), t),
		"Riwayat":    a.riwayatManual(c.Context(), t.OrderID),
	})
}
