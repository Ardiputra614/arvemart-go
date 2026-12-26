package main

import (
	"context"
	"strings"
	"testing"

	"github.com/Ardiputra614/arves-go/arvestest"

	"arvemart-go/app/services/vip"
)

// Pesan sukses membawa nama toko dan tautan riwayat. Tautannya terbuka tanpa
// login, tanpa data pribadi: nomor disamarkan, tanpa SN dan WA.
func TestPesanSuksesBertautanRiwayat(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	tr := e.paidTx(t, s, "8123456789")
	// Nomor pembeli yang khas, supaya tidak tertukar dengan WA toko di halaman.
	if _, err := e.svc.Transactions().Where("id", tr.ID).Update(context.Background(), map[string]any{"wa_pembeli": "089977665544"}); err != nil {
		t.Fatal(err)
	}
	tr = e.tx(t, tr.OrderID)
	if err := e.svc.ApplyProviderStatus(context.Background(), tr, vip.OrderData{Status: "success", Data: "SN-RAHASIA"}); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	msgs := e.wa.find("TOPUP BERHASIL")
	path := "/history/" + tr.OrderID
	link := strings.TrimRight(e.app.Config.URL, "/") + path
	if len(msgs) != 1 || !strings.Contains(msgs[0]["text"], link) || !strings.HasPrefix(msgs[0]["text"], "*") {
		t.Fatalf("pesan sukses (mau %s): %+v", link, msgs)
	}

	tamu := arvestest.New(t, routesHandler(e.app))
	tamu.Get(path).AssertOK().AssertSee(tr.OrderID).AssertDontSee("8123456789", "SN-RAHASIA", "089977665544", "Budi")
}
