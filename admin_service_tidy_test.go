package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/cachedata"
	"arvemart-go/app/models"
)

// Game Feature VIP menerima Zone ID di data_zone, bukan digabung ke data_no.
func TestGameFeatureZoneSentSeparately(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	c, _ := adminClient(t, e)
	ctx := context.Background()
	gf := s.diamond
	gf.ID, gf.ProductName, gf.BuyerSKUCode, gf.ProductType, gf.Brand = 0, "86 Diamonds GF", "ML86-GF", "gamefeature", "Mobile Legends A"
	if err := database.For[models.Product](e.app.DB).Create(ctx, &gf); err != nil {
		t.Fatal(err)
	}
	r := c.Post("/admin/topup/mobile-legends", arvestest.Form{"field1": "136216325", "field2": "2685", "product_id": fmt.Sprint(gf.ID),
		"customer_name": "Budi", "wa_pembeli": "0812", "agree": "1"})
	if r.Code != 303 {
		t.Fatalf("topup = %d %s", r.Code, r.Body)
	}
	tr := e.tx(t, strings.TrimPrefix(r.Header.Get("Location"), "/admin/transaction/"))
	if tr.CustomerNo != "136216325 (2685)" {
		t.Fatalf("customer_no = %q", tr.CustomerNo)
	}
	e.vip.mu.Lock()
	last := e.vip.orders[len(e.vip.orders)-1]
	e.vip.mu.Unlock()
	if last.Get("data_no") != "136216325" || last.Get("data_zone") != "2685" || last.Get("service") != "ML86-GF" {
		t.Fatalf("order VIP = %v", last)
	}
}

func TestStoreFormJoinsZoneByProductType(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	ctx := context.Background()
	gf := s.diamond
	gf.ID, gf.ProductName, gf.BuyerSKUCode, gf.ProductType = 0, "86 Diamonds GF", "ML86-GF", "gamefeature"
	if err := database.For[models.Product](e.app.DB).Create(ctx, &gf); err != nil {
		t.Fatal(err)
	}
	c := arvestest.New(t, routesHandler(e.app))
	c.Get("/mobile-legends").AssertOK()
	res := c.Post("/mobile-legends", arvestest.Form{"field1": "1362 16325", "field2": "(2685)", "product_id": fmt.Sprint(gf.ID),
		"payment_method_id": fmt.Sprint(s.qris.ID), "customer_name": "Budi", "wa_pembeli": "081234567", "agreed": "1"})
	loc := res.Header.Get("Location")
	if res.Code != 303 || !strings.HasPrefix(loc, "/history/ORD-") {
		t.Fatalf("checkout: %d %s", res.Code, loc)
	}
	if tr := e.tx(t, strings.TrimPrefix(loc, "/history/")); tr.CustomerNo != "136216325 (2685)" {
		t.Fatalf("customer_no = %q", tr.CustomerNo)
	}
}

func TestAutoServicesGameInputsAndOperatorCategory(t *testing.T) {
	e := setupToko(t)
	e.seed(t)
	c, _ := adminClient(t, e)
	ctx := context.Background()
	db := e.app.DB
	add := func(sku, name, category, brand, ptype string) {
		p := models.Product{ProductName: name, Slug: "", Category: category, Brand: brand, Type: "Umum", ProductType: ptype,
			SellerName: "VIPayment", BuyerSKUCode: sku, Price: 1000, SellingPrice: 1500, BuyerProductStatus: true, SellerProductStatus: true,
			IsActive: true, Stock: "0", MinQuantity: 1, MaxQuantity: 1, StartCutOff: "00:00", EndCutOff: "00:00", Provider: "vipreseller", UnlimitedStock: true}
		if err := database.For[models.Product](db).Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}
	// Data contoh menyalin brand Mobile Legends ke token PLN.
	if _, err := database.For[models.Product](db).Where("slug", "token-pln").Update(ctx, map[string]any{"brand": "PLN"}); err != nil {
		t.Fatal(err)
	}
	add("GI60", "60 Genesis Crystal", "Genshin Impact", "Genshin Impact", "gamefeature")
	add("ML14", "14 Diamonds", "Mobile Legends A", "Mobile Legends A", "gamefeature")
	add("SF5", "Smartfren 5.000", "Umum", "SMARTFREN", "prepaid")
	c.Post("/admin/services/auto", nil).AssertRedirect("/admin/services")

	svc := func(slug string) models.Service {
		v, err := database.For[models.Service](db).Where("slug", slug).First(ctx)
		if err != nil {
			t.Fatalf("%s: %v", slug, err)
		}
		return v
	}
	gi := svc("genshin-impact")
	if gi.CustomerNoFormat != "dua_input" || gi.Field1Label != "UID" || deref(gi.Field2Label) != "Server" || deref(gi.Description) == "" ||
		deref(gi.HowToTopup) == "" || deref(gi.Notes) == "" {
		t.Fatalf("genshin = %+v", gi)
	}
	// "Mobile Legends A" masuk ke layanan Mobile Legends yang sudah ada.
	if p, _ := database.For[models.Product](db).Where("buyer_sku_code", "ML14").First(ctx); p.Slug != "mobile-legends" {
		t.Fatalf("ML14 slug = %q", p.Slug)
	}
	if n, _ := database.For[models.Service](db).Where("slug", "mobile-legends-a").Count(ctx); n != 0 {
		t.Fatal("varian Mobile Legends A tidak boleh jadi layanan sendiri")
	}
	sf := svc("smartfren")
	cat, err := database.For[models.Category](db).Find(ctx, sf.CategoryID)
	if err != nil || cat.Name != "Pulsa" || sf.Field1Label != "Nomor HP" {
		t.Fatalf("smartfren = %+v kategori %+v %v", sf, cat, err)
	}
}

func TestTidyServicesTouchesOnlyDefaults(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	c, _ := adminClient(t, e)
	ctx := context.Background()
	db := e.app.DB
	umum := models.Category{Name: "Umum", IsActive: true}
	if err := database.For[models.Category](db).Create(ctx, &umum); err != nil {
		t.Fatal(err)
	}
	mk := func(name, slug string, catID int64, f1, h1 string, desc *string, brand, ptype string) models.Service {
		v := models.Service{Name: name, Slug: slug, CategoryID: catID, CustomerNoFormat: "satu_input", Field1Label: f1, Field1Placeholder: h1,
			Description: desc, IsActive: true}
		if err := database.For[models.Service](db).Create(ctx, &v); err != nil {
			t.Fatal(err)
		}
		p := s.diamond
		p.ID, p.ProductName, p.Slug, p.BuyerSKUCode, p.Brand, p.ProductType, p.Category = 0, name+" 1", slug, "SKU-"+slug, brand, ptype, "Umum"
		if err := database.For[models.Product](db).Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
		return v
	}
	gi := mk("Genshin Impact", "genshin-impact", umum.ID, "User ID", "Masukkan User ID", nil, "Genshin Impact", "gamefeature")
	hsr := mk("Honkai Star Rail", "honkai-star-rail", s.cat.ID, "UID Akun", "Ketik UID", ptr("Deskripsi admin"), "Honkai Star Rail", "gamefeature")
	xl := mk("XL", "xl", umum.ID, "Nomor Tujuan", "Masukkan nomor tujuan", nil, "XL", "prepaid")

	c.Get("/admin/services").AssertSee("Rapikan layanan otomatis")
	c.Post("/admin/services/tidy", nil).AssertRedirect("/admin/services")
	c.Get("/admin/services").AssertSee("layanan dirapikan")

	get := func(id int64) models.Service {
		v, err := database.For[models.Service](db).Find(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	g := get(gi.ID)
	if g.CustomerNoFormat != "dua_input" || g.Field1Label != "UID" || deref(g.Field2Label) != "Server" || deref(g.HowToTopup) == "" || g.CategoryID != s.cat.ID {
		t.Fatalf("genshin = %+v", g)
	}
	h := get(hsr.ID)
	if h.CustomerNoFormat != "satu_input" || h.Field1Label != "UID Akun" || deref(h.Description) != "Deskripsi admin" || deref(h.Notes) == "" || h.CategoryID != s.cat.ID {
		t.Fatalf("isian admin ikut berubah: %+v", h)
	}
	x := get(xl.ID)
	cat, _ := database.For[models.Category](db).Find(ctx, x.CategoryID)
	if cat.Name != "Pulsa" || x.Field1Label != "Nomor HP" {
		t.Fatalf("xl = %+v kategori %q", x, cat.Name)
	}
	// Diulang tidak mengubah apa pun lagi.
	c.Post("/admin/services/tidy", nil).AssertRedirect("/admin/services")
	c.Get("/admin/services").AssertSee("tidak ada yang diubah")
}

func TestServiceDisplayPriority(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	c, _ := adminClient(t, e)
	ctx := context.Background()
	db := e.app.DB
	ff := models.Service{Name: "Free Fire", Slug: "free-fire", CategoryID: s.cat.ID, CustomerNoFormat: "satu_input", Field1Label: "ID", Field1Placeholder: "ID", IsActive: true}
	if err := database.For[models.Service](db).Create(ctx, &ff); err != nil {
		t.Fatal(err)
	}
	// Layanan tanpa produk tidak tampil, jadi Free Fire diberi satu.
	p := s.diamond
	p.ID, p.BuyerSKUCode, p.ProductName, p.Slug, p.NormalizedName = 0, "FF5", "5 Diamonds", "free-fire", nil
	if err := database.For[models.Product](db).Create(ctx, &p); err != nil {
		t.Fatal(err)
	}
	cachedata.Bust()
	order := func() []string {
		var out struct {
			Data []map[string]any `json:"data"`
		}
		res := arvestest.New(t, routesHandler(e.app)).Get(fmt.Sprintf("/api/services?category_id=%d", s.cat.ID)).AssertOK()
		if err := json.Unmarshal([]byte(res.Body), &out); err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, m := range out.Data {
			names = append(names, m["name"].(string))
		}
		return names
	}
	if got := order(); got[0] != "Free Fire" {
		t.Fatalf("urutan lama (terbaru dulu) = %v", got)
	}
	c.Get(fmt.Sprintf("/admin/services/%d/edit", s.svc.ID)).AssertSee("Prioritas tampil")
	c.Post(fmt.Sprintf("/admin/services/%d", s.svc.ID), arvestest.Form{"display_priority": "10"}).AssertRedirect("/admin/services")
	if got := order(); got[0] != "Mobile Legends" {
		t.Fatalf("Mobile Legends harus pertama: %v", got)
	}
	c.Get("/").AssertOK()
	c.Get(fmt.Sprintf("/?kategori=%d", s.cat.ID)).AssertOK()
	body := c.Get(fmt.Sprintf("/?kategori=%d", s.cat.ID)).Body
	if i, j := strings.Index(body, "/mobile-legends"), strings.Index(body, "/free-fire"); i < 0 || j < 0 || i > j {
		t.Fatalf("beranda: mobile-legends di %d, free-fire di %d", i, j)
	}
	c.Post(fmt.Sprintf("/admin/services/%d", s.svc.ID), arvestest.Form{"display_priority": "-1"}).AssertSee("0 sampai 9999")
}
