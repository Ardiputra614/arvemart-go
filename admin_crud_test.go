package main

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

func TestAdminCategoriesFaqVouchersCRUD(t *testing.T) {
	e := setupToko(t)
	e.seed(t)
	c, _ := adminClient(t, e)
	ctx := context.Background()

	// Kategori lewat API: bentuk JSON {message, data} seperti Next.
	m := jsonMap(t, c.JSON("POST", "/api/admin/categories", map[string]any{"name": "Voucher Game"}).AssertStatus(201))
	data := m["data"].(map[string]any)
	if m["message"] != "Category berhasil ditambahkan" || data["name"] != "Voucher Game" || data["is_active"] != true || data["id"] == nil {
		t.Fatalf("create category = %v", m)
	}
	id := int64(data["id"].(float64))
	c.JSON("POST", "/api/admin/categories", map[string]any{"name": "Voucher Game"}).AssertStatus(400).AssertSee("sudah ada")
	c.JSON("POST", "/api/admin/categories", map[string]any{}).AssertStatus(400).AssertSee(`"success":false`, "Category name wajib diisi")
	list := jsonMap(t, c.Get("/api/admin/categories").AssertOK())
	if list["message"] != "Berhasil" || len(list["data"].([]any)) != 3 {
		t.Fatalf("list categories = %v", list)
	}
	c.JSON("PUT", fmt.Sprintf("/api/admin/categories/%d", id), map[string]any{"is_active": "0"}).AssertOK().AssertSee(`"is_active":false`, "Category berhasil diperbarui")
	c.JSON("PUT", fmt.Sprintf("/api/admin/categories/%d", id), map[string]any{}).AssertStatus(400).AssertSee("Tidak ada data untuk diperbarui")
	c.JSON("PUT", "/api/admin/categories/99999", map[string]any{"name": "x"}).AssertStatus(404).AssertSee("Category tidak ditemukan")
	c.JSON("DELETE", fmt.Sprintf("/api/admin/categories/%d", id), nil).AssertOK().AssertSee("Category berhasil dihapus").AssertDontSee(`"data"`)
	if n, _ := database.For[models.Category](e.app.DB).OnlyTrashed().Count(ctx); n != 1 {
		t.Fatal("kategori harus soft delete")
	}

	// Kategori lewat ARVES Panel.
	c.Post("/admin/categories", arvestest.Form{"name": "Pulsa", "is_active": "1"}).AssertRedirect("/admin/categories")
	c.Get("/admin/categories").AssertSee("Pulsa", "Kategori disimpan", "Layanan")
	c.Post("/admin/categories", arvestest.Form{"name": ""}).AssertStatus(422).AssertSee("wajib diisi")
	c.Post("/admin/categories", arvestest.Form{"name": "Pulsa"}).AssertStatus(422).AssertSee("sudah dipakai kategori lain")
	pulsa, _ := database.For[models.Category](e.app.DB).Where("name", "Pulsa").First(ctx)
	c.Post(fmt.Sprintf("/admin/categories/%d", pulsa.ID), arvestest.Form{"name": "Pulsa & Data", "is_active": ""}).AssertRedirect("/admin/categories")
	pulsa, _ = database.For[models.Category](e.app.DB).Find(ctx, pulsa.ID)
	if pulsa.Name != "Pulsa & Data" || pulsa.IsActive {
		t.Fatalf("form edit = %+v", pulsa)
	}
	c.Post(fmt.Sprintf("/admin/categories/%d/delete", pulsa.ID), nil).AssertRedirect("/admin/categories")
	c.Get("/admin/categories?trashed=only").AssertSee("Pulsa &amp; Data", "Pulihkan")

	// Kategori terhapus bernama sama tidak menghalangi yang baru diubah.
	c.Post("/admin/categories", arvestest.Form{"name": "Pulsa & Data", "is_active": "1"}).AssertRedirect("/admin/categories")
	baru, _ := database.For[models.Category](e.app.DB).Where("name", "Pulsa & Data").First(ctx)
	c.Post(fmt.Sprintf("/admin/categories/%d", baru.ID), arvestest.Form{"name": "Pulsa & Data", "is_active": ""}).AssertRedirect("/admin/categories")
	if baru, _ = database.For[models.Category](e.app.DB).Find(ctx, baru.ID); baru.IsActive {
		t.Fatal("kategori tidak bisa dinonaktifkan")
	}

	// FAQ: validasi 422 dengan errors, urutan, hapus permanen.
	c.JSON("POST", "/api/admin/faq", map[string]any{"question": ""}).AssertStatus(422).AssertSee(`"code":"VALIDATION_ERROR"`, `"question":"Pertanyaan wajib diisi"`, `"answer":"Jawaban wajib diisi"`)
	f := jsonMap(t, c.JSON("POST", "/api/admin/faq", map[string]any{"question": "Berapa lama?", "answer": "<p>1 menit</p>", "order": 2}).AssertStatus(201))["data"].(map[string]any)
	fid := int(f["id"].(float64))
	c.Post("/admin/faq", arvestest.Form{"question": "Aman?", "answer": "Ya", "order": "1"}).AssertRedirect("/admin/faq")
	faqs := jsonMap(t, c.Get("/api/admin/faq"))["data"].([]any)
	if len(faqs) != 2 || faqs[0].(map[string]any)["question"] != "Aman?" {
		t.Fatalf("urutan FAQ = %v", faqs)
	}
	c.JSON("PUT", fmt.Sprintf("/api/admin/faq/%d", fid), map[string]any{"answer": ""}).AssertStatus(422)
	c.JSON("PUT", fmt.Sprintf("/api/admin/faq/%d", fid), map[string]any{"order": 9}).AssertOK().AssertSee(`"order":9`)
	c.JSON("DELETE", fmt.Sprintf("/api/admin/faq/%d", fid), nil).AssertOK().AssertSee("FAQ berhasil dihapus")
	if n, _ := database.For[models.Faq](e.app.DB).Count(ctx); n != 1 {
		t.Fatal("FAQ tidak terhapus")
	}

	// Voucher: kode jadi huruf besar, validasi tanggal dan persen.
	c.JSON("POST", "/api/admin/vouchers", map[string]any{"code": "x", "discount_type": "percentage", "discount_value": 150, "max_uses": 0,
		"valid_from": "2026-12-01", "valid_until": "2026-11-01"}).AssertStatus(422).
		AssertSee("Diskon persen maksimal 100", "Max pakai minimal 1", "Tanggal berakhir harus setelah tanggal mulai")
	v := jsonMap(t, c.JSON("POST", "/api/admin/vouchers", map[string]any{"code": "hemat10", "discount_type": "percentage", "discount_value": 10,
		"max_uses": 5, "min_purchase": 10000, "valid_from": "2026-12-01", "valid_until": "2099-12-31", "is_active": true}).AssertStatus(201))["data"].(map[string]any)
	if v["code"] != "HEMAT10" || v["discount_value"].(float64) != 10 || !strings.HasPrefix(v["valid_from"].(string), "2026-11-30T17:00:00") {
		t.Fatalf("voucher = %v", v)
	}
	c.JSON("POST", "/api/admin/vouchers", map[string]any{"code": "HEMAT10", "discount_type": "fixed", "discount_value": 1, "max_uses": 1,
		"valid_from": "2026-12-01", "valid_until": "2099-12-31"}).AssertStatus(422).AssertSee("Kode voucher sudah dipakai")
	vid := int(v["id"].(float64))
	c.JSON("PUT", fmt.Sprintf("/api/admin/vouchers/%d", vid), map[string]any{"discount_value": 200}).AssertStatus(422)
	// Form panel: isian sama dengan API, tanggal tengah malam WIB tetap sama.
	c.Get(fmt.Sprintf("/admin/vouchers/%d/edit", vid)).AssertSee(`value="2026-12-01"`, `value="2099-12-31"`, `value="10000"`)
	c.Post("/admin/vouchers", arvestest.Form{"code": "hemat10", "discount_type": "percentage", "discount_value": "150", "max_uses": "0",
		"valid_from": "2026-12-01", "valid_until": "2026-11-01"}).AssertStatus(422).
		AssertSee("Kode voucher sudah dipakai", "Diskon persen maksimal 100", "Max pakai minimal 1", "Tanggal berakhir harus setelah tanggal mulai")
	c.Post("/admin/vouchers", arvestest.Form{"code": "X", "discount_type": "fixed", "discount_value": "2.000", "max_uses": "1",
		"valid_from": "2026-12-01", "valid_until": "2099-01-01"}).AssertStatus(422).AssertSee("tulis tanpa titik")
	c.Post(fmt.Sprintf("/admin/vouchers/%d", vid), arvestest.Form{"code": "hemat20", "discount_type": "fixed", "discount_value": "2000",
		"min_purchase": "15.000", "max_uses": "3", "valid_from": "2026-12-01", "valid_until": "2099-01-01", "is_active": "1"}).AssertRedirect("/admin/vouchers")
	got, _ := database.For[models.Voucher](e.app.DB).Find(ctx, vid)
	if got.Code != "HEMAT20" || got.DiscountType != "fixed" || got.MaxUses != 3 || got.MinPurchase != 15000 ||
		got.ValidFrom.UTC().Format("2006-01-02 15:04") != "2026-11-30 17:00" {
		t.Fatalf("voucher form = %+v", got)
	}
	c.Get("/admin/vouchers").AssertSee("HEMAT20", "Rp 2.000", "15.000", "2026-12-01")
	c.JSON("DELETE", fmt.Sprintf("/api/admin/vouchers/%d", vid), nil).AssertOK()
	if n, _ := database.For[models.Voucher](e.app.DB).Count(ctx); n != 0 {
		t.Fatal("voucher tidak terhapus")
	}
}

func TestAdminProvidersAndPaymentMethods(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	c, _ := adminClient(t, e)
	ctx := context.Background()

	list := jsonMap(t, c.Get("/api/admin/providers").AssertOK())["data"].([]any)
	if len(list) == 0 {
		t.Fatal("provider bawaan kosong")
	}
	vip := list[0].(map[string]any)
	c.JSON("POST", "/api/admin/providers", map[string]any{"name": "lain", "display_name": "", "api_url": ""}).AssertStatus(422).
		AssertSee("name harus salah satu dari: vipreseller, digiflazz", "Display name wajib diisi", "API URL wajib diisi")
	c.JSON("POST", "/api/admin/providers", map[string]any{"name": vip["name"], "display_name": "X", "api_url": "https://x"}).AssertStatus(409)
	pid := int(vip["id"].(float64))
	r := jsonMap(t, c.JSON("PUT", fmt.Sprintf("/api/admin/providers/%d", pid), map[string]any{"name": vip["name"], "display_name": "VIP Baru",
		"api_url": "https://vip-reseller.co.id/api", "config": map[string]any{"timeout": 30}}).AssertOK())
	if d := r["data"].(map[string]any); d["display_name"] != "VIP Baru" || d["config"].(map[string]any)["timeout"].(float64) != 30 {
		t.Fatalf("update provider = %v", r)
	}
	r = jsonMap(t, c.JSON("PATCH", fmt.Sprintf("/api/admin/providers/%d/toggle", pid), nil).AssertOK())
	if r["message"] != "Provider dinonaktifkan" || r["data"].(map[string]any)["is_active"] != false {
		t.Fatalf("toggle = %v", r)
	}
	c.Post(fmt.Sprintf("/admin/providers/%d", pid), arvestest.Form{"name": "vipreseller", "display_name": "VIP", "api_url": "https://x.test/api", "config": "{bukan json"}).
		AssertStatus(422).AssertSee("harus objek JSON")
	c.Post(fmt.Sprintf("/admin/providers/%d", pid), arvestest.Form{"name": fmt.Sprint(vip["name"]), "display_name": "VIP", "api_url": "https://x.test/api", "config": "", "is_active": "1"}).
		AssertRedirect("/admin/providers")
	if p, _ := database.For[models.Provider](e.app.DB).Find(ctx, int64(pid)); !p.IsActive || p.DisplayName != "VIP" || deref(p.Config) != "{}" {
		t.Fatalf("provider = %+v", p)
	}
	// Provider dipakai transaksi lama: panel tidak menghapusnya.
	c.Post(fmt.Sprintf("/admin/providers/%d/delete", pid), nil).AssertStatus(403)
	c.Get("/admin/providers").AssertSee("VIP").AssertDontSee("Hapus data ini?")

	// Metode bayar: tipe/fee divalidasi, hapus = nonaktif.
	c.JSON("POST", "/api/admin/payment-method", map[string]any{"name": "OVO", "code": "ovo", "type": "pulsa"}).AssertStatus(422).AssertSee("Type harus salah satu dari")
	m := jsonMap(t, c.JSON("POST", "/api/admin/payment-method", map[string]any{"name": "OVO", "code": "ovo", "type": "ewallet", "fee_type": "mixed",
		"nominal_fee": 500, "percentage_fee": 1.5, "sort_order": 5}).AssertStatus(201))["data"].(map[string]any)
	if m["fee_type"] != "mixed" || m["percentage_fee"].(float64) != 1.5 || m["is_active"] != true {
		t.Fatalf("payment method = %v", m)
	}
	mid := int(m["id"].(float64))
	c.JSON("PUT", fmt.Sprintf("/api/admin/payment-method/%d", mid), map[string]any{"is_active": ""}).AssertOK().AssertSee(`"is_active":false`)
	c.JSON("DELETE", fmt.Sprintf("/api/admin/payment-method/%d", s.va.ID), nil).AssertOK().AssertSee("Payment method dinonaktifkan")
	va, _ := database.For[models.PaymentMethod](e.app.DB).Find(ctx, s.va.ID)
	if va.IsActive {
		t.Fatal("metode bayar harus dinonaktifkan")
	}
	all := jsonMap(t, c.Get("/api/admin/payment-method"))["data"].([]any)
	// Baris ke-7 adalah kartu internasional dari migrasi (sort_order 900).
	if len(all) != 7 || all[0].(map[string]any)["code"] != "mandiri" || all[5].(map[string]any)["code"] != "ovo" || all[6].(map[string]any)["code"] != "card_intl" {
		t.Fatalf("urutan metode bayar = %d", len(all))
	}
}

func TestAdminUsersAndAuditLog(t *testing.T) {
	e := setupToko(t)
	c, me := adminClient(t, e)
	ctx := context.Background()

	r := c.Get("/api/admin/users").AssertOK().AssertDontSee("password", "$2a$")
	if !strings.HasPrefix(strings.TrimSpace(r.Body), "[") {
		t.Fatalf("GET users harus array langsung: %s", r.Body)
	}
	c.JSON("POST", "/api/admin/users", map[string]any{"name": "", "email": "salah", "no_hp": "", "password": "123", "role": "raja"}).AssertStatus(422).
		AssertSee("Nama wajib diisi", "Format email tidak valid", "Nomor HP wajib diisi", "Password minimal 8 karakter", "Role harus salah satu dari")
	u := jsonMap(t, c.JSON("POST", "/api/admin/users", map[string]any{"name": "Rina", "email": "Rina@Toko.id", "no_hp": "0811", "password": "rahasia9", "role": "reseller"}).
		AssertStatus(201).AssertDontSee("password"))["data"].(map[string]any)
	if u["email"] != "rina@toko.id" || u["is_active"] != true || u["email_verified"] != false || u["role"] != "reseller" {
		t.Fatalf("user baru = %v", u)
	}
	uid := int64(u["id"].(float64))
	c.JSON("POST", "/api/admin/users", map[string]any{"name": "R", "email": "rina@toko.id", "no_hp": "1", "password": "rahasia9"}).AssertStatus(422).AssertSee("Email sudah terdaftar")
	c.JSON("PUT", fmt.Sprintf("/api/admin/users/%d", uid), map[string]any{"role": "superadmin", "email_verified": true, "password": "barubaru"}).AssertOK()
	// Akun sendiri tidak bisa diturunkan, dinonaktifkan atau dihapus.
	c.JSON("PUT", fmt.Sprintf("/api/admin/users/%d", me.ID), map[string]any{"role": "user"}).AssertStatus(422)
	c.JSON("PUT", fmt.Sprintf("/api/admin/users/%d", me.ID), map[string]any{"is_active": false}).AssertStatus(422)
	c.JSON("DELETE", fmt.Sprintf("/api/admin/users/%d", me.ID), nil).AssertStatus(400)
	c.JSON("DELETE", fmt.Sprintf("/api/admin/users/%d", uid), nil).AssertOK().AssertSee("User berhasil dihapus")
	if _, err := models.Users().Find(ctx, uid); !database.IsNotFound(err) {
		t.Fatal("user harus soft delete")
	}

	// Form halaman.
	c.Post("/admin/users", arvestest.Form{"name": "Sari", "email": "sari@toko.id", "no_hp": "0812", "role": "user", "password": "rahasia7", "is_active": "1"}).AssertRedirect("/admin/users")
	sari, err := models.Users().Where("email", "sari@toko.id").First(ctx)
	if err != nil || !sari.IsActive {
		t.Fatalf("form user = %+v %v", sari, err)
	}
	c.Post(fmt.Sprintf("/admin/users/%d", sari.ID), arvestest.Form{"name": "Sari", "email": "sari@toko.id", "no_hp": "0812", "role": "user", "password": "", "is_active": "0", "email_verified": "1"}).AssertRedirect("/admin/users")
	sari, _ = models.Users().Find(ctx, sari.ID)
	if sari.IsActive || !sari.EmailVerified {
		t.Fatalf("form edit user = %+v", sari)
	}

	logs, err := database.For[models.AuditLog](e.app.DB).OrderBy("id").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for _, l := range logs {
		actions = append(actions, l.Action)
		if l.UserID == nil || *l.UserID != me.ID || deref(l.UserRole) != "superadmin" || l.TargetType != "user" {
			t.Fatalf("audit log = %+v", l)
		}
		if strings.Contains(deref(l.NewData)+deref(l.OldData), "password") {
			t.Fatal("audit log menyimpan password")
		}
	}
	if strings.Join(actions, ",") != "user.create,user.update,user.delete,user.create,user.update" {
		t.Fatalf("audit = %v", actions)
	}
	if logs[0].Metadata == nil || !strings.Contains(*logs[0].Metadata, "createdByRole") || !strings.Contains(strings.ReplaceAll(deref(logs[1].OldData), " ", ""), `"role":"reseller"`) {
		t.Fatalf("isi audit = %+v", logs[:2])
	}
}
