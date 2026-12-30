package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

const vipCatalog = `{"result":true,"data":[
 {"code":"ML86","name":"MOBILE LEGENDS 86 Diamonds","brand":"MOBILE LEGENDS","category":"Diamond","price":{"basic":19500},"status":"available","prepost":"prepaid","type":"Umum"},
 {"code":"TSEL5","name":"Telkomsel 5.000","brand":"TELKOMSEL","category":"Pulsa","price":{"basic":5100},"status":"available","prepost":"prepaid","note":"Pulsa reguler<br>Masa aktif 30 hari"}]}`

func TestAdminProductsAndSync(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	c, _ := adminClient(t, e)
	ctx := context.Background()

	m := jsonMap(t, c.Get("/api/admin/products?limit=2&page=2&provider=vipreseller").AssertOK())
	meta := m["meta"].(map[string]any)
	if m["message"] != "Berhasil" || len(m["data"].([]any)) != 2 || meta["page"].(float64) != 2 || meta["limit"].(float64) != 2 ||
		meta["total"].(float64) != 5 || meta["total_page"].(float64) != 3 {
		t.Fatalf("list products = %v", m)
	}
	m = jsonMap(t, c.Get("/api/admin/products?search=ml&seller_product_status=false"))
	if len(m["data"].([]any)) != 1 {
		t.Fatalf("filter produk = %v", m["data"])
	}

	c.JSON("POST", "/api/admin/products", map[string]any{"buyer_sku_code": "X"}).AssertStatus(400).AssertSee("product_name wajib diisi")
	c.JSON("POST", "/api/admin/products", map[string]any{"product_name": "A", "buyer_sku_code": "ML86"}).AssertStatus(422).AssertSee("sudah dipakai")
	p := jsonMap(t, c.JSON("POST", "/api/admin/products", map[string]any{"product_name": "Free Fire 100", "buyer_sku_code": "FF100",
		"price": 14000, "selling_price": "15000", "desc": "catatan", "is_active": true, "gangguan": "0", "alt_provider": "digiflazz"}).AssertStatus(201))["data"].(map[string]any)
	if p["slug"] != "free-fire-100" || p["product_type"] != "prepaid" || p["provider"] != "vipreseller" || p["selling_price"].(float64) != 15000 ||
		p["description"] != "catatan" || p["buyer_product_status"] != true || p["alt_provider"] != "digiflazz" {
		t.Fatalf("produk baru = %v", p)
	}
	pid := int(p["id"].(float64))
	c.JSON("PUT", fmt.Sprintf("/api/admin/products/%d", pid), map[string]any{"start_cut_off": "25:00"}).AssertStatus(422)
	c.JSON("PUT", fmt.Sprintf("/api/admin/products/%d", pid), map[string]any{"gangguan": true, "gangguan_reason": "Server down", "stock": 7}).
		AssertOK().AssertSee(`"gangguan":true`, `"stock":"7"`, "Produk berhasil diperbarui")
	c.JSON("PATCH", fmt.Sprintf("/api/admin/products/%d/priority", pid), map[string]any{"priority_provider": "lain"}).AssertStatus(400)
	c.JSON("PATCH", fmt.Sprintf("/api/admin/products/%d/priority", pid), map[string]any{"priority_provider": "digiflazz"}).AssertOK().AssertSee(`"priority_provider":"digiflazz"`)
	c.Get("/admin/products").AssertSee("Free Fire 100", "Alt: Digiflazz", "Gangguan", "Server down")

	// Form halaman edit kembali ke daftar yang sama.
	c.Post(fmt.Sprintf("/admin/products/%d", s.diamond2.ID), arvestest.Form{"product_name": "5 Diamonds", "buyer_sku_code": "ML5", "slug": "mobile-legends",
		"price": "1300", "selling_price": "1700", "start_cut_off": "00:00", "end_cut_off": "00:00", "back": "/admin/products?page=1",
		"is_active": "1", "buyer_product_status": "1", "seller_product_status": "1"}).AssertRedirect("/admin/products?page=1")
	d2, _ := database.For[models.Product](e.app.DB).Find(ctx, s.diamond2.ID)
	if d2.SellingPrice != 1700 || d2.Gangguan || !d2.IsActive {
		t.Fatalf("form produk = %+v", d2)
	}
	c.Post("/admin/products/sync", arvestest.Form{"type": "prepaid", "provider": "vipreseller", "back": "https://jahat.com"}).AssertRedirect("/admin/products")

	// Sync memanggil toko.SyncProducts dengan VIP palsu.
	e.vip.catalog["/prepaid"] = vipCatalog
	c.JSON("POST", "/api/admin/products/sync?type=bohong", nil).AssertStatus(400)
	c.JSON("POST", "/api/admin/products/sync?type=pasca", nil).AssertStatus(409).AssertSee("VIP_RESELLER_POSTPAID_ENABLED")
	r := jsonMap(t, c.JSON("POST", "/api/admin/products/sync?type=pulsa&provider=vipreseller", nil).AssertOK())
	data := r["data"].(map[string]any)
	if !strings.HasPrefix(r["message"].(string), "Sync prepaid vipreseller selesai") || data["inserted"].(float64) != 1 || data["updated"].(float64) != 1 ||
		data["type"] != "prepaid" || data["categories"] == nil {
		t.Fatalf("sync = %v", r)
	}
	if n, _ := database.For[models.Product](e.app.DB).Where("buyer_sku_code", "TSEL5").Count(ctx); n != 1 {
		t.Fatal("produk sync tidak tersimpan")
	}
	// Keterangan kosong diisi dari katalog; yang sudah diisi admin tidak ditimpa.
	note := func() string {
		p, err := database.For[models.Product](e.app.DB).Where("buyer_sku_code", "TSEL5").First(ctx)
		if err != nil || p.Description == nil {
			return ""
		}
		return *p.Description
	}
	if note() != "Pulsa reguler\nMasa aktif 30 hari" {
		t.Fatalf("keterangan sync = %q", note())
	}
	for _, set := range []struct{ old, want string }{{"", "Pulsa reguler\nMasa aktif 30 hari"}, {"Tulisan admin", "Tulisan admin"}} {
		if _, err := database.For[models.Product](e.app.DB).Where("buyer_sku_code", "TSEL5").Update(ctx, map[string]any{"description": set.old}); err != nil {
			t.Fatal(err)
		}
		c.JSON("POST", "/api/admin/products/sync?type=pulsa&provider=vipreseller", nil).AssertOK()
		if note() != set.want {
			t.Fatalf("keterangan setelah sync (%q) = %q", set.old, note())
		}
	}
	if n, _ := database.For[models.AuditLog](e.app.DB).Where("action", "product.sync").Count(ctx); n < 2 {
		t.Fatal("sync tidak dicatat di audit log")
	}
	if _, err := database.For[models.Provider](e.app.DB).Where("name", "vipreseller").Update(ctx, map[string]any{"is_active": false}); err != nil {
		t.Fatal(err)
	}
	c.JSON("POST", "/api/admin/products/sync", nil).AssertStatus(409).AssertSee("tidak aktif")
	t.Setenv("VIP_RESELLER_API_ID", "")
	if _, err := database.For[models.Provider](e.app.DB).Where("name", "vipreseller").Update(ctx, map[string]any{"is_active": true}); err != nil {
		t.Fatal(err)
	}
	c.JSON("POST", "/api/admin/products/sync", nil).AssertStatus(503).AssertSee("belum dikonfigurasi")

	c.JSON("DELETE", fmt.Sprintf("/api/admin/products/%d", pid), nil).AssertOK().AssertSee("Produk berhasil dihapus")
	c.JSON("DELETE", fmt.Sprintf("/api/admin/products/%d", pid), nil).AssertStatus(404).AssertSee("Produk tidak ditemukan")
}

func TestAdminMarginsAndProviderCategories(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	c, _ := adminClient(t, e)
	ctx := context.Background()

	c.JSON("POST", "/api/admin/margins/recalc", map[string]any{}).AssertStatus(409).AssertSee("Belum ada aturan margin")
	c.JSON("PUT", "/api/admin/margins", map[string]any{}).AssertStatus(409).AssertSee("Tarik kategori dari katalog VIP dulu")
	c.JSON("POST", "/api/admin/margins", map[string]any{"category": "", "margin_type": "aneh", "nominal_margin": -1}).AssertStatus(422).
		AssertSee("Kategori wajib diisi", "Margin type harus salah satu dari", "Margin nominal harus angka")
	mg := jsonMap(t, c.JSON("POST", "/api/admin/margins", map[string]any{"category": "Diamond", "margin_type": "flat", "nominal_margin": 1000.4}).AssertStatus(201))["data"].(map[string]any)
	if mg["provider"] != "vipreseller" || mg["nominal_margin"].(float64) != 1000 || mg["is_active"] != true {
		t.Fatalf("margin = %v", mg)
	}
	c.JSON("POST", "/api/admin/margins", map[string]any{"category": "Diamond"}).AssertStatus(409)
	c.Post("/admin/margin", arvestest.Form{"provider": "vipreseller", "category": "*", "margin_type": "percentage", "percentage_margin": "10"}).AssertRedirect("/admin/margin")

	list := jsonMap(t, c.Get("/api/admin/margins").AssertOK())
	rows := list["data"].([]any)
	if list["default_category"] != "*" || len(rows) != 2 || rows[0].(map[string]any)["product_count"].(float64) != 3 {
		t.Fatalf("list margin = %v", list)
	}

	// Hitung ulang memakai toko.RecalcPrices: Diamond +1000, lainnya +10%.
	r := jsonMap(t, c.JSON("POST", "/api/admin/margins/recalc", map[string]any{"provider": "vipreseller"}).AssertOK())
	res := r["data"].(map[string]any)
	if res["updated"].(float64) != 4 || res["uses_default_margin"] != true || res["total"].(float64) != 5 {
		t.Fatalf("recalc = %v", r)
	}
	d, _ := database.For[models.Product](e.app.DB).Find(ctx, s.diamond.ID)
	tok, _ := database.For[models.Product](e.app.DB).Find(ctx, s.token.ID)
	if d.SellingPrice != 20000 || tok.SellingPrice != 22110 {
		t.Fatalf("harga setelah recalc: %d %d", d.SellingPrice, tok.SellingPrice)
	}
	c.Post("/admin/margin/recalc", arvestest.Form{"provider": "vipreseller"}).AssertRedirect("/admin/margin")
	c.Get("/admin/margin").AssertSee("Semua harga jual sudah sesuai margin", "Rp 1.000", "10%", "* (default)")
	if n, _ := database.For[models.AuditLog](e.app.DB).WhereIn("action", "margin.create", "margin.recalc").Count(ctx); n != 4 {
		t.Fatalf("audit margin = %d", n)
	}

	// Kategori provider: tarik dari katalog VIP palsu, lengkapi, toggle.
	e.vip.catalog["/prepaid"] = vipCatalog
	e.vip.catalog["/game-feature"] = `{"result":true,"data":[{"code":"FF","name":"Free Fire 70","game":"Free Fire","price":{"basic":1}}]}`
	e.vip.catalog["/social-media"] = `{"result":false,"message":"gagal"}`
	r = jsonMap(t, c.JSON("PUT", "/api/admin/provider-categories", map[string]any{"provider": "vipreseller"}).AssertOK())
	if r["message"] != "Kategori provider diperbarui: 3 dari katalog, 2 dari data produk" {
		t.Fatalf("refresh kategori = %v", r)
	}
	pcs := jsonMap(t, c.Get("/api/admin/provider-categories").AssertOK())["data"].([]any)
	if len(pcs) != 5 {
		t.Fatalf("kategori provider = %v", pcs)
	}
	var diamondID float64
	for _, x := range pcs {
		pc := x.(map[string]any)
		if pc["category"] == "Diamond" {
			diamondID = pc["id"].(float64)
			if pc["has_margin"].(float64) != 1 {
				t.Fatalf("has_margin = %v", pc)
			}
		}
	}
	c.JSON("POST", "/api/admin/provider-categories", map[string]any{"category": ""}).AssertStatus(422)
	c.JSON("POST", "/api/admin/provider-categories", map[string]any{"category": "Voucher"}).AssertStatus(201).AssertSee(`"category":"Voucher"`)
	c.JSON("POST", "/api/admin/provider-categories", map[string]any{"category": "Voucher"}).AssertStatus(409)
	c.JSON("PATCH", "/api/admin/provider-categories", map[string]any{}).AssertOK().AssertSee("Semua kategori produk sudah terdaftar")
	c.JSON("DELETE", fmt.Sprintf("/api/admin/provider-categories?id=%d", int(diamondID)), nil).AssertOK().AssertSee("Kategori dinonaktifkan", `"is_active":false`)
	// Buat baris margin dari kategori aktif yang belum punya aturan.
	r = jsonMap(t, c.JSON("PUT", "/api/admin/margins", map[string]any{"provider": "vipreseller"}).AssertOK())
	created := r["data"].(map[string]any)["created"].([]any)
	if len(created) != 5 {
		t.Fatalf("import margin = %v", r)
	}
	// Ubah dan hapus margin.
	mid := int(mg["id"].(float64))
	c.Get(fmt.Sprintf("/admin/margin/%d/edit", mid)).AssertOK().AssertSee("Diamond")
	c.Post(fmt.Sprintf("/admin/margin/%d", mid), arvestest.Form{"provider": "vipreseller", "category": "Diamond", "margin_type": "mixed",
		"nominal_margin": "500", "percentage_margin": "2", "sort_order": "1", "is_active": "1"}).AssertRedirect("/admin/margin")
	got, _ := database.For[models.ProductMargin](e.app.DB).Find(ctx, mid)
	if got.MarginType != "mixed" || got.NominalMargin != 500 || got.PercentageMargin != 2 {
		t.Fatalf("form margin = %+v", got)
	}
	c.JSON("DELETE", fmt.Sprintf("/api/admin/margins/%d", mid), nil).AssertOK().AssertSee(`"category":"Diamond"`, "Margin berhasil dihapus")
}

func TestAdminTransactionsMonitorAndForceRetry(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	c, _ := adminClient(t, e)
	ctx := context.Background()
	tr := e.paidTx(t, s, "08123")
	e.vip.mu.Lock()
	e.vip.orderResp = `{"result":false,"message":"Saldo provider kurang","data":{"rc":"99"}}`
	e.vip.mu.Unlock()
	tr2 := e.paidTx(t, s, "08999")

	m := jsonMap(t, c.Get("/api/admin/transactions?limit=1").AssertOK())
	rows := m["data"].([]any)
	row := rows[0].(map[string]any)
	if len(rows) != 1 || m["meta"].(map[string]any)["limit"].(float64) != 1 || row["order_id"] != tr2.OrderID || len(row) != len(strings.Split("id,order_id,transaction_id,user_id,customer_no,customer_name,product_name,product_type,category_name,buyer_sku_code,gross_amount,selling_price,purchase_price,profit,profit_margin,fee,admin_fee,application_fee,payment_type,payment_method_name,payment_status,digiflazz_status,status_message,serial_number,ref_id,provider,provider_name,provider_trx_id,retry_count,last_error_code,voucher_code,voucher_discount,is_admin,admin_note,paid_at,created_at,updated_at", ",")) {
		t.Fatalf("list transaksi = %v", m)
	}
	m = jsonMap(t, c.Get("/api/admin/transactions?search=08123&payment_status=settlement"))
	if len(m["data"].([]any)) != 1 {
		t.Fatalf("filter transaksi = %v", m)
	}
	d := jsonMap(t, c.Get("/api/admin/transactions/"+tr.OrderID).AssertOK())["data"].(map[string]any)
	if _, ok := d["digiflazz_response"].(map[string]any); !ok || d["order_id"] != tr.OrderID {
		t.Fatalf("detail transaksi harus berisi objek JSON: %v", d["digiflazz_response"])
	}
	c.Get(fmt.Sprintf("/api/admin/transactions/%d", tr.ID)).AssertOK()
	c.Get("/api/admin/transactions/ORD-X").AssertStatus(404)

	// Monitor: transaksi kedua menunggu retry.
	pending := jsonMap(t, c.Get("/api/admin/monitor/pending-jobs").AssertOK())["data"].([]any)
	// tr menunggu callback VIP, tr2 menunggu retry
	if len(pending) != 2 || pending[0].(map[string]any)["order_id"] != tr.OrderID {
		t.Fatalf("pending jobs = %v", pending)
	}
	job := pending[1].(map[string]any)
	if job["order_id"] != tr2.OrderID || job["job_type"] != "retry" || job["is_retryable"] != true || job["error_description"] == nil {
		t.Fatalf("job = %v", job)
	}
	retry := jsonMap(t, c.Get("/api/admin/monitor/retry-jobs").AssertOK())["data"].([]any)
	if len(retry) < 1 || retry[0].(map[string]any)["max_attempts"].(float64) != 5 {
		t.Fatalf("retry jobs = %v", retry)
	}
	sum := jsonMap(t, c.Get("/api/admin/monitor/retry-jobs/summary").AssertOK())["data"].(map[string]any)
	for _, k := range []string{"total_pending", "pending_digiflazz", "pending_vip_reseller", "total_success", "total_failed", "total_cutoff",
		"average_retry_count", "total_retry_jobs", "next_hour_retry_jobs", "overdue_jobs", "timestamp"} {
		if _, ok := sum[k]; !ok {
			t.Fatalf("summary tanpa %s: %v", k, sum)
		}
	}
	if sum["total_pending"].(float64) != 2 || sum["pending_vip_reseller"].(float64) != 2 || sum["average_retry_count"].(float64) != 1 {
		t.Fatalf("summary = %v", sum)
	}
	c.Get("/api/admin/monitor/retry-jobs/"+tr2.OrderID).AssertOK().AssertSee(`"max_attempts":5`, `"digiflazz_request"`)

	// Force retry: transaksi yang sudah sukses ditolak 409, yang pending diproses ulang.
	if _, err := database.For[models.Transaction](e.app.DB).Where("id", tr.ID).Update(ctx, map[string]any{"digiflazz_status": "success"}); err != nil {
		t.Fatal(err)
	}
	c.JSON("POST", fmt.Sprintf("/api/admin/monitor/retry-jobs/%d/force", tr.ID), nil).AssertStatus(409).AssertSee("tidak di-retry")
	c.JSON("POST", "/api/admin/monitor/retry-jobs/"+tr.OrderID+"/force", nil).AssertStatus(409)
	e.vip.mu.Lock()
	e.vip.orderResp = `{"result":true,"message":"ok","data":{"trxid":"VIP-9","status":"waiting"}}`
	before := len(e.vip.orders)
	e.vip.mu.Unlock()
	r := jsonMap(t, c.JSON("POST", fmt.Sprintf("/api/admin/monitor/retry-jobs/%d/force", tr2.ID), nil).AssertOK())
	if r["message"] != "Retry dipicu untuk order "+tr2.OrderID || r["data"].(map[string]any)["max_attempts"].(float64) != 5 {
		t.Fatalf("force = %v", r)
	}
	if e.vip.orderCount() != before+1 || deref(e.tx(t, tr2.OrderID).ProviderTrxID) != "VIP-9" {
		t.Fatal("force retry tidak memproses ulang ke provider")
	}
	if n, _ := database.For[models.AuditLog](e.app.DB).Where("action", "transaction.force_retry").Count(ctx); n != 1 {
		t.Fatal("force retry tidak dicatat")
	}
	c.Post("/admin/monitor/"+tr.OrderID+"/force", arvestest.Form{"back": "/admin/transaction/" + tr.OrderID}).AssertRedirect("/admin/transaction/" + tr.OrderID)
	c.Get("/admin/transaction/" + tr.OrderID).AssertSee("tidak di-retry")

	// Perbaiki nomor (RC 54) dari detail transaksi.
	if _, err := database.For[models.Transaction](e.app.DB).Where("id", tr2.ID).Update(ctx, map[string]any{"digiflazz_status": "failed", "last_error_code": "54"}); err != nil {
		t.Fatal(err)
	}
	c.Get("/admin/transaction/" + tr2.OrderID).AssertSee("Perbaiki data tujuan lalu proses ulang")
	c.Post("/admin/transaction/"+tr2.OrderID+"/retry-with-number", arvestest.Form{"customer_no": "08777"}).AssertRedirect("/admin/transaction/" + tr2.OrderID)
	if got := e.tx(t, tr2.OrderID); got.CustomerNo != "08777" {
		t.Fatalf("nomor tidak diganti: %+v", got.CustomerNo)
	}
	c.Get("/admin/transaction?search=" + tr2.OrderID).AssertSee(tr2.OrderID)
}

func TestAdminTopupCashAndDashboard(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	c, admin := adminClient(t, e)
	ctx := context.Background()

	c.Post("/admin/topup/mobile-legends", arvestest.Form{"field1": "123", "product_id": fmt.Sprint(s.diamond.ID), "customer_name": "Budi"}).
		AssertStatus(400).AssertSee("Lengkapi")
	r := c.Post("/admin/topup/mobile-legends", arvestest.Form{"field1": "123", "field2": "456", "product_id": fmt.Sprint(s.diamond.ID),
		"customer_name": "Budi", "wa_pembeli": "0812", "agree": "1", "customer_note": "bayar di toko"})
	if r.Code != 303 || !strings.HasPrefix(r.Header.Get("Location"), "/admin/transaction/ORD-") {
		t.Fatalf("topup = %d %s", r.Code, r.Body)
	}
	orderID := strings.TrimPrefix(r.Header.Get("Location"), "/admin/transaction/")
	tr := e.tx(t, orderID)
	if tr.PaymentStatus != "settlement" || !tr.IsAdmin || tr.CustomerNo != "123456" || tr.GrossAmount != 21000 || deref(tr.CreatedByRole) != "admin" ||
		tr.CreatedBy == nil || *tr.CreatedBy != admin.ID || deref(tr.AdminNote) != "bayar di toko" || deref(tr.ProviderTrxID) != "VIP-1" {
		t.Fatalf("transaksi cash = %+v", tr)
	}
	c.Get("/admin/transaction/"+orderID).AssertSee("Topup berhasil", "Dibuat admin")

	// Dasbor: angka JSON tanpa bungkus, transaksi terbaru, laporan CSV.
	st := jsonMap(t, c.Get("/api/admin/dashboard/stats").AssertOK())
	if st["success_orders"].(float64) != 1 || st["total_revenue"].(float64) != 21000 || st["total_users"].(float64) != 1 || st["total_orders"].(float64) != 1 {
		t.Fatalf("stats = %v", st)
	}
	rec := jsonMap(t, c.Get("/api/admin/dashboard/recent-transactions?limit=5").AssertOK())["data"].([]any)
	if len(rec) != 1 || rec[0].(map[string]any)["category_name"] != "Games" {
		t.Fatalf("recent = %v", rec)
	}
	c.Get("/admin/dashboard").AssertSee("Rp 21.000", "Games", "100.0%")
	today := time.Now().In(toko.Jakarta).Format("2006-01-02")
	csv := c.Get("/admin/dashboard/report?from=" + today + "&to=" + today).AssertOK()
	if !strings.Contains(csv.Header.Get("Content-Disposition"), "laporan_") || !strings.Contains(csv.Body, orderID) || !strings.Contains(csv.Body, "Transaksi Sukses,1") {
		t.Fatalf("laporan = %s", csv.Body)
	}
	c.Get("/admin/dashboard/report?from=x&to=y").AssertRedirect("/admin/dashboard")
	_ = ctx
}

func TestAdminProfilSaldoAndWhatsApp(t *testing.T) {
	e := setupToko(t)
	e.seed(t)
	c, _ := adminClient(t, e)
	ctx := context.Background()

	p := jsonMap(t, c.Get("/api/admin/profil-aplikasi").AssertOK())["data"].(map[string]any)
	id := int(p["id"].(float64))
	c.JSON("POST", "/api/admin/profil-aplikasi", map[string]any{"application_name": "X"}).AssertStatus(422).AssertSee("Logo aplikasi wajib diisi")
	c.JSON("PUT", fmt.Sprintf("/api/admin/profil-aplikasi/%d", id), map[string]any{"application_name": "Toko Baru", "application_fee": 1500.7,
		"refund_policy": "<p>Refund <script>x</script></p>"}).AssertOK().AssertSee(`"application_name":"Toko Baru"`, `"application_fee":"1500"`)
	if got := models.Profil(ctx); got.RefundPolicy != "<p>Refund <script>x</script></p>" {
		t.Fatalf("kebijakan harus disimpan apa adanya: %q", got.RefundPolicy)
	}
	r := c.Get("/admin/profil-aplikasi").AssertOK().AssertSee("Toko Baru", "Refund")
	if strings.Contains(r.Body, "<script>x</script></p></div>") || !strings.Contains(r.Body, "&lt;script&gt;x&lt;/script&gt;") {
		t.Fatal("pratinjau kebijakan harus aman (editor) dan textarea di-escape")
	}

	// Saldo dari VIP palsu (/profile menjawab 250000).
	sv := jsonMap(t, c.JSON("POST", "/api/admin/saldo/sync-vip", nil).AssertOK())
	if sv["balance"].(float64) != 250000 || sv["full_name"] != "Toko" || sv["level"] != "basic" || sv["synced_at"] == nil || sv["data"] != nil {
		t.Fatalf("sync vip = %v", sv)
	}
	ss := jsonMap(t, c.JSON("POST", "/api/admin/saldo/sync", nil).AssertOK())
	if ss["saldo"].(float64) != 250000 || ss["message"] != "Saldo berhasil disinkronkan" {
		t.Fatalf("sync saldo = %v", ss)
	}
	c.Post("/admin/profil-aplikasi/saldo/sync-vip", nil).AssertRedirect("/admin/profil-aplikasi")
	c.Get("/admin/profil-aplikasi").AssertSee("Saldo VIP-Reseller berhasil disinkronkan", "Rp 250.000")

	// Form profil: validasi field wajib saat dikosongkan tidak menghapus data.
	c.Post("/admin/profil-aplikasi", arvestest.Form{"application_name": "Arvemart", "application_fee": "1000", "logo": "javascript:alert(1)"}).AssertStatus(422).AssertSee("Logo harus URL")
	c.Post("/admin/profil-aplikasi", arvestest.Form{"application_name": "Arvemart", "application_fee": "1000", "no_wa": "0812", "terms_condition": "<p>S&amp;K</p>"}).
		AssertRedirect("/admin/profil-aplikasi")
	if got := models.Profil(ctx); got.ApplicationName != "Arvemart" || got.TermsCondition != "<p>S&amp;K</p>" {
		t.Fatalf("form profil = %+v", got)
	}

	// Profil admin sendiri.
	c.Post("/admin/profile", arvestest.Form{"name": "Admin Baru", "email": "admin@toko.id", "no_hp": "0899", "new_password": "barubaru"}).
		AssertStatus(422).AssertSee("Password saat ini wajib diisi")
	c.Post("/admin/profile", arvestest.Form{"name": "Admin Baru", "email": "admin@toko.id", "no_hp": "0899"}).AssertRedirect("/admin/profile")
	c.Get("/admin/profile").AssertSee("Admin Baru", "Profil berhasil diperbarui")

	// WhatsApp lewat wa-gateway palsu.
	gw := newFakeGateway(t)
	c.Get("/admin/whatsapp").AssertOK().AssertSee("Menunggu scan QR", "/admin/whatsapp/qr.png", "Pembayaran diterima &lt;b&gt;x&lt;/b&gt;", "20/menit")
	qr := c.Get("/admin/whatsapp/qr.png").AssertOK()
	if qr.Header.Get("Content-Type") != "image/png" || qr.Body != string(pngBytes) {
		t.Fatal("QR tidak diteruskan")
	}
	c.Post("/admin/whatsapp/pairing", arvestest.Form{"phone": "0811 2222 333"}).AssertRedirect("/admin/whatsapp")
	c.Get("/admin/whatsapp").AssertSee("Pairing code: ABCD1234")
	c.Post("/admin/whatsapp/send", arvestest.Form{"to": "08123", "text": "halo"}).AssertRedirect("/admin/whatsapp")
	c.Post("/admin/whatsapp/logout", nil).AssertRedirect("/admin/whatsapp")
	gw.mu.Lock()
	if gw.pairing != "628112222333" || len(gw.sent) != 1 || gw.sent[0]["to"] != "628123" || gw.sent[0]["text"] != "halo" || gw.logout != 1 {
		t.Fatalf("gateway = %+v", gw)
	}
	gw.state = "open"
	gw.mu.Unlock()
	c.Get("/admin/whatsapp").AssertSee("Terhubung", "628111")
	c.Get("/admin/whatsapp/qr.png").AssertStatus(404)
	t.Setenv("WA_GATEWAY_URL", "")
	c.Get("/admin/whatsapp").AssertSee("WA_GATEWAY_URL dan WA_GATEWAY_KEY belum diisi")
}

// Harga custom: tercatat sebagai harga jual, untung dihitung darinya, dan
// kiriman toko tidak bisa mengisinya.
func TestAdminTopupHargaCustom(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	c, _ := adminClient(t, e)

	form := arvestest.Form{"field1": "123", "field2": "456", "product_id": fmt.Sprint(s.diamond.ID), "customer_name": "Budi", "agree": "1"}
	for _, salah := range []string{"0", "-5", "25000.5", "25,000", "25rb", "1.5"} {
		form["custom_price"] = salah
		c.Post("/admin/topup/mobile-legends", form).AssertStatus(400).AssertSee("Harga custom harus angka")
	}
	form["custom_price"] = "25.000"
	r := c.Post("/admin/topup/mobile-legends", form)
	if r.Code != 303 {
		t.Fatalf("topup = %d %s", r.Code, r.Body)
	}
	orderID := strings.TrimPrefix(r.Header.Get("Location"), "/admin/transaction/")
	tr := e.tx(t, orderID)
	fee := tr.ApplicationFee
	if tr.SellingPrice != 25000 || tr.GrossAmount != 25000+fee || tr.Profit == nil || *tr.Profit != 25000-tr.PurchasePrice {
		t.Fatalf("transaksi = %+v", tr)
	}
	log, err := database.For[models.AuditLog](e.app.DB).Where("action", "transaction.create_cash").First(context.Background())
	var isi map[string]any // Postgres menulis ulang JSON, jadi dibaca, bukan dicocokkan teksnya.
	if err != nil || json.Unmarshal([]byte(deref(log.NewData)), &isi) != nil || isi["selling_price"] != float64(25000) || isi["custom_price"] != true {
		t.Fatalf("audit = %s %v", deref(log.NewData), err)
	}

	// Lewat API toko (cash superadmin) custom_price diabaikan.
	res := jsonMap(t, c.JSON("POST", "/api/create-transaction", map[string]any{"payment_type": "cash", "product_id": s.diamond.ID,
		"product_name": "x", "customer_no": "123456", "customer_name": "Budi", "custom_price": 1, "hargaCustom": 1}).AssertOK())
	toko := e.tx(t, res["data"].(map[string]any)["transaction"].(map[string]any)["order_id"].(string))
	if toko.SellingPrice != float64(s.diamond.SellingPrice) {
		t.Fatalf("harga dari toko dipakai: %+v", toko)
	}
}
