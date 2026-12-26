package main

import (
	"context"
	"strconv"
	"testing"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// Jam cut off yang diisi admin tidak ditimpa sinkron VIP, dan halaman pesan
// membawa jamnya untuk peringatan sebelum bayar.
func TestCutOffManualDanPeringatan(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	admin, _ := adminClient(t, e)
	e.vip.catalog["/prepaid"] = `{"result":true,"data":[{"code":"ML86","name":"86 Diamonds","brand":"MOBILE LEGENDS","category":"Diamond","type":"Umum","price":{"basic":19000},"status":"available","prepost":"prepaid"}]}`
	get := func() models.Product {
		p, err := database.For[models.Product](e.app.DB).Find(ctx, s.diamond.ID)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	c := pembeli(t, e)
	c.Get("/mobile-legends").AssertOK().AssertDontSee("data-cut-start")

	admin.JSON("PUT", "/api/admin/products/"+strconv.FormatInt(s.diamond.ID, 10),
		map[string]any{"start_cut_off": "23:45", "end_cut_off": "00:30"}).AssertOK()
	if p := get(); !p.CutOffManual || p.StartCutOff != "23:45" {
		t.Fatalf("manual: %+v", p)
	}
	if r := e.svc.SyncProducts(ctx, "prepaid", ""); !r.OK {
		t.Fatalf("sync = %+v", r)
	}
	if p := get(); p.StartCutOff != "23:45" || p.EndCutOff != "00:30" {
		t.Fatalf("tertimpa sinkron: %s-%s", p.StartCutOff, p.EndCutOff)
	}
	c.Get("/mobile-legends").AssertOK().AssertSee(`data-cut-start="23:45"`, `data-cut-end="00:30"`, `data-tz="Asia/Jakarta"`, "data-cutoff")

	// Centang dilepas tanpa mengganti jam: kembali ikut VIP.
	admin.JSON("PUT", "/api/admin/products/"+strconv.FormatInt(s.diamond.ID, 10),
		map[string]any{"start_cut_off": "23:45", "end_cut_off": "00:30", "cut_off_manual": false}).AssertOK()
	if r := e.svc.SyncProducts(ctx, "prepaid", ""); !r.OK {
		t.Fatalf("sync = %+v", r)
	}
	if p := get(); p.CutOffManual || p.StartCutOff == "23:45" {
		t.Fatalf("tidak ikut VIP lagi: %+v", p)
	}
}
