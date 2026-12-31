package wa

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Ardiputra614/arves-go/packages/wagateway"
)

func TestSendSkipsWithoutEnv(t *testing.T) {
	t.Setenv("WA_GATEWAY_URL", "")
	t.Setenv("WA_GATEWAY_KEY", "")
	if err := FromEnv(nil).Send(context.Background(), "0812", "hai", "r"); err != nil {
		t.Fatal(err)
	}
}

func TestSend(t *testing.T) {
	var got map[string]string
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&got)
		if r.URL.Path != "/api/messages" {
			w.WriteHeader(404)
			return
		}
		w.WriteHeader(202)
	}))
	defer srv.Close()
	t.Setenv("WA_GATEWAY_URL", srv.URL+"/")
	t.Setenv("WA_GATEWAY_KEY", "K")
	c := FromEnv(nil)
	if err := c.Send(context.Background(), "0812-3456", "halo", strings.Repeat("r", 200)); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer K" || got["to"] != "628123456" || got["text"] != "halo" || len(got["ref"]) != 128 {
		t.Fatalf("permintaan = %v %s", got, auth)
	}
	if err := c.Send(context.Background(), "abc", "x", ""); err != nil {
		t.Fatal("nomor kosong harus dilewati tanpa error")
	}
	c.URL = srv.URL + "/salah"
	if err := c.Send(context.Background(), "0812", "x", ""); err == nil {
		t.Fatal("status 404 harus error")
	}
}

func TestFormatting(t *testing.T) {
	for in, want := range map[float64]string{0: "0", 999: "999", 1000: "1.000", 21140: "21.140", 1234567.6: "1.234.568", -1500: "-1.500"} {
		if got := Rupiah(in); got != want {
			t.Errorf("Rupiah(%v) = %q", in, got)
		}
	}
	for in, want := range map[string]string{"+62 812": "62812", "0812": "62812", "812": "62812", "": ""} {
		if got := wagateway.Phone(in); got != want {
			t.Errorf("Phone(%q) = %q", in, got)
		}
	}
	tx := Tx{OrderID: "ORD-1", ProductName: "86 Diamonds", CustomerNo: "123", GrossAmount: 21140}
	tx.Store, tx.Link = "Arvemart", "https://arvemart.com/history/ORD-1"
	if s := SuccessText(tx, "SN1"); !strings.HasPrefix(s, "*ARVEMART*\n✅ *TOPUP BERHASIL*") || !strings.Contains(s, "\nhttps://arvemart.com/history/ORD-1\n") {
		t.Fatalf("SuccessText dengan toko dan tautan:\n%s", s)
	}
	tx.Store, tx.Link = "", ""
	if s := SuccessText(tx, ""); !strings.Contains(s, "*SN / Voucher:* N/A") || !strings.Contains(s, "Halo *Pelanggan*!") || !strings.Contains(s, "Total: Rp 21.140") {
		t.Fatalf("SuccessText:\n%s", s)
	}
	if s := PendingText(tx, "https://bayar", ""); !strings.Contains(s, "Link pembayaran: https://bayar") {
		t.Fatalf("PendingText:\n%s", s)
	}
	if s := FailedAdminText(tx, "VIP_ERR", "x"); !strings.Contains(s, "[INTERNAL] ERROR TOPUP - VIP_ERR") {
		t.Fatalf("FailedAdminText:\n%s", s)
	}
}

func TestAdminPhoneDefaultSameAsNext(t *testing.T) {
	t.Setenv("WA_ADMIN", "")
	if AdminPhone() != "6287864705664" {
		t.Fatalf("AdminPhone bawaan = %q", AdminPhone())
	}
	t.Setenv("WA_ADMIN", "628111")
	if AdminPhone() != "628111" {
		t.Fatal("WA_ADMIN tidak dipakai")
	}
}

func TestAsksBuyer(t *testing.T) {
	for msg, want := range map[string]bool{
		"User ID tidak ditemukan": true,
		"AidiPay: Gagal - TRX pulsa XT5H 08786470566424 GAGAL. Nomor ponsel tidak benar, digit kurang atau lebih.": true,
		"Nomor tujuan salah, tanya admin": false,
		"AidiPay: Duplikat transaksi":     false,
		"Nomor tujuan salah":              true,
		"Server ID atau zone salah":       true,
		"Invalid player ID":               true,
		"":                                false,
		"Pesanan ditolak VipReseller":     false,
		"Nomor tujuan sedang diproses":    false,
		"Data tidak valid":                false,
		"Saldo anda tidak mencukupi":      false,
		"Terlalu banyak request":          false,
		"IP tidak diizinkan":              false,
		"API Key salah":                   false,
		"Layanan tidak ditemukan":         false,
		"Produk sedang gangguan":          false,
		"Sedang cut off":                  false,
		"Kesalahan tidak diketahui":       false,
	} {
		if got := AsksBuyer("VIP_FAILED", msg); got != want {
			t.Errorf("%q: %v, mau %v", msg, got, want)
		}
	}
	if AsksBuyer("VIP_ERROR", "Nomor tujuan salah") {
		t.Error("pesanan yang belum terkirim tidak boleh meminta pembeli mengecek")
	}
}
