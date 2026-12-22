package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/database/migrate"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
	"arvemart-go/routes"
)

// "/\situs" dan "/<tab>/situs" dibaca browser sebagai situs lain, jadi
// tautan arvemart tidak boleh dialihkan ke sana.
func TestAttackTrailingSlashOpenRedirect(t *testing.T) {
	app, _ := setup(t)
	h := routes.Handler(app)
	for _, p := range []string{"/%5Cevil.test/", "/%09/evil.test/", "/%0A/evil.test/", "/%5C%5Cevil.test/"} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RequestURI = p
		u, err := r.URL.Parse(p)
		if err != nil {
			t.Fatal(err)
		}
		r.URL = u
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if loc := w.Header().Get("Location"); loc != "" {
			t.Errorf("%s dialihkan ke %q", p, loc)
		}
	}
}

// Rute yang bentrok membuat server menolak menyala, tetapi tes memakai
// routes.Handler langsung dan tidak melihatnya.
func TestRoutesHaveNoConflicts(t *testing.T) {
	app, _ := setup(t)
	if err := app.Router.Err(); err != nil {
		t.Fatal(err)
	}
}

func masuk(t *testing.T, c *arvestest.Client, email, password string) {
	t.Helper()
	c.Get("/login")
	c.Post("/login", arvestest.Form{"email": email, "password": password}).AssertRedirect("/")
}

func sudahMasuk(c *arvestest.Client) bool {
	r := c.Get("/profile")
	if r.Code == 303 { // auth.Track mengirim sesi yang dicabut ke halaman yang sama sekali
		r = c.Get("/profile")
	}
	return r.Code == 200
}

// Ganti atau reset password mengeluarkan perangkat lain.
func TestPasswordChangeLogsOutOtherDevices(t *testing.T) {
	app, laptop := setup(t)
	u := makeUser(t, app, "a@b.com", "rahasia1", true, true)
	hp := arvestest.New(t, routes.Handler(app))
	masuk(t, laptop, "a@b.com", "rahasia1")
	masuk(t, hp, "a@b.com", "rahasia1")

	laptop.Get("/profile")
	laptop.Post("/profile", arvestest.Form{"name": "Budi", "no_hp": "0812", "current_password": "rahasia1", "new_password": "rahasia2"}).AssertRedirect("/profile")
	if !sudahMasuk(laptop) {
		t.Fatal("browser yang mengganti password ikut keluar")
	}
	if sudahMasuk(hp) {
		t.Fatal("perangkat lain masih masuk setelah password diganti")
	}

	masuk(t, hp, "a@b.com", "rahasia2")
	hp.Get("/profile")
	hp.JSON("PUT", "/api/me", map[string]any{"current_password": "rahasia2", "new_password": "rahasia3"}).AssertOK()
	if !sudahMasuk(hp) || sudahMasuk(laptop) {
		t.Fatal("ganti password lewat /api/me tidak mengeluarkan perangkat lain")
	}

	row := models.PasswordReset{UserID: u.ID, Token: hash("tok"), ExpiredAt: time.Now().Add(time.Hour)}
	if err := database.For[models.PasswordReset](app.DB).Create(context.Background(), &row); err != nil {
		t.Fatal(err)
	}
	tamu := arvestest.New(t, routes.Handler(app))
	tamu.Get("/reset-password?token=tok")
	tamu.Post("/reset-password", arvestest.Form{"token": "tok", "password": "rahasia4", "password_confirmation": "rahasia4"}).AssertRedirect("/login")
	if sudahMasuk(hp) {
		t.Fatal("sesi lama masih berlaku setelah reset password")
	}
}

// Salinan cookie tidak bisa dipakai lagi setelah logout, dan akun yang
// dinonaktifkan atau dihapus langsung keluar (dulu /history galat 500).
func TestDisabledAndDeletedUsersLoseAccess(t *testing.T) {
	app, _ := setup(t)
	ctx := context.Background()
	for name, change := range map[string]func(id int64) error{
		"nonaktif": func(id int64) error {
			_, err := models.Users().Where("id", id).Update(ctx, map[string]any{"is_active": false})
			return err
		},
		"dihapus": func(id int64) error { _, err := models.Users().Where("id", id).Delete(ctx); return err },
	} {
		u := makeUser(t, app, name+"@b.com", "rahasia1", true, true)
		c := arvestest.New(t, routes.Handler(app))
		masuk(t, c, name+"@b.com", "rahasia1")
		c.Get("/history").AssertOK()
		if err := change(u.ID); err != nil {
			t.Fatal(err)
		}
		c.Get("/api/me").AssertStatus(401)
		c.Get("/history").AssertRedirect("/login")
		c.Get("/login").AssertOK()
	}
}

func TestPasswordLengthHasAMessage(t *testing.T) {
	_, c := setup(t)
	for _, p := range []string{strings.Repeat("a", 73), "pendek1"} {
		c.Get("/register")
		c.Post("/register", arvestest.Form{"name": "A", "email": "p@b.com", "no_hp": "08", "password": p}).AssertStatus(303)
		if n, _ := models.Users().Count(context.Background()); n != 0 {
			t.Fatalf("password %d karakter diterima", len(p))
		}
	}
}

// Jawaban VIP hilang: pesanan mungkin sudah diterima, jadi tidak pernah
// dikirim ulang otomatis. Admin diberi tahu lalu mencatat nomor transaksinya.
func TestLostVIPAnswerIsNotOrderedTwice(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	e.vip.onOrder = func() { panic(http.ErrAbortHandler) } // VIP memproses, koneksi putus
	tr := e.paidTx(t, s, "888")
	if deref(tr.LastErrorCode) != toko.CodeVIPCheck || tr.NextRetryAt != nil || tr.SaldoDebitedAt == nil || tr.DigiflazzStatus != "pending" {
		t.Fatalf("setelah jawaban hilang: %+v", tr)
	}
	calls := 0
	e.vip.mu.Lock()
	e.vip.onOrder = func() { calls++ }
	e.vip.mu.Unlock()
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		_ = e.svc.ProcessTopup(ctx, tr.ID)
		_ = e.svc.RunDueRetries(ctx)
		_ = e.svc.CheckPendingStatus(ctx)
	}
	e.svc.Wait()
	if calls != 0 || len(e.later) != 0 {
		t.Fatalf("pesanan dikirim ulang %d kali, dijadwalkan %d", calls, len(e.later))
	}
	if len(e.wa.find("Cek riwayat di VIP-Reseller")) == 0 {
		t.Fatal("admin tidak diberi tahu")
	}
	// pembeli tidak bisa memicu pengiriman ulang
	e.c.JSON("POST", "/api/transaction/"+tr.OrderID+"/retry-with-number", map[string]any{"customer_no": "1"})
	if calls != 0 {
		t.Fatal("pembeli bisa mengirim ulang")
	}

	c, _ := adminClient(t, e)
	c.Get("/admin/transaction/" + tr.OrderID).AssertOK().AssertSee("Cek pesanan ini di VIP-Reseller")
	c.Post("/admin/transaction/"+tr.OrderID+"/confirm-provider", arvestest.Form{"provider_trx_id": "VIP-77"}).AssertRedirect("/admin/transaction/" + tr.OrderID)
	got := e.tx(t, tr.OrderID)
	if deref(got.ProviderTrxID) != "VIP-77" || deref(got.LastErrorCode) != toko.CodeVIPPending || calls != 0 {
		t.Fatalf("setelah dicatat: %+v", got)
	}
}

// Admin yang sudah mengecek bahwa pesanan belum masuk bisa mengirim ulang.
func TestAdminCanResendAfterCheck(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	e.vip.onOrder = func() { panic(http.ErrAbortHandler) }
	tr := e.paidTx(t, s, "888")
	e.vip.mu.Lock()
	e.vip.onOrder = nil
	e.vip.mu.Unlock()
	c, _ := adminClient(t, e)
	c.Post("/admin/monitor/"+tr.OrderID+"/force", arvestest.Form{}).AssertStatus(303)
	if got := e.tx(t, tr.OrderID); deref(got.ProviderTrxID) != "VIP-1" || e.vip.orderCount() != 1 {
		t.Fatalf("retry admin: %+v (order %d)", got, e.vip.orderCount())
	}
}

// Aplikasi mati saat pesanan dikirim: setelah menyala, admin diminta mengecek.
func TestInterruptedOrderAsksAdmin(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	tr := e.paidTx(t, s, "888")
	ctx := context.Background()
	if _, err := e.svc.Transactions().Where("id", tr.ID).Update(ctx, map[string]any{"provider_trx_id": nil,
		"last_error_code": toko.CodeVIPCheck, "status_message": "Mengirim pesanan ke provider...", "next_retry_at": nil,
		"digiflazz_sent_at": time.Now().UTC().Add(-10 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	n := e.vip.orderCount()
	if err := e.svc.CheckPendingStatus(ctx); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	if e.vip.orderCount() != n || len(e.wa.find("Cek riwayat di VIP-Reseller")) != 1 {
		t.Fatalf("order %d -> %d, pesan %d", n, e.vip.orderCount(), len(e.wa.find("Cek riwayat di VIP-Reseller")))
	}
	_ = e.svc.CheckPendingStatus(ctx) // tidak diberi tahu berulang
	e.svc.Wait()
	if len(e.wa.find("Cek riwayat di VIP-Reseller")) != 1 {
		t.Fatal("admin diberi tahu berulang")
	}
}

// VIP benar-benar tidak terhubung: pesanan pasti belum masuk, jadi boleh
// dicoba lagi otomatis.
func TestVIPDownIsRetried(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	e.vip.srv.Close()
	tr := e.paidTx(t, s, "888")
	if deref(tr.LastErrorCode) != "VIP_ERROR" || tr.NextRetryAt == nil || tr.RetryCount != 1 {
		t.Fatalf("VIP mati: %+v", tr)
	}
}

// Data yang sudah digeser perintah lama waktu:utc ditandai untuk time:utc.
func TestOldUTCFlagIsCarriedOver(t *testing.T) {
	app, _ := setup(t)
	ctx := context.Background()
	for _, q := range []string{
		"CREATE TABLE app_flags (name VARCHAR(100) PRIMARY KEY, done_at VARCHAR(40) NOT NULL)",
		"INSERT INTO app_flags (name, done_at) VALUES ('waktu_utc', '2026-12-20T00:00:00Z')",
		"DELETE FROM migrations WHERE name = '2026_12_23_000001_tanda_waktu_utc'",
	} {
		if _, err := app.DB.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = app.DB.Exec(ctx, "DROP TABLE app_flags")
		_, _ = app.DB.Exec(ctx, "DROP TABLE arves_flags")
	})
	if _, err := migrate.Up(ctx, app.DB); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := app.DB.SQL().QueryRowContext(ctx, "SELECT COUNT(*) FROM arves_flags WHERE name = 'utc_times'").Scan(&n); err != nil || n != 1 {
		t.Fatalf("tanda %d, %v", n, err)
	}
}
