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
	"strings"

	"github.com/Ardiputra614/arves-go/middleware"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/aidipay"
	"arvemart-go/app/services/payment"
	"arvemart-go/app/services/toko"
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
	ref, err := client.Notice(c.Request, raw)
	if errors.Is(err, payment.ErrSignature) {
		c.Logger().Warn("iPaymu callback: tanda tangan salah")
		return fail(c, 401, "Invalid signature")
	}
	cb, ok := callbackValues(raw)
	if !ok {
		return fail(c, 400, "Invalid JSON")
	}
	orderID, trxID := cb["reference_id"], ref.ID
	if orderID == "" {
		return fail(c, 400, "reference_id is empty")
	}
	ctx := c.Context()
	t, err := h.Svc.LoadOrder(ctx, orderID)
	if err != nil {
		c.Logger().Warn("iPaymu callback: transaksi tidak ditemukan", "order", orderID)
		return fail(c, 404, "Transaction not found")
	}
	st, err := client.Status(ctx, ref)
	if err != nil {
		c.Logger().Warn("iPaymu callback: gagal konfirmasi status", "order", orderID, "error", err)
		return c.JSON(200, web.Map{"status": "pending_verification", "message": "Callback diterima, menunggu konfirmasi status"})
	}
	// trx_id harus milik pesanan ini, supaya pembayaran pesanan murah tidak
	// bisa dipakai untuk melunasi pesanan lain: ReferenceId dari iPaymu sama
	// dengan order id, atau trx_id/SessionId sama dengan yang dicatat saat
	// pesanan dibuat. Nominal (jika iPaymu mengirimnya) tidak boleh kurang.
	if !toko.IPaymuOwns(t, st) {
		c.Logger().Warn("iPaymu callback: transaksi iPaymu bukan milik pesanan ini", "order", orderID, "ref", st.OrderID)
		return fail(c, 400, "Reference mismatch")
	}
	if !toko.IPaymuCukup(t, st) {
		c.Logger().Warn("iPaymu callback: nominal kurang", "order", orderID, "amount", st.Amount)
		return fail(c, 400, "Amount mismatch")
	}
	status := toko.IPaymuStatus(st)
	// Pesanan yang sudah lunas tidak turun status karena callback terlambat.
	if t.PaymentStatus == "settlement" && status != "settlement" {
		status = "settlement"
	}
	resp, _ := json.Marshal(map[string]any{
		"reference_id": cb["reference_id"], "sid": cb["sid"], "callback_status": cb["status"],
		"verified_status": st.State, "verified_status_desc": st.Detail, "transactionId": trxID,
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
	n, err := h.Svc.Midtrans().Notice(c.Request, raw)
	if errors.Is(err, payment.ErrSignature) {
		c.Logger().Warn("Midtrans notification: tanda tangan salah")
		return fail(c, 401, "Invalid signature")
	}
	if err != nil {
		return fail(c, 400, "Invalid notification")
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
	cb, err := h.Svc.Tripay().Notice(c.Request, raw)
	if errors.Is(err, payment.ErrSignature) {
		c.Logger().Warn("Tripay callback: tanda tangan salah")
		return c.JSON(401, web.Map{"success": false, "message": "Invalid signature"})
	}
	if ev := c.Header("X-Callback-Event"); ev != "" && ev != "payment_status" {
		return c.JSON(200, web.Map{"success": true, "message": "event diabaikan"})
	}
	if err != nil {
		return c.JSON(400, web.Map{"success": false, "message": "Invalid callback"})
	}
	ctx := c.Context()
	t, err := h.Svc.LoadOrder(ctx, cb.OrderID)
	if err != nil || !toko.IsTripay(t) {
		c.Logger().Info("Tripay callback: pesanan Tripay tidak ditemukan", "order", cb.OrderID)
		return c.JSON(200, web.Map{"success": true, "message": "Transaction not found"})
	}
	// Reference di callback harus milik pesanan ini (dicatat saat checkout).
	if !strings.EqualFold(cb.ID, deref(t.TripayReference)) {
		c.Logger().Warn("Tripay callback: reference bukan milik pesanan ini", "order", cb.OrderID)
		return c.JSON(400, web.Map{"success": false, "message": "Reference mismatch"})
	}
	status, err := h.Svc.TripayVerify(ctx, t)
	switch {
	case errors.Is(err, toko.ErrTripayMismatch):
		return c.JSON(400, web.Map{"success": false, "message": "Reference mismatch"})
	case errors.Is(err, toko.ErrTripayAmount):
		return c.JSON(400, web.Map{"success": false, "message": "Amount mismatch"})
	case err != nil:
		c.Logger().Warn("Tripay callback: gagal konfirmasi status", "order", cb.OrderID, "error", err)
		return c.JSON(503, web.Map{"success": false, "message": "Status belum bisa dikonfirmasi"})
	}
	return c.JSON(200, web.Map{"success": true, "status": status})
}

// WebhookAidiPay: callback pembayaran dan PPOB AidiPay. Callback URL project
// AidiPay diisi /api/webhook/aidipay; AidiPay menambahkan sendiri
// /v1.0/transfer-va/payment, /v1.0/qr/qr-mpm-notify atau
// /v1.0/emoney/notify. X-AidiPay-Signature (HMAC-SHA256 dengan webhook
// secret) wajib cocok. Status pembayaran selalu dicek ulang ke AidiPay.
func (h TokoAPI) WebhookAidiPay(c *web.Context) error {
	jawab := func(status int, code, msg string) error {
		return c.JSON(status, web.Map{"responseCode": code, "responseMessage": msg})
	}
	ok := func() error { return jawab(200, "2000000", "Successful") }
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 64<<10))
	if err != nil {
		return jawab(400, "4000000", "Invalid body")
	}
	client := h.Svc.AidiPay()
	ctx := c.Context()
	var ev struct {
		Type string `json:"event_type"`
		// Di bawah ini hanya ada di callback format AidiPay.
		UUID      string  `json:"transaction_uuid"`
		Reference string  `json:"reference_no"`
		Status    string  `json:"status"`
		Amount    float64 `json:"amount"`
	}
	_ = json.Unmarshal(raw, &ev)
	if err := client.Verify(c.Request, raw); err != nil &&
		!(ev.Type == aidipay.Event && h.Svc.AidiPayPPOB().VerifyPPOB(c.Request.Header.Get("X-AidiPay-Signature"), raw)) {
		c.Logger().Warn("AidiPay callback: tanda tangan salah", "webhook_secret_terisi", client.WebhookSecret != "")
		return jawab(401, "4010000", "Invalid signature")
	}
	if ev.Type == aidipay.Event {
		err := h.Svc.AidiPayCallback(ctx, raw)
		if errors.Is(err, toko.ErrAidiPayUnknown) {
			c.Logger().Warn("AidiPay callback PPOB: transaksi tidak ditemukan")
			return ok()
		}
		if err != nil {
			return err
		}
		return ok()
	}
	ref, err := client.Notice(c.Request, raw)
	if err != nil {
		// Tanda tangannya benar tetapi bukan kabar pesanan toko (misalnya isi
		// saldo). Dijawab 200: diulang pun isinya sama, dan AidiPay mencatat
		// selain 2xx sebagai callback gagal.
		c.Logger().Warn("AidiPay callback: tidak memuat nomor pesanan, diabaikan", "event", ev.Type)
		return ok()
	}
	// Nomor pembayaran yang disebut callback: referensi atau nomor VA.
	references := []string{ref.ID[strings.LastIndexByte(ref.ID, '|')+1:], ev.Reference, ev.UUID}
	t, err := h.Svc.LoadOrder(ctx, ref.OrderID)
	if err != nil || !toko.IsAidiPay(t) {
		found := false
		if t, found = h.Svc.AidiPayOrder(ctx, references...); !found {
			c.Logger().Warn("AidiPay callback: pesanan AidiPay tidak ditemukan", "order", ref.OrderID, "reference", ev.Reference, "status", ev.Status)
			return ok()
		}
		ref.OrderID = t.OrderID
	}
	// Callback format AidiPay tidak selalu membawa reference yang sama; status
	// tetap dicek ulang dengan reference milik pesanan.
	if ev.UUID == "" && !toko.SameAidiPayPayment(deref(t.AidiPayReference), ref.ID) {
		c.Logger().Warn("AidiPay callback: reference bukan milik pesanan ini", "order", ref.OrderID)
		return jawab(400, "4000000", "Reference mismatch")
	}
	status, err := h.Svc.AidiPayVerify(ctx, t)
	// Callback PAID format AidiPay yang belum dibenarkan cek status tetap
	// melunasi, asal nomor dan nominalnya milik pesanan ini.
	if ev.UUID != "" && strings.EqualFold(ev.Status, "PAID") && (err != nil || status == "pending") && !errors.Is(err, toko.ErrAidiPayAmount) {
		paid, serr := h.Svc.AidiPaySettleNotice(ctx, t, int64(math.Round(ev.Amount)), raw, references...)
		if serr != nil {
			return serr
		}
		c.Logger().Warn("AidiPay callback PAID, cek status AidiPay belum membenarkan", "order", ref.OrderID,
			"dilunasi", paid, "nominal", ev.Amount, "error", err)
		if paid {
			return ok()
		}
	}
	switch {
	case errors.Is(err, toko.ErrAidiPayMismatch):
		return jawab(400, "4000000", "Reference mismatch")
	case errors.Is(err, toko.ErrAidiPayAmount):
		return jawab(400, "4000000", "Amount mismatch")
	case err != nil:
		c.Logger().Warn("AidiPay callback: gagal konfirmasi status", "order", ref.OrderID, "error", err)
		return jawab(503, "5030000", "Try again")
	}
	return ok()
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
		c.Logger().Warn("VIP-Reseller webhook: tanda tangan tidak dikirim")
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
		c.Logger().Warn("VIP-Reseller webhook: isi tidak terbaca")
		return fail(c, 400, "Invalid callback")
	}
	d := vip.Response{Data: cb.Data}.Order()
	ctx := c.Context()
	if d.TrxID == "" {
		c.Logger().Warn("VIP-Reseller webhook: tanpa nomor transaksi")
		return c.JSON(200, web.Map{"status": "ok"})
	}
	t, err := h.Svc.Transactions().Where("provider_trx_id", d.TrxID).First(ctx)
	if err != nil {
		c.Logger().Warn("VIP-Reseller webhook: transaksi tidak ditemukan", "trxid", d.TrxID)
		return c.JSON(200, web.Map{"status": "ok"})
	}
	c.Logger().Info("VIP-Reseller webhook masuk", "order", t.OrderID, "trxid", d.TrxID, "status", d.Status)
	_, _ = h.Svc.Transactions().Where("id", t.ID).Update(ctx, map[string]any{"digiflazz_callback": string(raw)})
	if err := h.Svc.ApplyProviderStatus(ctx, t, d); err != nil {
		c.Logger().Warn("VIP-Reseller webhook gagal diproses", "order", t.OrderID, "error", err)
		return err
	}
	if baru, err := h.Svc.Load(ctx, t.ID); err == nil {
		c.Logger().Info("VIP-Reseller webhook diproses", "order", t.OrderID, "status_sebelum", t.DigiflazzStatus, "status_sekarang", baru.DigiflazzStatus)
	}
	return c.JSON(200, web.Map{"status": "ok"})
}
