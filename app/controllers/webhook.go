package controllers

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/Ardiputra614/arves-go/middleware"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/ipaymu"
	"arvemart-go/app/services/midtrans"
	"arvemart-go/app/services/toko"
	"arvemart-go/app/services/tripay"
	"arvemart-go/app/services/vip"
)

// callbackValues membaca callback sebagai JSON, atau form
// (application/x-www-form-urlencoded) yang juga dipakai iPaymu.
func callbackValues(raw []byte) (map[string]string, bool) {
	out := map[string]string{}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err == nil {
		for k, v := range m {
			out[k] = vip.Str(v)
		}
		return out, true
	}
	q, err := url.ParseQuery(string(raw))
	if err != nil || len(q) == 0 {
		return nil, false
	}
	for k := range q {
		out[k] = q.Get(k)
	}
	return out, true
}

func envFlag(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on", "required":
		return true
	}
	return false
}

// WebhookIpaymu: POST /api/webhook/ipaymu. Status pembayaran selalu
// dikonfirmasi ulang ke iPaymu (sumber kebenaran). Tanda tangan yang
// dikirim tetapi salah ditolak; IPAYMU_CALLBACK_SIGNATURE=required
// mewajibkannya ada.
func (h TokoAPI) WebhookIpaymu(c *web.Context) error {
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 64<<10))
	if err != nil {
		return fail(c, 400, "Invalid JSON")
	}
	client := h.Svc.IPaymu()
	sig := c.Header("X-Signature")
	if sig == "" {
		sig = c.Header("signature")
	}
	if sig != "" && !ipaymu.VerifyCallback(client.VA, client.APIKey, raw, sig) {
		c.Logger().Warn("iPaymu callback: tanda tangan salah")
		return fail(c, 401, "Invalid signature")
	}
	if sig == "" && envFlag("IPAYMU_CALLBACK_SIGNATURE") {
		return fail(c, 401, "Invalid signature")
	}
	cb, ok := callbackValues(raw)
	if !ok {
		return fail(c, 400, "Invalid JSON")
	}
	orderID := cb["reference_id"]
	if orderID == "" {
		return fail(c, 400, "reference_id is empty")
	}
	ctx := c.Context()
	t, err := h.Svc.LoadOrder(ctx, orderID)
	if err != nil {
		c.Logger().Warn("iPaymu callback: transaksi tidak ditemukan", "order", orderID)
		return fail(c, 404, "Transaction not found")
	}
	trxID := cb["trx_id"]
	verified, desc, data, err := client.CheckStatus(ctx, trxID)
	if err != nil {
		c.Logger().Warn("iPaymu callback: gagal konfirmasi status", "order", orderID, "error", err)
		return c.JSON(200, web.Map{"status": "pending_verification", "message": "Callback diterima, menunggu konfirmasi status"})
	}
	// trx_id harus milik pesanan ini, supaya pembayaran pesanan murah tidak
	// bisa dipakai untuk melunasi pesanan lain: ReferenceId dari iPaymu sama
	// dengan order id, atau trx_id/SessionId sama dengan yang dicatat saat
	// pesanan dibuat. Nominal (jika iPaymu mengirimnya) tidak boleh kurang.
	if !ipaymuOwns(t, data, trxID) {
		c.Logger().Warn("iPaymu callback: transaksi iPaymu bukan milik pesanan ini", "order", orderID, "ref", data.String("ReferenceId"))
		return fail(c, 400, "Reference mismatch")
	}
	for _, k := range []string{"Amount", "Total"} {
		if v := data.String(k); v != "" {
			if amt, err := strconv.ParseFloat(v, 64); err == nil && amt+1 < math.Round(t.GrossAmount) {
				c.Logger().Warn("iPaymu callback: nominal kurang", "order", orderID, "amount", amt)
				return fail(c, 400, "Amount mismatch")
			}
			break
		}
	}
	status := ipaymu.MapStatus(verified, cb["status"])
	// Pesanan yang sudah lunas tidak turun status karena callback terlambat.
	if t.PaymentStatus == "settlement" && status != "settlement" {
		status = "settlement"
	}
	resp, _ := json.Marshal(map[string]any{
		"reference_id": cb["reference_id"], "sid": cb["sid"], "callback_status": cb["status"],
		"verified_status": verified, "verified_status_desc": desc, "transactionId": trxID,
		"via": cb["via"], "channel": cb["channel"], "total": cb["total"],
	})
	vals := map[string]any{"payment_status": status, "ipaymu_response": string(resp), "ipaymu_reference": nullStr(trxID)}
	if status != "settlement" {
		// Callback lain yang datang bersamaan tidak boleh menurunkan
		// pesanan yang baru saja lunas.
		if _, err := h.Svc.Transactions().Where("id", t.ID).Where("payment_status", "!=", "settlement").Update(ctx, vals); err != nil {
			return err
		}
	} else if err := h.settle(c, t, vals, trxID); err != nil {
		return err
	}
	h.Svc.PublishID(ctx, t.ID)
	if status == "settlement" {
		h.Svc.Dispatch(ctx, t.ID, 0)
	}
	return c.JSON(200, web.Map{"status": status, "message": "iPaymu callback processed"})
}

// ipaymuOwns memeriksa bahwa transaksi iPaymu yang sudah dicek ulang memang
// milik pesanan t.
func ipaymuOwns(t models.Transaction, data ipaymu.Data, trxID string) bool {
	if ref := data.String("ReferenceId"); ref != "" {
		return ref == t.OrderID
	}
	stored := deref(t.IpaymuSessionID)
	if stored == "" {
		stored = deref(t.IpaymuReference)
	}
	if stored == "" {
		return false
	}
	return stored == trxID || stored == data.String("SessionId") || stored == data.String("SessionID")
}

// settle menandai pesanan lunas lewat toko.Service.Settle (dipakai bersama
// webhook iPaymu dan Midtrans).
func (h TokoAPI) settle(c *web.Context, t models.Transaction, vals map[string]any, trxID string) error {
	return h.Svc.Settle(c.Context(), t, vals, trxID)
}

// WebhookMidtrans: POST /api/webhook/midtrans. signature_key notifikasi
// (SHA512 dengan server key) wajib cocok; status selalu dicek ulang lewat GET
// Status Midtrans sebelum pesanan ditandai lunas, isi notifikasi tidak pernah
// dipercaya. Jawaban bukan 2xx membuat Midtrans mengirim ulang.
func (h TokoAPI) WebhookMidtrans(c *web.Context) error {
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 64<<10))
	if err != nil {
		return fail(c, 400, "Invalid JSON")
	}
	var n midtrans.Notification
	if err := json.Unmarshal(raw, &n); err != nil || n.OrderID == "" || n.StatusCode == "" || n.GrossAmount == "" {
		return fail(c, 400, "Invalid notification")
	}
	client := h.Svc.Midtrans()
	if !client.ValidSignature(n.OrderID, n.StatusCode, n.GrossAmount, n.SignatureKey) {
		c.Logger().Warn("Midtrans notification: tanda tangan salah", "order", n.OrderID)
		return fail(c, 401, "Invalid signature")
	}
	ctx := c.Context()
	t, err := h.Svc.LoadOrder(ctx, n.OrderID)
	if err != nil || !toko.IsMidtrans(t) {
		// Misalnya tombol tes notifikasi di dashboard Midtrans. Dijawab 200
		// supaya tidak dikirim ulang.
		c.Logger().Info("Midtrans notification: pesanan Midtrans tidak ditemukan", "order", n.OrderID)
		return c.JSON(200, web.Map{"status": "ignored", "message": "Transaction not found"})
	}
	status, err := h.Svc.MidtransVerify(ctx, t)
	switch {
	case errors.Is(err, toko.ErrMidtransMismatch):
		return fail(c, 400, "Reference mismatch")
	case errors.Is(err, toko.ErrMidtransAmount):
		return fail(c, 400, "Amount mismatch")
	case err != nil:
		c.Logger().Warn("Midtrans notification: gagal konfirmasi status", "order", n.OrderID, "error", err)
		return fail(c, 503, "Status belum bisa dikonfirmasi")
	}
	return c.JSON(200, web.Map{"status": status, "message": "Midtrans notification processed"})
}

// WebhookTripay: POST /api/webhook/tripay. X-Callback-Signature (HMAC-
// SHA256 body mentah dengan private key) wajib cocok; event selain
// payment_status diabaikan. Status selalu dicek ulang lewat
// transaction/detail Tripay dengan reference milik pesanan, isi callback
// tidak pernah dipercaya. Tripay menunggu jawaban {"success": true}.
func (h TokoAPI) WebhookTripay(c *web.Context) error {
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 64<<10))
	if err != nil {
		return c.JSON(400, web.Map{"success": false, "message": "Invalid JSON"})
	}
	if !h.Svc.Tripay().ValidCallback(raw, c.Header("X-Callback-Signature")) {
		c.Logger().Warn("Tripay callback: tanda tangan salah")
		return c.JSON(401, web.Map{"success": false, "message": "Invalid signature"})
	}
	if ev := c.Header("X-Callback-Event"); ev != "" && ev != "payment_status" {
		return c.JSON(200, web.Map{"success": true, "message": "event diabaikan"})
	}
	var cb tripay.Callback
	if err := json.Unmarshal(raw, &cb); err != nil || cb.Reference == "" || cb.MerchantRef == "" {
		return c.JSON(400, web.Map{"success": false, "message": "Invalid callback"})
	}
	ctx := c.Context()
	t, err := h.Svc.LoadOrder(ctx, cb.MerchantRef)
	if err != nil || !toko.IsTripay(t) {
		c.Logger().Info("Tripay callback: pesanan Tripay tidak ditemukan", "order", cb.MerchantRef)
		return c.JSON(200, web.Map{"success": true, "message": "Transaction not found"})
	}
	// Reference di callback harus milik pesanan ini (dicatat saat checkout).
	if !strings.EqualFold(cb.Reference, deref(t.TripayReference)) {
		c.Logger().Warn("Tripay callback: reference bukan milik pesanan ini", "order", cb.MerchantRef)
		return c.JSON(400, web.Map{"success": false, "message": "Reference mismatch"})
	}
	status, err := h.Svc.TripayVerify(ctx, t)
	switch {
	case errors.Is(err, toko.ErrTripayMismatch):
		return c.JSON(400, web.Map{"success": false, "message": "Reference mismatch"})
	case errors.Is(err, toko.ErrTripayAmount):
		return c.JSON(400, web.Map{"success": false, "message": "Amount mismatch"})
	case err != nil:
		c.Logger().Warn("Tripay callback: gagal konfirmasi status", "order", cb.MerchantRef, "error", err)
		return c.JSON(503, web.Map{"success": false, "message": "Status belum bisa dikonfirmasi"})
	}
	return c.JSON(200, web.Map{"success": true, "status": status})
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// vipExpectedSign adalah md5(API ID + API KEY), atau VIP_RESELLER_SIGN.
func vipExpectedSign() string {
	if s := strings.TrimSpace(os.Getenv("VIP_RESELLER_SIGN")); s != "" {
		return s
	}
	id, key := strings.TrimSpace(os.Getenv("VIP_RESELLER_API_ID")), strings.TrimSpace(os.Getenv("VIP_RESELLER_API_KEY"))
	if id == "" || key == "" {
		return ""
	}
	return vip.MD5(id + key)
}

// WebhookVIP: POST /api/webhook/vipreseller. Di production hanya IP di
// VIP_RESELLER_WEBHOOK_IPS (bawaan 178.248.73.218) yang diterima; header
// X-Client-Signature yang salah selalu ditolak.
func (h TokoAPI) WebhookVIP(c *web.Context) error {
	ip := middleware.ClientIP(c.Request)
	ips := os.Getenv("VIP_RESELLER_WEBHOOK_IPS")
	if strings.TrimSpace(ips) == "" {
		ips = "178.248.73.218"
	}
	var allowed []string
	for _, s := range strings.Split(ips, ",") {
		if s = strings.TrimSpace(s); s != "" {
			allowed = append(allowed, s)
		}
	}
	if h.App.Config.IsProduction() && !slices.Contains(allowed, ip) {
		c.Logger().Warn("VIP-Reseller webhook dari IP tidak dikenal", "ip", ip)
		return fail(c, 403, "Forbidden")
	}
	if sig := c.Header("X-Client-Signature"); sig != "" {
		want := vipExpectedSign()
		if want == "" || subtle.ConstantTimeCompare([]byte(sig), []byte(want)) != 1 {
			c.Logger().Warn("VIP-Reseller webhook: tanda tangan salah")
			return fail(c, 403, "Invalid signature")
		}
	} else if envFlag("VIP_RESELLER_WEBHOOK_REQUIRE_SIGNATURE") {
		return fail(c, 403, "Invalid signature")
	}
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 256<<10))
	if err != nil {
		return fail(c, 400, "Invalid callback")
	}
	var cb struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &cb); err != nil {
		return fail(c, 400, "Invalid callback")
	}
	d := vip.Response{Data: cb.Data}.Order()
	ctx := c.Context()
	if d.TrxID == "" {
		return c.JSON(200, web.Map{"status": "ok"})
	}
	t, err := h.Svc.Transactions().Where("provider_trx_id", d.TrxID).First(ctx)
	if err != nil {
		c.Logger().Warn("VIP-Reseller webhook: transaksi tidak ditemukan", "trxid", d.TrxID)
		return c.JSON(200, web.Map{"status": "ok"})
	}
	c.Logger().Info("VIP-Reseller webhook", "order", t.OrderID, "status", d.Status)
	_, _ = h.Svc.Transactions().Where("id", t.ID).Update(ctx, map[string]any{"digiflazz_callback": string(raw)})
	if err := h.Svc.ApplyProviderStatus(ctx, t, d); err != nil {
		return err
	}
	return c.JSON(200, web.Map{"status": "ok"})
}
