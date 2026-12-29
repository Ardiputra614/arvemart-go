package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/packages/fcm"

	"arvemart-go/app/models"
	"arvemart-go/app/services/push"
)

// fakeGoogle menggantikan server Google dan mencatat notifikasi terkirim.
func fakeGoogle(t *testing.T) *[]map[string]any {
	t.Helper()
	var mu sync.Mutex
	sent := []map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			_, _ = io.WriteString(w, `{"access_token":"akses","expires_in":3600}`)
			return
		}
		var body struct {
			Message map[string]any `json:"message"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		sent = append(sent, body.Message)
		mu.Unlock()
		_, _ = io.WriteString(w, `{}`)
	}))
	t.Cleanup(srv.Close)
	oldToken, oldAPI := fcm.TokenURL, fcm.API
	fcm.TokenURL, fcm.API = srv.URL+"/token", srv.URL
	t.Cleanup(func() { fcm.TokenURL, fcm.API = oldToken, oldAPI })
	return &sent
}

func firebaseFiles(t *testing.T, pkg string) (google, account []byte) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	account, _ = json.Marshal(map[string]string{"type": "service_account", "project_id": "toko-uji", "client_email": "p@toko-uji.iam.gserviceaccount.com",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))})
	google = []byte(`{"project_info":{"project_number":"123","project_id":"toko-uji"},"client":[{"client_info":{"mobilesdk_app_id":"1:123:android:abc",` +
		`"android_client_info":{"package_name":"` + pkg + `"}},"api_key":[{"current_key":"AIza-uji"}]}]}`)
	return google, account
}

func titles(sent []map[string]any) string {
	var out []string
	for _, m := range sent {
		out = append(out, m["notification"].(map[string]any)["title"].(string))
	}
	return strings.Join(out, " | ")
}

func TestPushNotifikasiHP(t *testing.T) {
	sent := fakeGoogle(t)
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	web, _ := adminClient(t, e)
	token := csrfToken(t, web)

	web.Get("/admin/notifikasi-hp").AssertOK().AssertSee("Belum tersambung", push.PackageName)
	upload := func(google, account []byte, password string) *arvestest.Response {
		return multipartReq(t, web, "POST", "/admin/notifikasi-hp", map[string]string{"_token": token, "password": password, "saldo_min": "100000"},
			map[string][]byte{"google_services": google, "service_account": account}, false)
	}
	g, a := firebaseFiles(t, push.PackageName)
	upload(g, a, "salah").AssertStatus(303)
	bad, _ := firebaseFiles(t, "com.lain")
	upload(bad, a, "rahasia1").AssertStatus(303)
	web.Get("/admin/notifikasi-hp").AssertSee("Belum tersambung", "nama paket")
	upload(g, a, "rahasia1").AssertStatus(303)
	web.Get("/admin/notifikasi-hp").AssertSee("Tersambung: toko-uji").AssertDontSee("PRIVATE KEY")
	st, ok, err := push.New(e.app).Settings(ctx)
	if err != nil || !ok || strings.Contains(st.Credentials, "PRIVATE") {
		t.Fatal("kredensial harus terenkripsi", ok, err)
	}

	makeAdmin(t, e, "hp@toko.id")
	tok := appToken(t, e, "hp@toko.id")
	c := appClient(t, e, tok)
	c.Get("/api/app/push").AssertOK().AssertSee(`"aktif":true`, "AIza-uji").AssertDontSee("PRIVATE")
	c.JSON("POST", "/api/app/push", map[string]any{"token": "pendek"}).AssertStatus(400)
	c.JSON("POST", "/api/app/push", map[string]any{"token": "fcm-token-hp-satu-1234567890", "gagal": false}).AssertOK()
	c.Get("/api/app/push").AssertOK().AssertSee(`"gagal":false`)

	svc := push.New(e.app)
	run := func() {
		t.Helper()
		if err := svc.Run(ctx); err != nil {
			t.Fatal(err)
		}
	}
	// Saldo awal dicatat saat unggah; turun di bawah batas sekali saja.
	setSaldo := func(v float64) {
		t.Helper()
		if _, err := database.For[models.ProfilAplikasi](e.app.DB).Where("id", ">", 0).Update(ctx, map[string]any{"saldo_vip": v}); err != nil {
			t.Fatal(err)
		}
	}
	setSaldo(50000)
	run()
	run()
	if got := titles(*sent); got != "Saldo VIP menipis" {
		t.Fatal(got)
	}
	setSaldo(900000)
	run()
	paid := e.paidTx(t, s, "123456|1234")
	run()
	run()
	all := titles(*sent)
	if !strings.Contains(all, "Saldo VIP bertambah") || strings.Count(all, "Pesanan baru dibayar") != 1 {
		t.Fatal(all)
	}
	// Jenis yang dimatikan tidak dikirim.
	if _, err := database.For[models.Transaction](e.app.DB).Where("order_id", paid.OrderID).Update(ctx, map[string]any{"digiflazz_status": "failed"}); err != nil {
		t.Fatal(err)
	}
	n := len(*sent)
	run()
	if len(*sent) != n {
		t.Fatal(titles(*sent))
	}

	web.Post("/admin/notifikasi-hp/tes", nil).AssertRedirect("/admin/notifikasi-hp")
	web.Get("/admin/notifikasi-hp").AssertSee("Terkirim ke 1 HP")

	// Saldo AidiPay dipantau hanya selama provider-nya dipakai.
	setSaldoAP := func(v float64) {
		t.Helper()
		if _, err := database.For[models.ProfilAplikasi](e.app.DB).Where("id", ">", 0).Update(ctx, map[string]any{"saldo_aidipay": v}); err != nil {
			t.Fatal(err)
		}
		run()
		run()
	}
	setSaldoAP(1000)
	if got := titles(*sent); strings.Contains(got, "AidiPay") {
		t.Fatal(got)
	}
	t.Setenv("AIDIPAY_API_KEY", "apkey")
	t.Setenv("AIDIPAY_PROJECT_ID", "MC-1")
	if err := database.For[models.Provider](e.app.DB).Create(ctx, &models.Provider{Name: "aidipay", DisplayName: "AidiPay", ApiURL: "https://x.example", IsActive: true}); err != nil {
		t.Fatal(err)
	}
	setSaldoAP(1000)
	setSaldoAP(800000)
	all = titles(*sent)
	if strings.Count(all, "Saldo AidiPay menipis") != 1 || strings.Count(all, "Saldo AidiPay bertambah") != 1 {
		t.Fatal(all)
	}

	// Token aplikasi dicabut: HP tidak dikirimi lagi.
	c.JSON("POST", "/api/app/logout", map[string]any{}).AssertOK()
	if count, err := svc.Count(ctx); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	web.Post("/admin/notifikasi-hp/hapus", arvestest.Form{"password": "rahasia1"}).AssertRedirect("/admin/notifikasi-hp")
	web.Get("/admin/notifikasi-hp").AssertSee("Belum tersambung")
}
