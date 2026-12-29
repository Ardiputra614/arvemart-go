package gopaygames

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestChecker(t *testing.T) {
	calls, status, last := 0, 201, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		calls, last = calls+1, r.URL.Path+" "+string(raw)
		w.WriteHeader(status)
		switch {
		case status == 201 && strings.Contains(last, `"userId":"404"`):
			_, _ = w.Write([]byte(`{"message":"Success","data":{"username":"404"}}`))
		case status == 201:
			_, _ = w.Write([]byte(`{"message":"Success","data":{"countryOrigin":"id","username":"Budi+Santoso"}}`))
		case status == 404:
			_, _ = w.Write([]byte(`{"statusCode":404,"message":"Invalid User Account: not recognized","error":"Not Found"}`))
		}
	}))
	defer srv.Close()
	t.Setenv("GOPAY_GAMES_URL", srv.URL)
	now := time.Unix(1_800_000_000, 0)
	c := New()
	c.Now = func() time.Time { return now }
	ctx := context.Background()
	check := func(id string) error {
		_, err := c.Check(ctx, "MOBILE_LEGENDS", id, "2000")
		return err
	}

	for range 2 {
		a, err := c.Check(ctx, "MOBILE_LEGENDS", "1", "2000")
		if err != nil || a.Name != "Budi Santoso" || a.Country != "ID" {
			t.Fatalf("sukses: %+v %v", a, err)
		}
	}
	if calls != 1 || last != `/games/v1/order/user-account {"code":"MOBILE_LEGENDS","data":{"userId":"1","zoneId":"2000"}}` {
		t.Fatalf("hasil harus disimpan: %d %s", calls, last)
	}
	// Sesudah sehari ditanyakan lagi.
	now = now.Add(25 * time.Hour)
	if check("1") != nil || calls != 2 {
		t.Fatalf("kedaluwarsa: %d", calls)
	}
	if err := check("404"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("nama yang sama dengan ID bukan nama: %v", err)
	}
	status = 404
	for range 5 { // akun salah tidak membuat jeda
		if err := check("2"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	}

	// Ditolak: berhenti 10 menit.
	now = now.Add(time.Hour)
	status, calls = 429, 0
	if check("3") == nil || !errors.Is(check("4"), ErrPaused) || calls != 1 {
		t.Fatalf("jeda sesudah 429: %d", calls)
	}
	// Tiga kali gagal: berhenti 5 menit.
	now = now.Add(11 * time.Minute)
	status, calls = 500, 0
	for i := range 5 {
		_ = check("e" + strconv.Itoa(i))
	}
	if calls != 3 {
		t.Fatalf("jeda sesudah tiga eror: %d", calls)
	}
	// Paling banyak 30 permintaan per menit.
	now = now.Add(6 * time.Minute)
	status, calls = 201, 0
	for i := range 40 {
		_ = check("m" + strconv.Itoa(i))
	}
	if calls != 30 {
		t.Fatalf("batas per menit: %d", calls)
	}

	t.Setenv("GOPAY_GAMES", "off")
	if !errors.Is(check("9999"), ErrPaused) {
		t.Fatal("GOPAY_GAMES=off harus mematikan")
	}
}
