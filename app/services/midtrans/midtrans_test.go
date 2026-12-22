package midtrans

import (
	"crypto/sha512"
	"encoding/hex"
	"strings"
	"testing"
)

func TestSignature(t *testing.T) {
	h := sha512.Sum512([]byte("ORD-1" + "200" + "21140.00" + "SB-Mid-server-x"))
	want := hex.EncodeToString(h[:])
	if Signature("ORD-1", "200", "21140.00", "SB-Mid-server-x") != want {
		t.Fatal("rumus signature salah")
	}
	c := &Client{ServerKey: "SB-Mid-server-x"}
	if !c.ValidSignature("ORD-1", "200", "21140.00", strings.ToUpper(want)) {
		t.Fatal("signature benar ditolak")
	}
	if c.ValidSignature("ORD-1", "200", "1.00", want) || (&Client{}).ValidSignature("ORD-1", "200", "21140.00", want) {
		t.Fatal("signature salah atau tanpa server key diterima")
	}
}

func TestFromEnvPicksEnvironment(t *testing.T) {
	cases := []struct{ key, prod, api string }{
		{"SB-Mid-server-x", "", SandboxAPIURL},
		{"Mid-server-x", "", ProductionAPIURL},
		{"Mid-server-x", "false", SandboxAPIURL},
		{"SB-Mid-server-x", "true", ProductionAPIURL},
	}
	for _, c := range cases {
		t.Setenv("MIDTRANS_SERVER_KEY", c.key)
		t.Setenv("MIDTRANS_IS_PRODUCTION", c.prod)
		t.Setenv("MIDTRANS_API_URL", "")
		t.Setenv("MIDTRANS_SNAP_URL", "")
		if got := FromEnv(); got.APIURL != c.api || (c.api == SandboxAPIURL) != (got.SnapURL == SandboxSnapURL) {
			t.Fatalf("%+v: %s %s", c, got.APIURL, got.SnapURL)
		}
	}
}

func TestMapStatus(t *testing.T) {
	cases := map[[2]string]string{
		{"settlement", ""}: "settlement", {"settlement", "accept"}: "settlement", {"settlement", "deny"}: "",
		{"capture", "accept"}: "settlement", {"capture", "challenge"}: "pending", {"pending", ""}: "pending",
		{"expire", ""}: "expired", {"cancel", ""}: "cancel", {"deny", "deny"}: "deny", {"failure", ""}: "failed", {"refund", ""}: "",
	}
	for in, want := range cases {
		if got := MapStatus(Status{TransactionStatus: in[0], FraudStatus: in[1]}); got != want {
			t.Errorf("%v: %q, ingin %q", in, got, want)
		}
	}
}

func TestCoreRequest(t *testing.T) {
	b, ok := coreRequest(Charge{OrderID: "O", Amount: 1000, Method: "permata", Type: "bank_transfer"})
	if !ok || b["payment_type"] != "permata" {
		t.Fatalf("permata: %v", b)
	}
	if _, ok := coreRequest(Charge{Method: "mandiri", Type: "bank_transfer"}); ok {
		t.Fatal("mandiri harus lewat Snap")
	}
	if _, ok := coreRequest(Charge{Method: "dana", Type: "ewallet"}); ok {
		t.Fatal("e-wallet harus lewat Snap")
	}
	b, _ = coreRequest(Charge{OrderID: "O", Amount: 1000, Product: strings.Repeat("x", 80), Method: "indomaret", Type: "cstore"})
	if n := b["item_details"].([]map[string]any)[0]["name"].(string); len(n) != 50 {
		t.Fatalf("nama item harus dipotong 50 karakter: %d", len(n))
	}
}
