package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/middleware"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/controllers"
	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// API aplikasi Android admin (/api/app, rute di routes/aplikasi.go). Login
// dengan email, password dan kode 2FA menghasilkan token ARVES GO
// (auth.IssueTokenWith) yang bisa dicabut di /admin/keamanan.

const (
	// AppScope adalah scope token aplikasi admin.
	AppScope = "admin"
	// appTokenTTL adalah masa berlaku satu login aplikasi.
	appTokenTTL = 90 * 24 * time.Hour
)

// AppLogin: POST /api/app/login {email, password, kode, perangkat}. Bila akun
// memakai 2FA dan kode kosong, jawabannya {"two_factor": true} tanpa token.
func (a *Admin) AppLogin(c *web.Context) error {
	c.SetHeader("Cache-Control", "no-store")
	if a.App.DB == nil {
		return a.appError(c, http.StatusServiceUnavailable, "Database belum diatur")
	}
	in, ctx := read(c), c.Context()
	email := strings.ToLower(strings.TrimSpace(in.Str("email")))
	password := in.Raw("password")
	if email == "" || password == "" || len(email) > 190 {
		return a.appError(c, http.StatusUnprocessableEntity, "Isi email dan password")
	}
	if wait := a.Guard.Allow(c, email); wait > 0 {
		return a.appError(c, http.StatusTooManyRequests, controllers.PesanTunggu(wait))
	}
	u, err := models.Users().Where("email", email).First(ctx)
	hash := auth.DummyHash
	if err == nil {
		hash = u.Password
	} else if !database.IsNotFound(err) {
		return a.jsonErr(c, err)
	}
	if !auth.Check(hash, password) || err != nil {
		return a.appError(c, http.StatusUnauthorized, "Email atau password salah")
	}
	a.Guard.Passed(c, email)
	if !u.IsAdmin() || !u.IsActive || !u.EmailVerified {
		return a.appError(c, http.StatusForbidden, "Aplikasi ini hanya untuk admin ARVEMART yang aktif")
	}
	on, err := auth.TwoFactorOn(ctx, a.App.DB, u.ID)
	if err != nil {
		return a.jsonErr(c, err)
	}
	if on {
		code := strings.TrimSpace(in.Str("kode"))
		if code == "" {
			return c.JSON(http.StatusOK, web.Map{"two_factor": true})
		}
		ok, err := auth.CheckTwoFactor(ctx, a.App.DB, u.ID, code)
		if errors.Is(err, auth.ErrTwoFactorPaused) {
			return a.appError(c, http.StatusTooManyRequests, "Terlalu banyak kode salah. Coba lagi 15 menit lagi.")
		} else if err != nil {
			return a.jsonErr(c, err)
		}
		if !ok {
			return a.appError(c, http.StatusUnauthorized, "Kode salah atau sudah dipakai")
		}
	}
	device := strings.TrimSpace(in.Str("perangkat"))
	if device == "" {
		device = "HP Android"
	}
	if r := []rune(device); len(r) > 100 {
		device = string(r[:100])
	}
	// Token kedaluwarsa tidak perlu disimpan lagi.
	if _, err := database.For[auth.Token](a.App.DB).Where("user_id", u.ID).Where("expires_at", "<", time.Now().UTC()).Delete(ctx); err != nil {
		return a.jsonErr(c, err)
	}
	token, err := auth.IssueTokenWith(ctx, a.App.DB, u.ID, auth.TokenOptions{Name: device, TTL: appTokenTTL, Scopes: []string{AppScope}})
	if err != nil {
		return a.jsonErr(c, err)
	}
	c.Request = c.Request.WithContext(context.WithValue(ctx, ctxKey{}, &u))
	a.audit(c, "app.login", "user", u.ID, nil, nil, web.Map{"perangkat": device, "ip": middleware.ClientIP(c.Request)})
	return c.JSON(http.StatusOK, web.Map{
		"token": token, "expires_at": time.Now().Add(appTokenTTL).UTC().Format(time.RFC3339),
		"user": web.Map{"name": u.Name, "email": u.Email}, "two_factor_on": on,
		"app_name": models.Profil(ctx).ApplicationName,
	})
}

func (a *Admin) appError(c *web.Context, status int, msg string) error {
	return c.JSON(status, web.Map{"success": false, "message": msg})
}

// TokenOnly menolak permintaan tanpa token Bearer (cookie sesi web tidak
// berlaku di API aplikasi). Pasang setelah auth.Bearer.
func TokenOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := auth.ViaToken(web.NewContext(nil, w, r)); !ok {
			w.Header().Set("WWW-Authenticate", "Bearer")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "message": "Unauthorized"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// AppMe: GET /api/app/saya.
func (a *Admin) AppMe(c *web.Context) error {
	u := me(c)
	on, err := auth.TwoFactorOn(c.Context(), a.App.DB, u.ID)
	if err != nil {
		return a.jsonErr(c, err)
	}
	return c.JSON(http.StatusOK, web.Map{"user": web.Map{"name": u.Name, "email": u.Email}, "two_factor_on": on,
		"app_name": models.Profil(c.Context()).ApplicationName})
}

// AppLogout: POST /api/app/logout mencabut token yang dipakai.
func (a *Admin) AppLogout(c *web.Context) error {
	if id, ok := auth.ViaToken(c); ok {
		if err := a.push().Forget(c.Context(), id); err != nil {
			return a.jsonErr(c, err)
		}
		if _, err := auth.RevokeTokenID(c.Context(), a.App.DB, me(c).ID, id); err != nil {
			return a.jsonErr(c, err)
		}
	}
	return c.JSON(http.StatusOK, web.Map{"success": true})
}

// brief adalah satu baris transaksi ringkas untuk aplikasi.
func brief(t models.Transaction) web.Map {
	return web.Map{"id": t.ID, "order_id": t.OrderID, "product_name": deref(t.ProductName), "customer_no": t.CustomerNo,
		"gross_amount": t.GrossAmount, "payment_status": t.PaymentStatus, "digiflazz_status": t.DigiflazzStatus,
		"last_error_code": deref(t.LastErrorCode), "created_at": t.CreatedAt, "paid_at": t.PaidAt,
		"product_type": deref(t.ProductType), "category_name": deref(t.CategoryName)}
}

func briefs(rows []models.Transaction) []web.Map {
	out := make([]web.Map, 0, len(rows))
	for _, t := range rows {
		out = append(out, brief(t))
	}
	return out
}

// problems adalah pesanan sudah dibayar yang gagal atau menunggu tindakan
// admin (VIP_CHECK) dan belum ditandai direfund.
func (a *Admin) problems() *database.Query[models.Transaction] {
	return a.txs().WhereIn("payment_status", paidStatuses...).
		WhereRaw("digiflazz_status IN (?, ?) OR last_error_code = ?", "failed", "Gagal", toko.CodeVIPCheck).
		WhereNull("refunded_at")
}

// AppSummary: GET /api/app/ringkasan untuk halaman depan aplikasi.
func (a *Admin) AppSummary(c *web.Context) error {
	ctx := c.Context()
	now := time.Now().In(toko.Jakarta)
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, toko.Jakarta).UTC()
	// Grafik 7 hari (WIB); hari terakhir adalah hari ini.
	start := midnight.AddDate(0, 0, -6)
	paidWeek, err := a.txs().Select("id", "paid_at", "gross_amount", "profit", "digiflazz_status", "last_error_code").
		WhereIn("payment_status", paidStatuses...).Where("paid_at", ">=", start).Limit(50000).Get(ctx)
	if err != nil {
		return a.jsonErr(c, err)
	}
	var orders [7]int
	var revenue [7]float64
	var profit float64
	var success, failed int
	for _, t := range paidWeek {
		if t.PaidAt == nil {
			continue
		}
		i := min(6, max(0, int(t.PaidAt.Sub(start)/(24*time.Hour))))
		orders[i]++
		revenue[i] += t.GrossAmount
		if i == 6 {
			if t.Profit != nil {
				profit += *t.Profit
			}
			switch {
			case strings.EqualFold(t.DigiflazzStatus, "success") || strings.EqualFold(t.DigiflazzStatus, "sukses"):
				success++
			case strings.EqualFold(t.DigiflazzStatus, "failed") || strings.EqualFold(t.DigiflazzStatus, "gagal") ||
				(t.LastErrorCode != nil && *t.LastErrorCode == toko.CodeVIPCheck):
				failed++
			}
		}
	}
	days := make([]web.Map, 7)
	for i := range days {
		days[i] = web.Map{"date": start.AddDate(0, 0, i).In(toko.Jakarta).Format("2006-01-02"), "orders": orders[i], "revenue": revenue[i]}
	}
	jobs, err := a.txs().WhereIn("payment_status", paidStatuses...).WhereIn("digiflazz_status", "pending", "processing").Count(ctx)
	if err != nil {
		return a.jsonErr(c, err)
	}
	week := time.Now().UTC().Add(-7 * 24 * time.Hour)
	bad, err := a.problems().Where("updated_at", ">=", week).OrderBy("-updated_at").Limit(20).Get(ctx)
	if err != nil {
		return a.jsonErr(c, err)
	}
	recent, err := a.txs().OrderBy("-created_at").OrderBy("-id").Limit(10).Get(ctx)
	if err != nil {
		return a.jsonErr(c, err)
	}
	on, err := auth.TwoFactorOn(ctx, a.App.DB, me(c).ID)
	if err != nil {
		return a.jsonErr(c, err)
	}
	p := models.Profil(ctx)
	// Profil di-cache; saldo dibaca langsung supaya sinkron terbaru tampil.
	if fresh, ok, err := a.firstProfil(ctx); err == nil && ok {
		p = fresh
	}
	return c.JSON(http.StatusOK, web.Map{
		"app_name": p.ApplicationName, "saldo_vip": p.SaldoVip, "saldo_aidipay": p.SaldoAidiPay, "two_factor_on": on,
		"aidipay_aktif": toko.ProviderActive(ctx, a.App.DB, toko.ProviderAidiPay) && a.Svc.AidiPayPPOB().Configured(),
		"today":         web.Map{"orders": orders[6], "revenue": revenue[6], "profit": profit, "success": success, "failed": failed},
		"week":          days, "processing": jobs, "problems": briefs(bad), "recent": briefs(recent),
	})
}

// AppNotifications: GET /api/app/notifikasi?sejak=RFC3339. Aplikasi
// memeriksa berkala; "now" dipakai sebagai "sejak" berikutnya.
func (a *Admin) AppNotifications(c *web.Context) error {
	// MySQL membulatkan waktu ke detik penuh. Batas jendela [sejak, now)
	// ditahan satu detik ke belakang, jadi pesanan tidak terlewat dan tidak
	// muncul dua kali.
	ctx, now := c.Context(), time.Now().UTC().Truncate(time.Second).Add(-time.Second)
	out := web.Map{"now": now.Format(time.RFC3339), "paid": []web.Map{}, "problems": []web.Map{}}
	since, err := time.Parse(time.RFC3339, c.Query("sejak"))
	if err != nil {
		return c.JSON(http.StatusOK, out)
	}
	if oldest := now.Add(-24 * time.Hour); since.Before(oldest) {
		since = oldest
	}
	since = since.UTC().Truncate(time.Second)
	paid, err := a.txs().WhereIn("payment_status", paidStatuses...).Where("paid_at", ">=", since).Where("paid_at", "<", now).Where("is_admin", false).
		OrderBy("-paid_at").Limit(20).Get(ctx)
	if err != nil {
		return a.jsonErr(c, err)
	}
	bad, err := a.problems().Where("updated_at", ">=", since).OrderBy("-updated_at").Limit(20).Get(ctx)
	if err != nil {
		return a.jsonErr(c, err)
	}
	out["paid"], out["problems"] = briefs(paid), briefs(bad)
	return c.JSON(http.StatusOK, out)
}

// appToggleProduct: POST /api/app/produk/{id}/aktif {aktif: true|false}.
// Hanya status aktif yang bisa diubah dari aplikasi.
func (a *Admin) appToggleProduct(c *web.Context, in *Input) (Out, error) {
	if !in.Has("aktif") {
		return Out{}, fail(http.StatusBadRequest, "aktif wajib diisi")
	}
	on := in.Truthy("aktif", false)
	out, err := a.updateProduct(c, &Input{Body: toko.Body{"is_active": on}, c: c})
	if err == nil {
		a.audit(c, "product.toggle", "product", c.Param("id"), nil, web.Map{"is_active": on}, nil)
	}
	return out, err
}

// ---- laporan ----

// AppReport: GET /api/app/laporan?dari=2026-12-01&sampai=2026-12-31. Angkanya
// sama dengan ringkasan di CSV laporan, ditambah rincian per hari.
func (a *Admin) AppReport(c *web.Context) error {
	from, to, ok := reportRange(c.Query("dari"), c.Query("sampai"))
	if !ok {
		return a.appError(c, http.StatusBadRequest, "Pilih tanggal mulai dan akhir yang benar (maksimal 1 tahun)")
	}
	rows, err := a.reportRows(c.Context(), from, to)
	if err != nil {
		return a.jsonErr(c, err)
	}
	var sum reportTotals
	perDay := map[string]*reportTotals{}
	for _, t := range rows {
		sum.add(t)
		key := t.CreatedAt.In(toko.Jakarta).Format("2006-01-02")
		if perDay[key] == nil {
			perDay[key] = &reportTotals{}
		}
		perDay[key].add(t)
	}
	days := []web.Map{}
	for d := from.In(toko.Jakarta); !d.After(to.In(toko.Jakarta)); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		s := reportTotals{}
		if perDay[key] != nil {
			s = *perDay[key]
		}
		days = append(days, web.Map{"date": key, "orders": s.Orders, "success": s.Success, "revenue": s.Revenue, "profit": s.Profit})
	}
	return c.JSON(http.StatusOK, web.Map{"data": web.Map{
		"orders": sum.Orders, "success": sum.Success, "pending": sum.Pending, "failed": sum.Failed,
		"revenue": sum.Revenue, "profit": sum.Profit, "success_rate": sum.successRate(), "days": days,
	}})
}

// AppReportCSV: GET /api/app/laporan/csv?dari=..&sampai=.. mengunduh CSV yang
// sama dengan laporan di dasbor web.
func (a *Admin) AppReportCSV(c *web.Context) error {
	from, to, ok := reportRange(c.Query("dari"), c.Query("sampai"))
	if !ok {
		return a.appError(c, http.StatusBadRequest, "Pilih tanggal mulai dan akhir yang benar (maksimal 1 tahun)")
	}
	return a.writeReport(c, from, to, c.Query("dari"), c.Query("sampai"))
}

// ---- harga (margin) ----

// appUpdateMargin: POST /api/app/margin/{id} {margin_type, nominal_margin,
// percentage_margin}. Kategori, provider, urutan dan status tidak bisa diubah
// dari aplikasi; harga jual langsung dihitung ulang.
func (a *Admin) appUpdateMargin(c *web.Context, in *Input) (Out, error) {
	m, err := find(c.Context(), a.margins(), idParam(c, "id"), "Margin tidak ditemukan")
	if err != nil {
		return Out{}, err
	}
	body := toko.Body{"provider": m.Provider, "category": m.Category, "sort_order": float64(m.SortOrder), "is_active": m.IsActive,
		"margin_type": m.MarginType, "nominal_margin": float64(m.NominalMargin), "percentage_margin": m.PercentageMargin}
	for _, k := range []string{"margin_type", "nominal_margin", "percentage_margin"} {
		if in.Has(k) {
			body[k] = in.Body[k]
		}
	}
	out, err := a.updateMargin(c, &Input{Body: body, c: c})
	if err != nil {
		return out, err
	}
	res, err := toko.RecalcPrices(c.Context(), a.App.DB, m.Provider, "")
	if errors.Is(err, toko.ErrNoMarginRules) {
		out.Message = "Margin disimpan"
		return out, nil
	}
	if err != nil {
		return Out{}, err
	}
	a.audit(c, "margin.recalc", "product", m.Provider, nil, nil, res)
	out.Message = fmt.Sprintf("Margin disimpan, %d harga produk diperbarui", res.Updated)
	return out, nil
}

// ---- top up tunai ----

// AppTopupServices: GET /api/app/topup.
func (a *Admin) AppTopupServices(c *web.Context) error {
	rows, err := a.services().Where("is_active", true).OrderBy("name").Get(c.Context())
	if err != nil {
		return a.jsonErr(c, err)
	}
	data := make([]web.Map, 0, len(rows))
	for _, s := range rows {
		data = append(data, web.Map{"name": s.Name, "slug": s.Slug, "logo": deref(s.Logo)})
	}
	return c.JSON(http.StatusOK, web.Map{"data": data})
}

// AppTopupService: GET /api/app/topup/{slug}: isian dan produk satu layanan.
func (a *Admin) AppTopupService(c *web.Context) error {
	v, err := a.topupData(c.Context(), c.Param("slug"))
	if database.IsNotFound(err) {
		return a.appError(c, http.StatusNotFound, "Layanan tidak ditemukan")
	} else if err != nil {
		return a.jsonErr(c, err)
	}
	products := make([]web.Map, 0, len(v.Products))
	for _, p := range v.Products {
		if !toko.Sellable(p) {
			continue
		}
		products = append(products, web.Map{"id": p.ID, "name": p.ProductName, "price": p.SellingPrice,
			"type": p.ProductType, "min_quantity": p.MinQuantity, "max_quantity": p.MaxQuantity})
	}
	s := v.Service
	check, zona := controllers.JenisCek(s, &v.Category)
	return c.JSON(http.StatusOK, web.Map{"data": web.Map{
		"check": check, "check_zone": zona,
		"name": s.Name, "slug": s.Slug, "two_fields": s.CustomerNoFormat == "dua_input",
		"field1_label": s.Field1Label, "field1_placeholder": s.Field1Placeholder,
		"field2_label": deref(s.Field2Label), "field2_placeholder": deref(s.Field2Placeholder),
		"fee": v.Fee, "products": products, "custom_price": true,
	}})
}

// AppCekAkun: POST /api/app/topup/{slug}/cek: nama pemilik nomor tujuan
// (nickname game atau nama pelanggan PLN) sebelum top up tunai.
func (a *Admin) AppCekAkun(c *web.Context) error {
	v, err := a.topupData(c.Context(), c.Param("slug"))
	if database.IsNotFound(err) {
		return a.appError(c, http.StatusNotFound, "Layanan tidak ditemukan")
	} else if err != nil {
		return a.jsonErr(c, err)
	}
	in := read(c)
	h := controllers.TokoAPI{App: a.App, Svc: toko.Of(a.App)}
	r := h.CekAkun(c.Context(), v.Service, &v.Category, in.Str("field1"), in.Str("field2"))
	if !r.Success {
		return a.appError(c, r.Status, r.Message)
	}
	return c.JSON(http.StatusOK, web.Map{"success": true, "name": r.Name, "region": r.Region})
}

// AppTopup: POST /api/app/topup/{slug}. request_id (acak, dibuat aplikasi)
// membuat kiriman ulang karena jaringan putus tidak menjadi order kedua.
func (a *Admin) AppTopup(c *web.Context) error {
	in := read(c)
	v, err := a.topupData(c.Context(), c.Param("slug"))
	if database.IsNotFound(err) {
		return a.appError(c, http.StatusNotFound, "Layanan tidak ditemukan")
	} else if err != nil {
		return a.jsonErr(c, err)
	}
	id := in.Str("request_id")
	if len(id) < 8 || len(id) > 64 {
		return a.appError(c, http.StatusBadRequest, "request_id wajib diisi")
	}
	key := itoa(int(me(c).ID)) + ":" + id
	order, busy := a.topups.start(key)
	if busy {
		return a.appError(c, http.StatusConflict, "Top up ini sedang diproses, cek daftar transaksi")
	}
	if order != "" {
		return c.JSON(http.StatusOK, web.Map{"message": "Topup sudah dibuat", "data": web.Map{"order_id": order}})
	}
	t, err := a.createTopup(c, v, in)
	if err != nil {
		// Bila transaksinya sempat tersimpan, kiriman ulang tidak boleh
		// membuat yang baru.
		a.topups.finish(key, t.OrderID)
		if ce, ok := toko.IsCheckoutError(err); ok {
			return a.appError(c, ce.Status, ce.Message)
		}
		return a.jsonErr(c, err)
	}
	a.topups.finish(key, t.OrderID)
	return c.JSON(http.StatusCreated, web.Map{"message": "Topup berhasil, sedang diproses", "data": web.Map{"order_id": t.OrderID}})
}

// topupDedupe mengingat request_id top up selama 30 menit, di memori (satu
// server).
type topupDedupe struct {
	mu   sync.Mutex
	keys map[string]topupEntry
}

type topupEntry struct {
	order string
	busy  bool
	at    time.Time
}

// start mencatat key. busy: permintaan yang sama masih berjalan. order:
// permintaan yang sama sudah menghasilkan order itu.
func (d *topupDedupe) start(key string) (order string, busy bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.keys == nil {
		d.keys = map[string]topupEntry{}
	}
	for k, e := range d.keys {
		if !e.busy && time.Since(e.at) > 30*time.Minute {
			delete(d.keys, k)
		}
	}
	if e, ok := d.keys[key]; ok {
		return e.order, e.busy
	}
	d.keys[key] = topupEntry{busy: true, at: time.Now()}
	return "", false
}

// finish menyimpan order; order kosong (gagal sebelum dibuat) boleh dicoba lagi.
func (d *topupDedupe) finish(key, order string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if order == "" {
		delete(d.keys, key)
		return
	}
	d.keys[key] = topupEntry{order: order, at: time.Now()}
}

// ---- perangkat di /admin/keamanan ----

// appDevice adalah satu login aplikasi di halaman keamanan.
type appDevice struct {
	ID                  int64
	Name, Used, Expires string
}

func (a *Admin) appDevices(ctx context.Context, userID int64) ([]appDevice, error) {
	rows, err := auth.Tokens(ctx, a.App.DB, userID)
	if err != nil {
		return nil, err
	}
	out := make([]appDevice, 0, len(rows))
	for _, t := range rows {
		if t.ExpiresAt != nil && time.Now().After(*t.ExpiresAt) {
			continue
		}
		used := "belum pernah"
		if t.LastUsedAt != nil {
			used = tanggal(t.LastUsedAt)
		}
		out = append(out, appDevice{ID: t.ID, Name: t.Name, Used: used, Expires: tanggal(t.ExpiresAt)})
	}
	return out, nil
}

// RevokeDevice: POST /admin/keamanan/perangkat/{id}/cabut.
func (a *Admin) RevokeDevice(c *web.Context) error {
	u := me(c)
	ok, err := auth.RevokeTokenID(c.Context(), a.App.DB, u.ID, idParam(c, "id"))
	if err != nil {
		return err
	}
	if ok {
		a.audit(c, "app.revoke", "user", u.ID, nil, nil, web.Map{"token_id": idParam(c, "id")})
		c.Session().Flash("status", "Akses aplikasi dicabut")
	}
	return c.Redirect("/admin/keamanan")
}
