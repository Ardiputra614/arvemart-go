package vip

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFromEnvAndSign(t *testing.T) {
	t.Setenv("VIP_RESELLER_API_ID", "ID")
	t.Setenv("VIP_RESELLER_API_KEY", "KEY")
	t.Setenv("VIP_RESELLER_SIGN", "")
	t.Setenv("VIP_RESELLER_BASE_URL", "")
	c := FromEnv()
	if c.Sign != MD5("IDKEY") || c.BaseURL != DefaultBaseURL || !c.Configured() {
		t.Fatalf("FromEnv = %+v", c)
	}
	if MD5("abc") != "900150983cd24fb0d6963f7d28e17f72" {
		t.Fatal("MD5 salah")
	}
	t.Setenv("VIP_RESELLER_API_ID", "")
	if FromEnv().Configured() {
		t.Fatal("tanpa API ID harus belum dikonfigurasi")
	}
}

func TestOrderParsing(t *testing.T) {
	r := Response{Data: []byte(`[{"trxid":123,"data":"SN-1","status":"success","count":"60","remain":40}]`)}
	d := r.Order()
	if d.TrxID != "123" || d.Data != "SN-1" || d.Status != "success" || *d.Count != 60 || *d.Remain != 40 {
		t.Fatalf("Order = %+v", d)
	}
	if d := (Response{Data: []byte(`{"trxid":"A","status":"waiting"}`)}).Order(); d.TrxID != "A" || d.Count != nil {
		t.Fatalf("Order objek = %+v", d)
	}
	if Str(12.5) != "12.5" || Str(nil) != "" || Str(true) != "true" {
		t.Fatal("Str salah")
	}
}

func TestPostAndOrder(t *testing.T) {
	var got map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got = map[string]string{"path": r.URL.Path}
		for k := range r.PostForm {
			got[k] = r.PostForm.Get(k)
		}
		if r.URL.Path == "/rusak" {
			_, _ = w.Write([]byte("<html>"))
			return
		}
		_, _ = w.Write([]byte(`{"result":true,"data":{"trxid":"T1","status":"waiting"}}`))
	}))
	defer srv.Close()
	c := &Client{APIID: "ID", APIKey: "KEY", Sign: MD5("IDKEY"), BaseURL: srv.URL, HTTP: srv.Client()}
	res, err := c.Order(context.Background(), "socialmedia", "S1", "akun", "", 150)
	if err != nil || !res.Result || res.Order().TrxID != "T1" {
		t.Fatalf("Order = %+v %v", res, err)
	}
	if got["path"] != "/social-media" || got["key"] != "KEY" || got["sign"] != MD5("IDKEY") || got["service"] != "S1" || got["data"] != "akun" || got["data_no"] != "akun" || got["quantity"] != "150" {
		t.Fatalf("form = %v", got)
	}
	if _, err := c.Order(context.Background(), "prepaid", "ML", "1", "", 1); err != nil || got["path"] != "/prepaid" || got["data_no"] != "1" {
		t.Fatalf("prepaid form = %v %v", got, err)
	}
	if _, err := c.Post(context.Background(), "/rusak", nil); err == nil {
		t.Fatal("jawaban bukan JSON harus error")
	}
}

func TestOnlyIPv4(t *testing.T) {
	var from string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		from = r.RemoteAddr
		_, _ = w.Write([]byte(`{"result":true}`))
	}))
	defer srv.Close() // 127.0.0.1
	t.Setenv("VIP_RESELLER_BASE_URL", srv.URL)
	if _, err := FromEnv().Post(context.Background(), "/profile", nil); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(from, "127.0.0.1:") {
		t.Fatalf("alamat pengirim = %s", from)
	}

	// Alamat IPv6 harus ditolak sebelum dihubungi, juga di mesin tanpa IPv6.
	t.Setenv("VIP_RESELLER_BASE_URL", "http://[::1]:9")
	_, err := FromEnv().Post(context.Background(), "/profile", nil)
	var addr *net.AddrError
	if !errors.As(err, &addr) || !NotSent(err) {
		t.Fatalf("IPv6 harus ditolak sebelum terkirim, err = %v", err)
	}
}
