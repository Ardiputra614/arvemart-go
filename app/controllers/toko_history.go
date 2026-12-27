package controllers

import (
	"encoding/json"
	"math"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/seo"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
	"arvemart-go/app/services/wa"
)

// CekTransaksi: GET /cek-transaksi. ?order_id= langsung membuka detail.
func (h TokoPages) CekTransaksi(c *web.Context) error {
	if id := strings.TrimSpace(c.Query("order_id")); id != "" {
		return c.Redirect("/history/" + url.PathEscape(id))
	}
	rows, err := h.API.recent(c.Context())
	if err != nil {
		return err
	}
	return page(c, "toko/cek-transaksi", seo.Meta{
		Title:       "Cek Status Transaksi",
		Description: "Lacak status pesanan top up dan pembayaran tagihan Anda dengan memasukkan ID transaksi.",
		Canonical:   h.App.Config.URL + "/cek-transaksi",
	}, web.Map{"Rows": rows})
}

// historyStatus adalah label status pembayaran di daftar riwayat.
var historyStatus = map[string][3]string{
	"settlement": {"Sukses", "text-green-400", "bg-green-500/10"},
	"pending":    {"Pending", "text-yellow-400", "bg-yellow-500/10"},
	"expired":    {"Expired", "text-red-400", "bg-red-500/10"},
	"failed":     {"Gagal", "text-red-400", "bg-red-500/10"},
	"deny":       {"Ditolak", "text-red-400", "bg-red-500/10"},
}

// HistoryRow adalah satu baris riwayat.
type HistoryRow struct {
	OrderID, Product, Type, CustomerNo, Date, Amount, Label, Color, Bg string
}

// History: GET /history, riwayat transaksi pengguna yang login.
func (h TokoPages) History(c *web.Context) error {
	u := currentUser(c)
	f := historyFilter{
		Page: max(atoiDefault(c.Query("page"), 1), 1), Limit: 10,
		Search: c.Query("search"), PaymentStatus: c.Query("payment_status"), ProductType: c.Query("product_type"),
	}
	rows, total, err := h.API.history(c.Context(), u.ID, f)
	if err != nil {
		return err
	}
	out := make([]HistoryRow, 0, len(rows))
	for _, t := range rows {
		st, ok := historyStatus[t.PaymentStatus]
		if !ok {
			st = [3]string{t.PaymentStatus, "text-gray-400", "bg-gray-500/10"}
		}
		out = append(out, HistoryRow{OrderID: t.OrderID, Product: orText(deref(t.ProductName), "-"), Type: deref(t.ProductType),
			CustomerNo: t.CustomerNo, Date: TanggalID(t.CreatedAt, h.Svc.Loc, true), Amount: "Rp " + num(t.GrossAmount),
			Label: st[0], Color: st[1], Bg: st[2]})
	}
	pages := max(1, int(math.Ceil(float64(total)/float64(f.Limit))))
	q := url.Values{}
	for k, v := range map[string]string{"search": f.Search, "payment_status": f.PaymentStatus, "product_type": f.ProductType} {
		if v != "" {
			q.Set(k, v)
		}
	}
	link := func(p int) string {
		q.Set("page", strconv.Itoa(p))
		return "/history?" + q.Encode()
	}
	return page(c, "toko/history", noIndex("Riwayat Transaksi"), web.Map{
		"Rows": out, "Total": total, "Page": f.Page, "Pages": pages, "Filter": f,
		"Prev": link(max(1, f.Page-1)), "Next": link(f.Page + 1),
	})
}

func num(f float64) string { return rupiahNum(f) }

func rupiahNum(f float64) string { return wa.Rupiah(f) }

// ---- detail transaksi ----

// InfoRow adalah satu baris keterangan.
type InfoRow struct {
	Label, Value string
	Mono         bool
}

// DescView adalah rincian tagihan dari jawaban provider (DescDetail.jsx).
type DescView struct {
	Label  string
	Rows   []InfoRow
	Cols   []string
	Detail [][]string
}

// Detail adalah data halaman detail transaksi.
type Detail struct {
	OrderID, Product, CustomerNo, Method, PaymentType string
	Owner, Terminal, Expired                          bool
	Status, StatusLabel, StatusMessage, StatusColor   string
	StatusIcon                                        string
	Digi, DigiText, DigiColor                         string
	ErrorCode, ErrorDesc, StatusMsg                   string
	ShowError, ShowRC54, ShowForce                    bool
	Token, TokenLabel                                 string
	SNDone                                            bool
	Desc                                              *DescView
	VA, QR, Code, PayURL                              string
	Steps                                             []string
	Selling, Fee, AppFee, Voucher, Gross              float64
	Created                                           string
	Deadline                                          string
	ExpiryUnix                                        int64
	Field1, Field1Hint, Field2, Field2Hint            string
	Dual                                              bool
	CustomerName, WaPembeli, Email                    string
	IpaymuReference                                   string
	ShowPay                                           bool
	Review                                            ReviewForm
}

// parseStatus sama dengan parseStatus di halaman detail Next.
func parseStatus(ps string) string {
	switch ps {
	case "settlement", "capture":
		return "success"
	case "pending", "":
		return "pending"
	case "expired", "cancel", "failure", "deny", "failed":
		return "failed"
	}
	return ps
}

func terminal(ps, ds string) bool {
	return slices.Contains([]string{"expired", "cancel", "failure", "deny", "failed"}, ps) || ds == "Gagal" || ds == "failed"
}

func digiText(s string) (string, string) {
	switch s {
	case "Sukses", "success":
		return "Berhasil", "text-green-400"
	case "Gagal", "failed":
		return "Gagal", "text-red-400"
	case "Pending", "pending", "processing", "":
		return "Menunggu", "text-yellow-400"
	}
	return s, "text-yellow-400"
}

// instructions sama dengan getInstructions di halaman detail Next.
func instructions(t, method string) []string {
	switch t {
	case "bank_transfer":
		bank := strings.ToUpper(method)
		if bank == "" {
			bank = "bank"
		}
		return []string{"Buka aplikasi " + bank + " Anda", "Pilih menu Transfer / Bayar", "Pilih Virtual Account / Rekening", "Masukkan nomor Virtual Account", "Konfirmasi dan selesaikan pembayaran"}
	case "qris":
		return []string{"Buka aplikasi e-wallet Anda (GoPay, OVO, Dana, dll)", "Pilih Scan QR / QRIS", "Scan QR code di atas", "Masukkan nominal jika diminta", "Konfirmasi pembayaran"}
	case toko.TypeCardIntl:
		return []string{"Klik tombol \"Bayar Sekarang\" di bawah / Click \"Pay Now\" below",
			"Masukkan kartu Visa, Mastercard, JCB atau Amex / Enter your Visa, Mastercard, JCB or Amex card",
			"Selesaikan verifikasi 3D Secure dari bank Anda / Complete your bank's 3D Secure check",
			"Tagihan dalam rupiah (IDR); bank Anda mengonversi ke mata uang kartu / Charged in IDR; your bank converts it to your card currency"}
	case "cstore":
		return []string{"Catat kode pembayaran di atas", "Datang ke " + orText(method, "toko") + " terdekat", "Tunjukkan kode pembayaran ke kasir", "Bayar sesuai nominal yang tertera"}
	}
	return []string{"Klik tombol \"Bayar Sekarang\" di bawah", "Anda akan diarahkan ke aplikasi " + orText(method, "e-wallet"), "Konfirmasi pembayaran di aplikasi tersebut"}
}

func (h TokoPages) detail(c *web.Context, t models.Transaction) Detail {
	u := currentUser(c)
	owner := owns(c, u, t)
	now := h.Svc.Now()
	d := Detail{
		OrderID: t.OrderID, Product: orText(deref(t.ProductName), "-"), Owner: owner,
		Method: strings.ToUpper(deref(t.PaymentMethodName)), PaymentType: deref(t.PaymentType),
		Status: parseStatus(t.PaymentStatus), Digi: t.DigiflazzStatus, Terminal: terminal(t.PaymentStatus, t.DigiflazzStatus),
		ErrorCode: deref(t.LastErrorCode), StatusMsg: deref(t.StatusMessage),
		Selling: t.SellingPrice, AppFee: t.ApplicationFee, Voucher: t.VoucherDiscount, Gross: t.GrossAmount,
		Created: TanggalID(t.CreatedAt, h.Svc.Loc, false), VA: toko.PayVA(t), PayURL: toko.PayURL(t),
		IpaymuReference: deref(t.IpaymuReference),
	}
	d.CustomerNo = t.CustomerNo
	if !owner {
		d.CustomerNo = toko.MaskCustomerNo(t.CustomerNo)
	} else {
		d.CustomerName, d.WaPembeli, d.Email = deref(t.CustomerName), t.WaPembeli, deref(t.Email)
	}
	d.Fee = t.GrossAmount - t.SellingPrice + t.VoucherDiscount - t.ApplicationFee
	d.DigiText, d.DigiColor = digiText(t.DigiflazzStatus)
	if exp := orderUntil(t); exp != nil {
		d.ExpiryUnix = exp.Unix()
		d.Deadline = TanggalID(*exp, h.Svc.Loc, false)
		d.Expired = d.Status == "pending" && !exp.After(now)
	}
	if d.Status == "failed" {
		d.Expired = true
	}
	d.ErrorDesc = toko.PageErrorDescription(d.ErrorCode)
	switch d.Status {
	case "success":
		d.StatusLabel, d.StatusMessage, d.StatusColor, d.StatusIcon = "Pembayaran Berhasil", "Pembayaran telah diterima", "text-green-500", "check-circle"
	case "failed":
		msg := d.ErrorDesc
		if msg == "" {
			msg = "Transaksi tidak berhasil"
		}
		d.StatusLabel, d.StatusMessage, d.StatusColor, d.StatusIcon = "Pembayaran Gagal / Kedaluwarsa", msg, "text-red-500", "x-circle"
	default:
		d.StatusLabel, d.StatusMessage, d.StatusColor, d.StatusIcon = "Menunggu Pembayaran", "Segera selesaikan pembayaran", "text-yellow-400", "clock"
	}
	digiDone := d.Digi == "Sukses" || d.Digi == "success"
	d.ShowError = d.ErrorCode != "" && (d.Status == "failed" || (!digiDone && d.Digi != "pending"))
	d.ShowRC54 = d.ErrorCode == "54" && owner
	d.ShowForce = owner && d.ErrorCode != "" && d.ErrorCode != "54" && !digiDone && d.Digi != "pending" && d.Digi != "Pending" && t.PaymentStatus == "settlement"
	if owner {
		if sn := deref(t.SerialNumber); sn != "" {
			d.Token, d.TokenLabel, d.SNDone = sn, "Serial Number", digiDone
			if strings.Contains(sn, "/") && strings.Contains(sn, "KWH") {
				d.Token, d.TokenLabel = strings.TrimSpace(strings.SplitN(sn, "/", 2)[0]), "Token Listrik"
			}
		}
		d.Desc = descView(deref(t.DigiflazzResponse))
	}
	d.Review = reviewForm(c, t)
	if d.Status == "pending" {
		switch d.PaymentType {
		case "qris":
			if toko.QRString(t) != "" {
				d.QR = "/history/" + url.PathEscape(t.OrderID) + "/qr.png"
			}
		case "cstore":
			d.Code = orText(toko.PayVA(t), deref(t.IpaymuReference))
		}
		// Tombol Bayar tampil bila halaman ini tidak punya QR, nomor VA atau
		// kode bayar untuk ditampilkan, supaya pembeli tidak buntu.
		hasCode := (d.PaymentType == "qris" && d.QR != "") || (d.PaymentType == "cstore" && d.Code != "") ||
			(d.PaymentType == "bank_transfer" && d.VA != "")
		d.ShowPay = !hasCode
		kind := d.PaymentType
		if d.ShowPay && (kind == "qris" || kind == "cstore" || kind == "bank_transfer") {
			kind = ""
		}
		d.Steps = instructions(kind, deref(t.PaymentMethodName))
	}
	if s := serviceForTx(c.Context(), t); s != nil {
		d.Field1, d.Field1Hint = orText(s.Field1Label, "Nomor Tujuan Baru"), orText(s.Field1Placeholder, "Masukkan nomor tujuan yang benar")
		d.Dual = s.CustomerNoFormat == "dua_input" && deref(s.Field2Label) != ""
		d.Field2, d.Field2Hint = deref(s.Field2Label), orText(deref(s.Field2Placeholder), "Masukkan data")
	} else {
		d.Field1, d.Field1Hint = "Nomor Tujuan Baru", "Masukkan nomor tujuan yang benar"
	}
	return d
}

// Detail: GET /history/{orderid}. ?partial=1 hanya mengembalikan isi
// halaman untuk pembaruan realtime.
func (h TokoPages) Detail(c *web.Context) error {
	orderID := c.Param("orderid")
	t, err := h.Svc.LoadOrder(c.Context(), orderID)
	if err != nil {
		if !database.IsNotFound(err) {
			return err
		}
		c.Status(404)
		return page(c, "toko/order-missing", noIndex("Transaksi tidak ditemukan"), web.Map{"OrderID": orderID})
	}
	d := h.detail(c, t)
	if c.Query("partial") == "1" {
		c.SetHeader("Cache-Control", "no-store")
		return c.View("toko/detail-partial", web.Map{"D": d})
	}
	return page(c, "toko/detail", noIndex("Transaksi "+t.OrderID), web.Map{"D": d})
}

// Invoice: GET /history/{orderid}/invoice, invoice siap cetak/simpan PDF.
func (h TokoPages) Invoice(c *web.Context) error {
	t, err := h.Svc.LoadOrder(c.Context(), c.Param("orderid"))
	if err != nil {
		return web.Abort(404, "Transaksi tidak ditemukan")
	}
	return c.View("toko/invoice", web.Map{"D": h.detail(c, t), "Profil": models.Profil(c.Context()), "Title": "Invoice " + t.OrderID})
}

// Retry: POST /history/{orderid}/retry (form perbaiki nomor RC 54 atau
// tombol Proses Ulang).
func (h TokoPages) Retry(c *web.Context) error {
	orderID := c.Param("orderid")
	back := "/history/" + url.PathEscape(orderID)
	t, status, msg := h.API.retryCheck(c, orderID)
	if status == 409 {
		msg = "RC tidak bisa di-retry"
	}
	if status != 0 {
		c.Session().Flash("error", msg)
		return c.Redirect(back)
	}
	no := strings.TrimSpace(c.Form("customer_no"))
	if no == "" {
		no = toko.JoinCustomerNo(deref(t.ProductType), c.Form("field1"), c.Form("field2"))
	}
	if no == "" || len(no) > 100 {
		c.Session().Flash("error", "Masukkan nomor tujuan baru")
		return c.Redirect(back)
	}
	if _, err := h.Svc.RetryWithNumber(c.Context(), t, no, t.Provider); err != nil {
		ce, ok := toko.IsCheckoutError(err)
		if !ok {
			return err
		}
		c.Session().Flash("error", ce.Message)
		return c.Redirect(back)
	}
	c.Session().Flash("status", "Nomor diperbarui, transaksi akan diproses ulang")
	return c.Redirect(back)
}

// ---- DescDetail ----

var prabayarSKU = []string{"pulsa", "data", "game", "voucher", "tsel", "xl", "axis", "tri", "isat", "smartfren"}

type descField struct {
	key, label string
	rupiah     bool
	mono       bool
}

type descConfig struct {
	label  string
	fields []descField
	cols   []descField
}

var rootFields = []descField{
	{key: "customer_name", label: "Nama Pelanggan"},
	{key: "customer_no", label: "Nomor Pelanggan"},
	{key: "periode", label: "Periode"},
	{key: "admin", label: "Biaya Admin", rupiah: true},
	{key: "selling_price", label: "Harga Jual", rupiah: true},
	{key: "sn", label: "Serial Number / Token", mono: true},
}

var descConfigs = map[string]descConfig{
	"pln": {"Tagihan PLN", []descField{{key: "tarif", label: "Tarif"}, {key: "daya", label: "Daya (VA)"}, {key: "lembar_tagihan", label: "Lembar Tagihan"}},
		[]descField{{key: "periode", label: "Periode"}, {key: "nilai_tagihan", label: "Nilai Tagihan", rupiah: true}, {key: "admin", label: "Admin", rupiah: true}, {key: "denda", label: "Denda", rupiah: true}, {key: "meter_awal", label: "Meter Awal"}, {key: "meter_akhir", label: "Meter Akhir"}}},
	"pdam": {"Tagihan PDAM", []descField{{key: "tarif", label: "Tarif"}, {key: "lembar_tagihan", label: "Lembar Tagihan"}, {key: "alamat", label: "Alamat"}, {key: "jatuh_tempo", label: "Jatuh Tempo"}},
		[]descField{{key: "periode", label: "Periode"}, {key: "nilai_tagihan", label: "Nilai Tagihan", rupiah: true}, {key: "denda", label: "Denda", rupiah: true}, {key: "biaya_lain", label: "Biaya Lain", rupiah: true}, {key: "meter_awal", label: "Meter Awal"}, {key: "meter_akhir", label: "Meter Akhir"}}},
	"internet": {"Tagihan Internet", []descField{{key: "lembar_tagihan", label: "Lembar Tagihan"}},
		[]descField{{key: "periode", label: "Periode"}, {key: "nilai_tagihan", label: "Nilai Tagihan", rupiah: true}, {key: "admin", label: "Admin", rupiah: true}}},
	"bpjs": {"BPJS Kesehatan", []descField{{key: "jumlah_peserta", label: "Jumlah Peserta"}, {key: "lembar_tagihan", label: "Lembar Tagihan"}, {key: "alamat", label: "Alamat"}},
		[]descField{{key: "periode", label: "Periode"}}},
	"multifinance": {"Multifinance", []descField{{key: "lembar_tagihan", label: "Lembar Tagihan"}, {key: "item_name", label: "Nama Kendaraan"}, {key: "no_rangka", label: "No. Rangka", mono: true}, {key: "no_pol", label: "No. Polisi", mono: true}, {key: "tenor", label: "Tenor (bulan)"}},
		[]descField{{key: "periode", label: "Periode"}, {key: "denda", label: "Denda", rupiah: true}, {key: "biaya_lain", label: "Biaya Lain", rupiah: true}}},
	"pbb": {"PBB", []descField{{key: "lembar_tagihan", label: "Lembar Tagihan"}, {key: "alamat", label: "Alamat"}, {key: "tahun_pajak", label: "Tahun Pajak"}, {key: "kelurahan", label: "Kelurahan"}, {key: "kecamatan", label: "Kecamatan"}, {key: "kab_kota", label: "Kab/Kota"}, {key: "luas_tanah", label: "Luas Tanah"}, {key: "luas_gedung", label: "Luas Gedung"}}, nil},
	"pgas": {"Gas Negara / Petragas", []descField{{key: "lembar_tagihan", label: "Lembar Tagihan"}, {key: "alamat", label: "Alamat"}},
		[]descField{{key: "periode", label: "Periode"}, {key: "meter_awal", label: "Meter Awal"}, {key: "meter_akhir", label: "Meter Akhir"}, {key: "usage", label: "Pemakaian (m³)"}}},
	"tv": {"TV Berlangganan", []descField{{key: "lembar_tagihan", label: "Lembar Tagihan"}},
		[]descField{{key: "periode", label: "Periode"}, {key: "nilai_tagihan", label: "Nilai Tagihan", rupiah: true}, {key: "no_ref", label: "No. Ref"}}},
	"bpjstk":      {"BPJS Ketenagakerjaan", []descField{{key: "lembar_tagihan", label: "Lembar Tagihan"}, {key: "kode_iuran", label: "Kode Iuran", mono: true}, {key: "kode_program", label: "Kode Program"}, {key: "jkk", label: "JKK", rupiah: true}, {key: "jkm", label: "JKM", rupiah: true}, {key: "jht", label: "JHT", rupiah: true}, {key: "kantor_cabang", label: "Kantor Cabang"}, {key: "tgl_efektif", label: "Tgl Efektif"}, {key: "tgl_expired", label: "Tgl Expired"}}, nil},
	"bpjstkpu":    {"BPJS TK Pekerja Upah", []descField{{key: "lembar_tagihan", label: "Lembar Tagihan"}, {key: "kode_iuran", label: "Kode Iuran", mono: true}, {key: "npp", label: "NPP", mono: true}, {key: "jht", label: "JHT", rupiah: true}, {key: "jkk", label: "JKK", rupiah: true}, {key: "jkm", label: "JKM", rupiah: true}, {key: "jpk", label: "JPK", rupiah: true}, {key: "jpn", label: "JPN", rupiah: true}, {key: "kode_divisi", label: "Kode Divisi"}}, nil},
	"emoney":      {"E-Money", []descField{{key: "lembar_tagihan", label: "Lembar Tagihan"}}, nil},
	"samsat":      {"Samsat / Pajak Kendaraan", []descField{{key: "alamat", label: "Alamat"}, {key: "nomor_identitas", label: "No. Identitas", mono: true}, {key: "nomor_rangka", label: "No. Rangka", mono: true}, {key: "nomor_mesin", label: "No. Mesin", mono: true}, {key: "nomor_polisi", label: "No. Polisi", mono: true}, {key: "merek_kb", label: "Merek"}, {key: "model_kb", label: "Model"}, {key: "tahun_buatan", label: "Tahun"}, {key: "tgl_akhir_pajak_baru", label: "Batas Pajak"}, {key: "biaya_pokok_pkb", label: "PKB Pokok", rupiah: true}, {key: "biaya_pokok_swd", label: "SWD Pokok", rupiah: true}, {key: "biaya_denda_pkb", label: "Denda PKB", rupiah: true}}, nil},
	"pajakdaerah": {"Pajak Daerah", []descField{{key: "lembar_tagihan", label: "Lembar Tagihan"}, {key: "alamat", label: "Alamat"}, {key: "tahun_pajak", label: "Tahun Pajak"}, {key: "kelurahan", label: "Kelurahan"}, {key: "kecamatan", label: "Kecamatan"}, {key: "kab_kota", label: "Kab/Kota"}, {key: "provinsi", label: "Provinsi"}, {key: "luas_tanah", label: "Luas Tanah"}, {key: "luas_gedung", label: "Luas Gedung"}}, nil},
}

func resolveDesc(sku string) *descConfig {
	sku = strings.ToLower(sku)
	if sku == "" {
		return nil
	}
	if c, ok := descConfigs[sku]; ok {
		return &c
	}
	keys := make([]string, 0, len(descConfigs))
	for k := range descConfigs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if strings.HasPrefix(sku, k) {
			c := descConfigs[k]
			return &c
		}
	}
	return nil
}

func valueText(v any, rupiah bool) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		if rupiah {
			if f, err := strconv.ParseFloat(x, 64); err == nil {
				return "Rp " + rupiahNum(f)
			}
		}
		return x
	case float64:
		if rupiah {
			return "Rp " + rupiahNum(x)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func titleCase(k string) string {
	words := strings.Fields(strings.ReplaceAll(k, "_", " "))
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// descView menyusun rincian tagihan dari digiflazz_response. Harga pokok
// (harga beli dari provider) tidak ditampilkan ke pembeli.
func descView(raw string) *DescView {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var parsed map[string]any
	if json.Unmarshal([]byte(raw), &parsed) != nil {
		return nil
	}
	inner := parsed
	if d, ok := parsed["data"].(map[string]any); ok {
		inner = d
	}
	sku, _ := inner["buyer_sku_code"].(string)
	desc, _ := inner["desc"].(map[string]any)
	cfg := resolveDesc(sku)
	prabayar := false
	for _, p := range prabayarSKU {
		if strings.HasPrefix(strings.ToLower(sku), p) {
			prabayar = true
		}
	}
	if prabayar && len(desc) == 0 {
		return nil
	}
	v := &DescView{Label: "Detail Transaksi"}
	if cfg != nil {
		v.Label = cfg.label
	}
	add := func(label string, val any, rupiah, mono bool) {
		s := valueText(val, rupiah)
		if s == "" || s == "0" {
			return
		}
		v.Rows = append(v.Rows, InfoRow{Label: label, Value: s, Mono: mono})
	}
	for _, f := range rootFields {
		if f.key == "sn" && prabayar {
			continue
		}
		add(f.label, inner[f.key], f.rupiah, f.mono)
	}
	if cfg != nil {
		for _, f := range cfg.fields {
			add(f.label, desc[f.key], f.rupiah, f.mono)
		}
	} else {
		keys := make([]string, 0, len(desc))
		for k := range desc {
			if k != "detail" {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			add(titleCase(k), desc[k], false, false)
		}
	}
	if cfg != nil && len(cfg.cols) > 0 {
		rows, _ := desc["detail"].([]any)
		var cols []descField
		for _, c := range cfg.cols {
			for _, r := range rows {
				if m, ok := r.(map[string]any); ok && valueText(m[c.key], false) != "" {
					cols = append(cols, c)
					break
				}
			}
		}
		for _, c := range cols {
			v.Cols = append(v.Cols, c.label)
		}
		for _, r := range rows {
			m, _ := r.(map[string]any)
			var line []string
			for _, c := range cols {
				s := valueText(m[c.key], c.rupiah)
				if s == "" {
					s = "-"
				}
				line = append(line, s)
			}
			if len(line) > 0 {
				v.Detail = append(v.Detail, line)
			}
		}
	}
	if len(v.Rows) == 0 && len(v.Detail) == 0 {
		return nil
	}
	return v
}
