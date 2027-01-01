package controllers

import (
	"encoding/json"
	"io"

	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// fail menjawab kesalahan API dengan bentuk {success:false, message}
// seperti errorResponse di lib/api-response.ts.
func fail(c *web.Context, status int, msg string) error {
	return c.JSON(status, web.Map{"success": false, "message": msg})
}

// readBody membaca body JSON (paling besar 1 MB). Body kosong atau rusak
// menjadi objek kosong, seperti parseBody di Next.
func readBody(c *web.Context) toko.Body {
	b := toko.Body{}
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil || len(raw) == 0 {
		return b
	}
	_ = json.Unmarshal(raw, &b)
	if b == nil {
		b = toko.Body{}
	}
	return b
}

// toMap mengubah struct menjadi map JSON supaya bisa ditambah field lain
// (misalnya "category" pada layanan).
func toMap(v any) map[string]any {
	raw, _ := json.Marshal(v)
	m := map[string]any{}
	_ = json.Unmarshal(raw, &m)
	return m
}

// jsonColumns adalah kolom JSON di transactions. Isinya dikirim sebagai
// objek, sama dengan hasil driver database di Next.
var jsonColumns = []string{"digiflazz_request", "digiflazz_response", "digiflazz_callback", "ipaymu_response", "midtrans_response", "tripay_response", "aidipay_response"}

// txMap mengubah transaksi menjadi map JSON lengkap.
func txMap(t models.Transaction) map[string]any {
	m := toMap(t)
	for _, k := range jsonColumns {
		if s, ok := m[k].(string); ok {
			var v any
			if json.Unmarshal([]byte(s), &v) == nil {
				m[k] = v
			}
		}
	}
	if m["ipaymu_qr_string"] == nil {
		if qr := toko.QRString(t); qr != "" {
			m["ipaymu_qr_string"] = qr
		}
	}
	return m
}

// serviceMap adalah layanan dengan objek kategorinya (atau null).
func serviceMap(s models.Service, cat *models.Category) map[string]any {
	m := layananPublik(s)
	if cat != nil {
		m["category"] = toMap(*cat)
	} else {
		m["category"] = nil
	}
	return m
}

func statusOf(err error, def int) int {
	if ce, ok := toko.IsCheckoutError(err); ok && ce.Status > 0 {
		return ce.Status
	}
	return def
}

// errMessage adalah pesan galat untuk pembeli: pesan CheckoutError apa
// adanya, selain itu pesan umum. Detail (SQL, alamat server) hanya dicatat
// di log, tidak dikirim ke browser.
func errMessage(c *web.Context, err error) string {
	if ce, ok := toko.IsCheckoutError(err); ok {
		return ce.Message
	}
	c.Logger().Error("galat server", "path", c.Request.URL.Path, "error", err)
	return "Terjadi kesalahan pada server, coba lagi nanti"
}
