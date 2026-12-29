package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// Contoh di dokumentasi VIP: data = nomor tujuan, SN ada di note.
func TestSNVIPDariNote(t *testing.T) {
	cases := []struct{ nama, tujuan, data, note, status, sn string }{
		{"token di note", "14512345678", "14512345678", "1234-5678/BUDI/R1/900/32,1 KWH", "", "1234-5678/BUDI/R1/900/32,1 KWH"},
		{"awalan 62", "081234567890", "6281234567890", "SN99", "", "SN99"},
		{"token tetap di data", "14512345678", "9999-0000/32 KWH", "ok", "", "9999-0000/32 KWH"},
		{"callback tanpa SN", "14512345678", "14512345678", "",
			`{"result":true,"data":[{"trxid":"VIP-1","data":"14512345678","status":"success","note":436846846}]}`, "436846846"},
		{"trxid status beda", "14512345678", "14512345678", "",
			`{"result":true,"data":[{"trxid":"LAIN","status":"success","note":"SN-ORANG-LAIN"}]}`, ""},
	}
	for _, c := range cases {
		t.Run(c.nama, func(t *testing.T) {
			e := setupToko(t)
			s := e.seed(t)
			tr := e.paidTx(t, s, c.tujuan)
			e.vip.status = c.status
			req := httptest.NewRequest("POST", "/api/webhook/vipreseller",
				strings.NewReader(`{"data":{"trxid":"VIP-1","status":"success","data":"`+c.data+`","note":"`+c.note+`"}}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Client-Signature", vipSign())
			pembeli(t, e).Do(req).AssertOK()
			e.svc.Wait()
			got := e.tx(t, tr.OrderID)
			if got.DigiflazzStatus != "success" || deref(got.SerialNumber) != c.sn {
				t.Fatalf("status %s, SN %q, mau %q", got.DigiflazzStatus, deref(got.SerialNumber), c.sn)
			}
		})
	}
}
