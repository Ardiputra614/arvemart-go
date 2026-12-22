package ipaymu

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSignAndVerify(t *testing.T) {
	body := []byte(`{"amount":1000}`)
	sum := sha256.Sum256(body)
	m := hmac.New(sha256.New, []byte("KEY"))
	m.Write([]byte("POST:VA:" + hex.EncodeToString(sum[:]) + ":KEY"))
	if Sign("VA", "KEY", body) != hex.EncodeToString(m.Sum(nil)) {
		t.Fatal("Sign tidak sesuai rumus iPaymu v2")
	}
	sig := CallbackSignature("POST", "VA", "KEY", body)
	if !VerifyCallback("VA", "KEY", body, sig) || !VerifyCallback("VA", "KEY", body, strings.ToUpper(sig)) {
		t.Fatal("tanda tangan benar ditolak")
	}
	for _, bad := range []string{"", "abc", CallbackSignature("POST", "VA", "LAIN", body)} {
		if VerifyCallback("VA", "KEY", body, bad) {
			t.Fatalf("tanda tangan salah diterima: %q", bad)
		}
	}
	if VerifyCallback("", "", body, CallbackSignature("POST", "", "", body)) {
		t.Fatal("kredensial kosong harus selalu ditolak")
	}
}

func TestHelpers(t *testing.T) {
	for code, want := range map[int]string{1: "settlement", 6: "settlement", 0: "pending", 7: "pending", -2: "expired",
		2: "failed", 3: "failed", 4: "failed", 5: "failed", StatusUnknown: "pending"} {
		if got := MapStatus(code, "berhasil"); got != want {
			t.Errorf("MapStatus(%d) = %q, ingin %q", code, got, want)
		}
	}
	// Status dari isi callback tidak dipercaya untuk menandai lunas.
	if MapStatus(StatusUnknown, "berhasil") == "settlement" {
		t.Fatal("callback berhasil tanpa konfirmasi dianggap lunas")
	}
	for in, want := range map[string]string{"0812": "62812", "62812": "62812", "+62812": "62812", "812": "62812", "": "6281234567890"} {
		if got := Phone(in); got != want {
			t.Errorf("Phone(%q) = %q", in, got)
		}
	}
	if Channel("bca") != "bca" || Channel("evil") != "" {
		t.Fatal("Channel salah")
	}
	wib := time.FixedZone("WIB", 7*3600)
	if got := ParseExpiry("2026-12-20 17:00:00", wib); got == nil || !got.Equal(time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("ParseExpiry = %v", got)
	}
	if ParseExpiry("", wib) != nil || ParseExpiry("besok", wib) != nil {
		t.Fatal("ParseExpiry harus nil untuk nilai kosong/rusak")
	}
	if (Data{"a": 12.6, "b": "x"}).String("a") != "13" || (Data{}).String("a") != "" {
		t.Fatal("Data.String salah")
	}
}

func TestFromEnvBaseURL(t *testing.T) {
	t.Setenv("IPAYMU_BASE_URL", "")
	t.Setenv("IPAYMU_SANDBOX", "")
	t.Setenv("APP_ENV", "production")
	if FromEnv().BaseURL != ProductionURL {
		t.Fatal("production harus memakai URL production")
	}
	t.Setenv("IPAYMU_SANDBOX", "true")
	if FromEnv().BaseURL != SandboxURL {
		t.Fatal("IPAYMU_SANDBOX=true harus sandbox")
	}
	t.Setenv("APP_ENV", "local")
	t.Setenv("IPAYMU_SANDBOX", "")
	if FromEnv().BaseURL != SandboxURL {
		t.Fatal("bukan production harus sandbox")
	}
	t.Setenv("IPAYMU_BASE_URL", "http://contoh/")
	if FromEnv().BaseURL != "http://contoh" {
		t.Fatal("IPAYMU_BASE_URL harus dipakai")
	}
}

func TestCallAndCheckStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("va") != "VA" || r.Header.Get("signature") == "" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/transaction":
			_, _ = w.Write([]byte(`{"Status":200,"Data":{"Status":1,"StatusDesc":"Berhasil","ReferenceId":"ORD-1"}}`))
		case "/payment/":
			// endpoint pembuat pembayaran: tidak ada Status transaksi
			_, _ = w.Write([]byte(`{"Status":200,"Data":{"SessionID":"s","Url":"u"}}`))
		case "/gagal":
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"Status":400,"Message":"unauthorized signature"}`))
		default:
			_, _ = w.Write([]byte(`bukan json`))
		}
	}))
	defer srv.Close()
	c := &Client{VA: "VA", APIKey: "KEY", BaseURL: srv.URL, HTTP: srv.Client()}
	st, desc, d, err := c.CheckStatus(context.Background(), "77")
	if err != nil || st != 1 || desc != "Berhasil" || d.String("ReferenceId") != "ORD-1" {
		t.Fatalf("CheckStatus = %d %q %v %v", st, desc, d, err)
	}
	if _, _, _, err := c.CheckStatus(context.Background(), " "); err == nil {
		t.Fatal("trx_id kosong harus ditolak sebelum memanggil iPaymu")
	}
	if _, err := c.Call(context.Background(), "/gagal", nil); err == nil || !strings.Contains(err.Error(), "unauthorized signature") {
		t.Fatalf("error iPaymu = %v", err)
	}
	if _, err := c.Call(context.Background(), "/x", nil); err == nil {
		t.Fatal("jawaban bukan JSON harus error")
	}
	if _, err := (&Client{}).Call(context.Background(), "/x", nil); err != ErrNotConfigured {
		t.Fatal("tanpa kredensial harus ErrNotConfigured")
	}
}
