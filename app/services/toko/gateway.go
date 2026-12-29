package toko

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/packages/payment"

	"arvemart-go/app/models"
)

// Tripay, Midtrans dan iPaymu dipanggil lewat paket payment ARVES GO, AidiPay
// lewat app/services/aidipay dengan bentuk yang sama. Berkas ini hanya
// menerjemahkan antara toko dan gateway.

// Pesan bila kunci gateway kosong, sama dengan Next.
var belumDiatur = map[string]string{
	GatewayTripay:   "Tripay credentials not configured",
	GatewayMidtrans: "Midtrans credentials not configured",
	GatewayIPaymu:   "iPaymu credentials not configured",
	GatewayAidiPay:  "AidiPay credentials not configured",
}

// ipaymuFromEnv menerima env lama toko: IPAYMU_SANDBOX (true/false, kosong
// mengikuti APP_ENV) dan IPAYMU_CALLBACK_SIGNATURE=required.
func ipaymuFromEnv() *payment.IPaymu {
	p := payment.IPaymuFromEnv()
	if os.Getenv("IPAYMU_BASE_URL") == "" {
		switch strings.ToLower(strings.TrimSpace(os.Getenv("IPAYMU_SANDBOX"))) {
		case "false", "0":
			p.BaseURL = "https://my.ipaymu.com/api/v2"
		case "":
		default:
			p.BaseURL = "https://sandbox.ipaymu.com/api/v2"
		}
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("IPAYMU_CALLBACK_SIGNATURE"))) {
	case "1", "true", "yes", "on", "required":
		p.NeedSignature = true
	}
	return p
}

// gatewayOrder menyusun permintaan pembayaran dari pesanan toko.
func gatewayOrder(q Quote, b Body, orderID, baseURL, webhook string) payment.Order {
	o := payment.Order{
		ID: orderID, Amount: int64(math.Round(q.Gross)), Item: q.Product.ProductName,
		Method: strings.ToLower(q.Method.Code), Kind: payment.Page,
		Name: b.Str("customer_name"), Email: b.Str("email"), Phone: b.Str("wa_pembeli"),
		NotifyURL: baseURL + "/api/webhook/" + webhook, ReturnURL: baseURL + "/history/" + orderID,
	}
	if o.Phone == "" {
		o.Phone = "6281234567890" // gateway menolak nomor kosong
	}
	switch q.Method.Type {
	case "bank_transfer":
		o.Kind = payment.VA
	case "qris":
		o.Kind = payment.QRIS
	case "cstore":
		o.Kind = payment.Store
	}
	return o
}

// paymentStatus mengubah status gateway menjadi payment_status toko. Refund
// dan status yang tidak dikenal mengembalikan "" (tidak diubah).
func paymentStatus(s payment.Status) string {
	switch s.State {
	case payment.Paid:
		return "settlement"
	case payment.Pending:
		return "pending"
	case payment.Expired:
		return "expired"
	case payment.Failed:
		if s.Detail == "cancel" || s.Detail == "deny" { // Midtrans
			return s.Detail
		}
		return "failed"
	}
	return ""
}

// IPaymuStatus sama dengan paymentStatus, dengan aturan lama toko: refund
// dihitung gagal dan status yang tidak dikenal menunggu.
func IPaymuStatus(s payment.Status) string {
	switch s.State {
	case payment.Refunded:
		return "failed"
	case payment.Unknown:
		return "pending"
	}
	return paymentStatus(s)
}

// IPaymuOwns memeriksa bahwa transaksi iPaymu yang sudah dicek ulang memang
// milik pesanan t.
func IPaymuOwns(t models.Transaction, s payment.Status) bool {
	if s.OrderID != "" {
		return s.OrderID == t.OrderID
	}
	stored := deref(t.IpaymuSessionID)
	if stored == "" {
		stored = deref(t.IpaymuReference)
	}
	if stored == "" {
		return false
	}
	var d map[string]any
	_ = json.Unmarshal(s.Raw, &d)
	return stored == s.ID || stored == d["SessionId"] || stored == d["SessionID"]
}

// IPaymuCukup memeriksa nominal hasil cek iPaymu: tidak boleh kurang dari
// tagihan. iPaymu tidak selalu mengirim nominalnya; hanya jawaban tanpa
// nominal sama sekali yang dilewati.
func IPaymuCukup(t models.Transaction, s payment.Status) bool {
	if s.Amount == 0 {
		var d map[string]any
		_ = json.Unmarshal(s.Raw, &d)
		_, amount := d["Amount"]
		_, total := d["Total"]
		return !amount && !total
	}
	return float64(s.Amount)+1 >= math.Round(t.GrossAmount)
}

// batasBayar memakai batas waktu dari gateway, atau d dari sekarang.
func (s *Service) batasBayar(p payment.Payment, d time.Duration) *time.Time {
	if p.ExpiresAt != nil {
		return p.ExpiresAt
	}
	e := s.Now().UTC().Add(d)
	return &e
}
