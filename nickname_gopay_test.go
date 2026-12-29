package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Cek nickname: GoPay Games dulu, VIP cadangan bila GoPay gagal.
func TestNicknameGoPayLaluVIP(t *testing.T) {
	var calls []string
	gp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		calls = append(calls, string(raw))
		if strings.Contains(string(raw), `"userId":"77001"`) {
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{"message":"Success","data":{"countryOrigin":"id","username":"Dari+GoPay"}}`))
			return
		}
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"statusCode":404,"message":"Invalid User Account"}`))
	}))
	defer gp.Close()
	e := setupToko(t)
	e.seed(t)
	t.Setenv("GOPAY_GAMES", "")
	t.Setenv("GOPAY_GAMES_URL", gp.URL)
	c := pembeli(t, e)
	cek := func(target string) map[string]any {
		return map[string]any{"service": "mobile-legends", "target": target, "zone": "(2000)"}
	}
	c.JSON("POST", "/api/cek-nickname", cek("77001")).AssertOK().AssertSee(`"nickname":"Dari GoPay"`, `"region":"ID"`)
	if len(calls) != 1 || !strings.Contains(calls[0], `"zoneId":"2000"`) || !strings.Contains(calls[0], "MOBILE_LEGENDS") {
		t.Fatalf("panggilan GoPay: %v", calls)
	}
	// GoPay tidak mengenali: VIP ditanya.
	c.JSON("POST", "/api/cek-nickname", cek("77002")).AssertOK().AssertSee(`"success":true`, "Itacimo")
	if len(calls) != 2 {
		t.Fatalf("panggilan GoPay: %v", calls)
	}
}
