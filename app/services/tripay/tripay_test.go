package tripay

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"
)

func TestSignatures(t *testing.T) {
	m := hmac.New(sha256.New, []byte("priv"))
	m.Write([]byte("T0001" + "ORD-1" + "21140"))
	if Signature("T0001", "ORD-1", 21140, "priv") != hex.EncodeToString(m.Sum(nil)) {
		t.Fatal("rumus signature transaksi salah")
	}
	raw := []byte(`{"reference":"DEV-T1","merchant_ref":"ORD-1","status":"PAID"}`)
	m = hmac.New(sha256.New, []byte("priv"))
	m.Write(raw)
	want := hex.EncodeToString(m.Sum(nil))
	if CallbackSignature(raw, "priv") != want {
		t.Fatal("rumus signature callback salah")
	}
	c := &Client{PrivateKey: "priv"}
	if !c.ValidCallback(raw, want) || c.ValidCallback(raw, CallbackSignature(raw, "lain")) || c.ValidCallback(append(raw, ' '), want) {
		t.Fatal("verifikasi callback salah")
	}
	if (&Client{}).ValidCallback(raw, CallbackSignature(raw, "")) {
		t.Fatal("tanpa private key tidak boleh ada callback yang lolos")
	}
}

func TestFromEnv(t *testing.T) {
	cases := []struct{ key, prod, base string }{
		{"DEV-abc", "", SandboxURL},
		{"abc", "", ProductionURL},
		{"abc", "false", SandboxURL},
		{"DEV-abc", "true", ProductionURL},
	}
	for _, c := range cases {
		t.Setenv("TRIPAY_API_KEY", c.key)
		t.Setenv("TRIPAY_IS_PRODUCTION", c.prod)
		t.Setenv("TRIPAY_BASE_URL", "")
		t.Setenv("TRIPAY_PRIVATE_KEY", "p")
		t.Setenv("TRIPAY_MERCHANT_CODE", "")
		got := FromEnv()
		if got.BaseURL != c.base || got.Configured() {
			t.Fatalf("%+v: %s configured=%v", c, got.BaseURL, got.Configured())
		}
	}
}

func TestChannelAndStatus(t *testing.T) {
	for in, want := range map[string]string{"bca": "BCAVA", "BRI": "BRIVA", "qris": "QRIS", "alfamart": "ALFAMART", "dana": "DANA", "QRISC": "QRISC", " ovo ": "OVO"} {
		if got := Channel(in); got != want {
			t.Errorf("Channel(%q) = %q, ingin %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"PAID": "settlement", "UNPAID": "pending", "EXPIRED": "expired", "FAILED": "failed", "REFUND": ""} {
		if got := MapStatus(Transaction{Status: in}); got != want {
			t.Errorf("MapStatus(%s) = %q", in, got)
		}
	}
	if !(Transaction{Amount: 21140}).Covers(21140) || !(Transaction{Amount: 25390, FeeCustomer: 4250}).Covers(21140) ||
		(Transaction{Amount: 21000}).Covers(21140) || (Transaction{Amount: 25390}).Covers(21140) {
		t.Fatal("Covers salah")
	}
}

func TestParse(t *testing.T) {
	tx, _, err := parse([]byte(`{"success":true,"data":{"reference":"DEV-T1","merchant_ref":"ORD-1","status":"paid","amount":21140,"fee_customer":0,"pay_code":"123","paid_at":1766390400,"expired_time":1766476800}}`))
	if err != nil || tx.Status != "PAID" || tx.Amount != 21140 || tx.PayCode != "123" || tx.PaidAt == nil || tx.ExpiredAt == nil {
		t.Fatalf("%v %+v", err, tx)
	}
	if _, msg, err := parse([]byte(`{"success":false,"message":"Invalid signature"}`)); err == nil || msg != "Invalid signature" {
		t.Fatal("success false harus error dengan pesan Tripay")
	}
}

func TestExpiryPerChannel(t *testing.T) {
	day := 24 * time.Hour
	cases := []struct {
		method    string
		want, got time.Duration
	}{
		{"qris", day, time.Hour},
		{"QRIS", day, time.Hour},
		{"dana", day, time.Hour},
		{"shopeepay", day, time.Hour},
		{"bsi", day, 3 * time.Hour},
		{"muamalat", day, 3 * time.Hour},
		{"bmi", day, 3 * time.Hour},
		{"bca", day, day},
		{"bca", 5 * time.Minute, 15 * time.Minute},
		{"alfamart", day, day},
		{"bri", day, day},     // BRIVA tidak ada di tabel: bawaan Tripay 24 jam
		{"bri", 3 * day, day}, // dan paling lama 24 jam
		{"qris", 0, time.Hour},
	}
	for _, c := range cases {
		if g := Expiry(c.method, c.want); g != c.got {
			t.Errorf("%s %v: dapat %v, harus %v", c.method, c.want, g, c.got)
		}
	}
}
