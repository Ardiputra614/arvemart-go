// Pembayaran AidiPay (SNAP): virtual account, QRIS dan e-wallet. Gateway
// memenuhi payment.Gateway, jadi dipakai sama seperti gateway lain; kodenya
// ada di aplikasi ini, bukan di framework.

package aidipay

import (
	"bytes"
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/config"
	"github.com/Ardiputra614/arves-go/packages/payment"
)

var _ payment.Gateway = (*Gateway)(nil)

// AidiPay is AidiPay's SNAP API (https://member.aidipay.com/docs): virtual
// accounts, QRIS and e-wallets.
//
// AidiPay has no single lookup for a payment, so Payment.ID also says which
// kind it is and holds what its status call needs. Save it with the order.
//
// Set the callback URL of the project at AidiPay to your own webhook path;
// AidiPay adds /v1.0/transfer-va/payment, /v1.0/qr/qr-mpm-notify or
// /v1.0/emoney/notify to it, so route all three.
type Gateway struct {
	APIKey        string
	ProjectID     string // the merchant code, sent as X-PROJECT-ID
	WebhookSecret string // from the Webhook tab of the project
	BaseURL       string
	HTTP          *http.Client // default: 30 seconds
}

// FromEnv reads AIDIPAY_API_KEY, AIDIPAY_PROJECT_ID and
// AIDIPAY_WEBHOOK_SECRET. It uses the sandbox until AIDIPAY_IS_PRODUCTION is
// true; AIDIPAY_BASE_URL overrides both.
func FromEnv() *Gateway {
	a := &Gateway{APIKey: env("AIDIPAY_API_KEY"), ProjectID: env("AIDIPAY_PROJECT_ID"), WebhookSecret: env("AIDIPAY_WEBHOOK_SECRET")}
	a.BaseURL = "https://api.aidipay.com/sandbox"
	if v := strings.ToLower(env("AIDIPAY_IS_PRODUCTION")); v == "1" || v == "true" || v == "yes" {
		a.BaseURL = "https://api.aidipay.com/prod"
	}
	a.BaseURL = strings.TrimRight(cmp.Or(env("AIDIPAY_BASE_URL"), a.BaseURL), "/")
	return a
}

// Name is "aidipay".
func (a *Gateway) Name() string { return "aidipay" }

// Configured reports whether the API key and the project ID are filled in.
// Notices also need WebhookSecret.
func (a *Gateway) Configured() bool { return a.APIKey != "" && a.ProjectID != "" }

var banks = map[string]string{
	"bca": "BCA", "bni": "BNI", "bri": "BRI", "mandiri": "MANDIRI", "permata": "PERMATA", "bsi": "BSI",
	"muamalat": "MUAMALAT", "bmi": "MUAMALAT", "cimb": "CIMB", "sinarmas": "SINARMAS", "bnc": "BNC",
}

var wallets = map[string]string{"dana": "DANA", "ovo": "OVO", "shopeepay": "SHOPEEPAY", "linkaja": "LINKAJA", "gopay": "GOPAY"}

// Code is this package's own word for a method: BANK_BRI and Tripay's
// BRIVA are bri, and QRIS2 is qris. A shop that changes gateway can keep its
// list of methods.
func Code(method string) string {
	m := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(method)), "bank_")
	if bank := strings.TrimSuffix(m, "va"); banks[bank] != "" {
		return bank
	}
	if strings.HasPrefix(m, "qris") {
		return "qris"
	}
	return m
}

type money struct {
	Value    string `json:"value"`
	Currency string `json:"currency"`
}

func rupiah(n int64) money { return money{Value: strconv.FormatInt(n, 10) + ".00", Currency: "IDR"} }

func (m money) whole() int64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(m.Value), 64)
	return int64(math.Round(f))
}

// vaName keeps a name within what a virtual account takes: 5 to 24
// letters, digits, spaces, "_" or "-".
func vaName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == ' ' || r == '_' || r == '-' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			return r
		}
		return -1
	}, s)
	s = strings.TrimSpace(cut(strings.Join(strings.Fields(s), " "), 24))
	if len(s) < 5 {
		return "Pelanggan"
	}
	return s
}

// local writes a phone number as 0812..., the form AidiPay's examples use.
func local(phone string) string {
	p := payment.Phone(phone)
	if strings.HasPrefix(p, "62") {
		return "0" + p[2:]
	}
	return p
}

// Create opens a virtual account, a dynamic QRIS or an e-wallet payment,
// depending on o.Method. Other methods answer ErrMethod. The time to pay is
// 24 hours, and 1 hour for e-wallets, when o.Expires is zero.
func (a *Gateway) Create(ctx context.Context, o payment.Order) (payment.Payment, error) {
	if !a.Configured() {
		return payment.Payment{}, payment.ErrNotConfigured
	}
	if o.ID == "" || o.Amount <= 0 {
		return payment.Payment{}, errors.New("payment: the order needs an ID and an Amount above zero")
	}
	method := Code(o.Method)
	bank, wallet := banks[method], wallets[method]
	ttl := o.Expires
	if ttl <= 0 {
		ttl = 24 * time.Hour
		if wallet != "" {
			ttl = time.Hour
		}
	}
	ttl = max(2*time.Minute, min(ttl, 89*24*time.Hour))
	expires := time.Now().Add(ttl).In(wib)
	until := expires.Format("2006-01-02T15:04:05-07:00")
	p := payment.Payment{Method: method}
	switch {
	case bank != "":
		var d struct {
			Data struct {
				PartnerServiceID string `json:"partnerServiceId"`
				CustomerNo       string `json:"customerNo"`
				Number           string `json:"virtualAccountNo"`
				Expired          string `json:"expiredDate"`
			} `json:"virtualAccountData"`
		}
		raw, err := a.snap(ctx, http.MethodPost, "/v1.0/transfer-va/create-va", map[string]any{
			"virtualAccountName": vaName(o.Name), "trxId": o.ID, "totalAmount": rupiah(o.Amount),
			"virtualAccountTrxType": "c", "expiredDate": until, "additionalInfo": map[string]any{"channel": bank},
		}, &d)
		if err != nil {
			return payment.Payment{}, err
		}
		v := d.Data
		if strings.TrimSpace(v.Number) == "" {
			return payment.Payment{}, &payment.Refused{Gateway: "AidiPay", Message: "the answer has no virtual account number"}
		}
		p.ID = strings.Join([]string{"va", v.PartnerServiceID, v.CustomerNo, v.Number}, "|")
		p.Code, p.Raw = strings.TrimSpace(v.Number), raw
		if t := clock(v.Expired); t != nil {
			p.ExpiresAt = t
		}
	case method == "qris":
		var d struct {
			Reference string `json:"referenceNo"`
			QR        string `json:"qrContent"`
			Valid     string `json:"validityPeriod"`
		}
		raw, err := a.snap(ctx, http.MethodPost, "/v1.0/qr/qr-mpm-generate", map[string]any{
			"partnerReferenceNo": o.ID, "amount": rupiah(o.Amount), "validityPeriod": until,
			"additionalInfo": map[string]any{"isStatic": false},
		}, &d)
		if err != nil {
			return payment.Payment{}, err
		}
		if d.Reference == "" || d.QR == "" {
			return payment.Payment{}, &payment.Refused{Gateway: "AidiPay", Message: "the answer has no QR code"}
		}
		// The status call also wants the date of the payment; the reference
		// stays last.
		p.ID, p.QR, p.Raw = "qr|"+time.Now().In(wib).Format(dateLayout)+"|"+d.Reference, d.QR, raw
		if t := clock(d.Valid); t != nil {
			p.ExpiresAt = t
		}
	case wallet != "":
		if payment.Phone(o.Phone) == "" {
			return payment.Payment{}, errors.New("payment: an AidiPay e-wallet needs the buyer's phone")
		}
		var d struct {
			Reference string `json:"referenceNo"`
			Web       string `json:"webRedirectUrl"`
			Deeplink  string `json:"deeplinkUrl"`
		}
		body := map[string]any{
			"partnerReferenceNo": o.ID, "amount": rupiah(o.Amount),
			"additionalInfo": map[string]any{"channel": wallet, "customerPhone": local(o.Phone),
				"customerName": cmp.Or(strings.TrimSpace(o.Name), "Pelanggan"), "expiredDate": until},
		}
		if o.ReturnURL != "" {
			body["urlParam"] = []map[string]any{{"url": o.ReturnURL, "type": "PAY_RETURN", "isDeeplink": "N"}}
		}
		raw, err := a.snap(ctx, http.MethodPost, "/v1.0/emoney/payment-host-to-host", body, &d)
		if err != nil {
			return payment.Payment{}, err
		}
		if d.Reference == "" {
			return payment.Payment{}, &payment.Refused{Gateway: "AidiPay", Message: "the answer has no reference number"}
		}
		p.ID, p.URL, p.Raw = "ew|"+d.Reference, cmp.Or(d.Web, d.Deeplink), raw
	default:
		return payment.Payment{}, payment.ErrMethod
	}
	if p.ExpiresAt == nil {
		t := expires.UTC()
		p.ExpiresAt = &t
	}
	return p, nil
}

const dateLayout = "2006-01-02T15:04:05-07:00"

// snapState reads latestTransactionStatus of the SNAP standard.
func snapState(code, desc string) payment.State {
	if strings.Contains(strings.ToUpper(desc), "EXPIRE") {
		return payment.Expired
	}
	switch code {
	case "00":
		return payment.Paid
	case "01", "02", "03":
		return payment.Pending
	case "04":
		return payment.Refunded
	case "05", "06":
		return payment.Failed
	}
	return payment.Unknown
}

// Status asks AidiPay about ref.ID (Payment.ID). The answer about a virtual
// account does not name the order, so ref.OrderID comes back as it is; keep
// Payment.ID with the order and check that they belong together. QRIS and
// e-wallet need ref.OrderID, because AidiPay asks for it.
func (a *Gateway) Status(ctx context.Context, ref payment.Ref) (payment.Status, error) {
	if !a.Configured() {
		return payment.Status{}, payment.ErrNotConfigured
	}
	part := strings.Split(ref.ID, "|")
	foreign := &payment.Refused{Gateway: "AidiPay", Message: "the answer is not about this payment"}
	switch {
	case len(part) == 4 && part[0] == "va":
		var d struct {
			Data struct {
				Number string `json:"virtualAccountNo"`
				Total  money  `json:"totalAmount"`
				Paid   money  `json:"paidAmount"`
				Flag   string `json:"paymentFlagStatus"`
				At     string `json:"trxDateTime"`
			} `json:"virtualAccountData"`
		}
		id := make([]byte, 16)
		if _, err := rand.Read(id); err != nil {
			return payment.Status{}, err
		}
		raw, err := a.snap(ctx, http.MethodPost, "/v1.0/transfer-va/inquiry-va", map[string]any{
			"partnerServiceId": part[1], "customerNo": part[2], "virtualAccountNo": part[3], "inquiryRequestId": hex.EncodeToString(id),
		}, &d)
		if err != nil {
			return payment.Status{}, err
		}
		v := d.Data
		if strings.TrimSpace(v.Number) != strings.TrimSpace(part[3]) {
			return payment.Status{}, foreign
		}
		s := payment.Status{Ref: ref, Detail: v.Flag, Method: "va", Amount: v.Total.whole(), Raw: raw}
		switch v.Flag {
		case "00":
			s.State, s.PaidAt = payment.Paid, clock(v.At)
			if n := v.Paid.whole(); n > 0 {
				s.Amount = n
			}
		case "01":
			s.State = payment.Pending
		case "02":
			s.State = payment.Expired
		}
		return s, nil
	case (len(part) == 3 && part[0] == "qr") || (len(part) == 2 && (part[0] == "qr" || part[0] == "ew")):
		reference := part[len(part)-1]
		query := map[string]any{"originalReferenceNo": reference, "originalPartnerReferenceNo": ref.OrderID}
		path := "/v1.0/emoney/query-payment-status"
		if part[0] == "qr" {
			path = "/v1.0/qr/qr-mpm-query"
			date := time.Now().In(wib).Format(dateLayout) // a notice has no date
			if len(part) == 3 {
				date = part[1]
			}
			query["serviceCode"], query["transactionDate"] = "54", date
		}
		var d struct {
			Reference string `json:"originalReferenceNo"`
			Order     string `json:"originalPartnerReferenceNo"`
			Code      string `json:"latestTransactionStatus"`
			Desc      string `json:"transactionStatusDesc"`
			Amount    money  `json:"amount"`
			At        string `json:"paidTime"`
		}
		raw, err := a.snap(ctx, http.MethodPost, path, query, &d)
		if err != nil {
			return payment.Status{}, err
		}
		if d.Reference != reference {
			return payment.Status{}, foreign
		}
		s := payment.Status{Ref: payment.Ref{OrderID: cmp.Or(d.Order, ref.OrderID), ID: ref.ID}, State: snapState(d.Code, d.Desc),
			Detail: strings.TrimSpace(d.Code + " " + d.Desc), Method: part[0], Amount: d.Amount.whole(), Raw: raw}
		if s.State == payment.Paid {
			s.PaidAt = clock(d.At)
		}
		return s, nil
	}
	return payment.Status{}, payment.ErrNotFound
}

// Verify checks X-AidiPay-Signature ("t=<unix>,v1=<hex>", HMAC-SHA256 of
// t.body with the webhook secret, at most 5 minutes old). PPOB callbacks are
// signed the same way.
func (a *Gateway) Verify(r *http.Request, body []byte) error {
	var ts, got string
	for _, p := range strings.Split(r.Header.Get("X-AidiPay-Signature"), ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(p), "=")
		switch k {
		case "t":
			ts = v
		case "v1":
			got = strings.ToLower(v)
		}
	}
	at, err := strconv.ParseInt(ts, 10, 64)
	if a.WebhookSecret == "" || err != nil || got == "" || time.Since(time.Unix(at, 0)).Abs() > 5*time.Minute {
		return payment.ErrSignature
	}
	m := hmac.New(sha256.New, []byte(a.WebhookSecret))
	m.Write([]byte(ts + "."))
	m.Write(body)
	if !hmac.Equal([]byte(got), []byte(hex.EncodeToString(m.Sum(nil)))) {
		return payment.ErrSignature
	}
	return nil
}

// Notice reads a payment callback, in the SNAP form or in AidiPay's own form
// (external_id and status). The request path tells an e-wallet notice from a
// QRIS notice, which look alike. When a notice in AidiPay's own form does not
// hold the reference of the payment, Ref.ID is "": look the order up by
// Ref.OrderID and ask Status with the Payment.ID that you saved.
func (a *Gateway) Notice(r *http.Request, body []byte) (payment.Ref, error) {
	if err := a.Verify(r, body); err != nil {
		return payment.Ref{}, err
	}
	var n struct {
		PartnerServiceID string `json:"partnerServiceId"`
		CustomerNo       string `json:"customerNo"`
		Number           string `json:"virtualAccountNo"`
		TrxID            string `json:"trxId"`
		Order            string `json:"originalPartnerReferenceNo"`
		Reference        string `json:"originalReferenceNo"`
		External         string `json:"external_id"`
		MerchantRef      string `json:"merchant_ref"`
		Status           string `json:"status"`
		Own              string `json:"reference_no"`
		Kind             string `json:"payment_method"`
		Extra            struct {
			PartnerServiceID string `json:"partner_service_id"`
			CustomerNo       string `json:"customer_no"`
			Number           string `json:"virtual_account_no"`
		} `json:"additional_data"`
	}
	if json.Unmarshal(body, &n) != nil {
		return payment.Ref{}, payment.ErrNotice
	}
	if n.Number != "" && n.TrxID != "" {
		return payment.Ref{OrderID: n.TrxID, ID: strings.Join([]string{"va", n.PartnerServiceID, n.CustomerNo, n.Number}, "|")}, nil
	}
	if own := cmp.Or(n.External, n.MerchantRef); n.Order == "" && own != "" && n.Status != "" {
		ref := payment.Ref{OrderID: own}
		switch x := n.Extra; {
		case n.Kind == "QRIS" && n.Own != "":
			ref.ID = "qr|" + n.Own
		case n.Kind == "EWALLET" && n.Own != "":
			ref.ID = "ew|" + n.Own
		case x.PartnerServiceID != "" && x.CustomerNo != "" && x.Number != "":
			ref.ID = strings.Join([]string{"va", x.PartnerServiceID, x.CustomerNo, x.Number}, "|")
		}
		return ref, nil
	}
	if n.Order == "" || n.Reference == "" {
		return payment.Ref{}, payment.ErrNotice
	}
	kind := "qr|"
	if strings.HasSuffix(strings.TrimRight(r.URL.Path, "/"), "/emoney/notify") {
		kind = "ew|"
	}
	return payment.Ref{OrderID: n.Order, ID: kind + n.Reference}, nil
}

// Channels lists the methods that are switched on for the project and that
// Create can open. The fees are what AidiPay takes from you.
func (a *Gateway) Channels(ctx context.Context) ([]payment.Channel, error) {
	if !a.Configured() {
		return nil, payment.ErrNotConfigured
	}
	var d struct {
		Data []struct {
			Category string  `json:"category_code"`
			Name     string  `json:"name"`
			Code     string  `json:"code"`
			Icon     string  `json:"icon"`
			Fee      float64 `json:"fee_admin"`
			FeeType  string  `json:"fee_type"`
			Health   int     `json:"health"`
			Master   int     `json:"master_active"`
			Project  int     `json:"project_active"`
		} `json:"data"`
	}
	if _, err := a.snap(ctx, http.MethodGet, "/v1.0/payment/channels", nil, &d); err != nil {
		return nil, err
	}
	out := make([]payment.Channel, 0, len(d.Data))
	for _, r := range d.Data {
		method := Code(r.Code)
		c := payment.Channel{Code: method, Name: r.Name, Icon: r.Icon, Active: r.Health == 1 && r.Master == 1 && r.Project == 1}
		switch {
		case method == "qris":
			c.Kind, c.Group = payment.QRIS, "QRIS"
		case banks[method] != "":
			c.Kind, c.Group = payment.VA, "Virtual Account"
		case wallets[method] != "":
			c.Kind, c.Group = payment.Page, "E-Wallet"
		default:
			continue
		}
		if r.FeeType == "percentage" {
			c.FeeMerchant.Percent = r.Fee
		} else {
			c.FeeMerchant.Flat = r.Fee
		}
		out = append(out, c)
	}
	return out, nil
}

// snap sends a request with the keys and reads the answer into out.
func (a *Gateway) snap(ctx context.Context, method, path string, body, out any) (json.RawMessage, error) {
	code, raw, err := request(ctx, a.HTTP, method, a.BaseURL+path, body,
		map[string]string{"Authorization": "Bearer " + a.APIKey, "X-PROJECT-ID": a.ProjectID})
	if err != nil {
		return nil, err
	}
	var e struct {
		Code    string `json:"responseCode"`
		Message string `json:"responseMessage"`
		Status  string `json:"status"`
		Text    string `json:"message"`
	}
	bad := json.Unmarshal(raw, &e) != nil
	if code == http.StatusNotFound && !bad && e.Code != "" {
		return nil, payment.ErrNotFound
	}
	if bad || code >= 300 || (e.Code != "" && !strings.HasPrefix(e.Code, "20")) || e.Status == "error" {
		return nil, &payment.Refused{Gateway: "AidiPay", Status: code, Message: cmp.Or(e.Message, e.Text)}
	}
	if json.Unmarshal(raw, out) != nil {
		return nil, &payment.Refused{Gateway: "AidiPay", Status: code, Message: "the answer could not be read"}
	}
	return raw, nil
}

// defaultHTTP tidak mengikuti redirect ke host lain, supaya kunci tidak ikut
// terkirim ke sana.
var defaultHTTP = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 || req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme {
		return http.ErrUseLastResponse
	}
	return nil
}}

// request mengirim JSON dan membaca jawaban paling banyak 1 MB.
func request(ctx context.Context, c *http.Client, method, address string, payload any, header map[string]string) (int, []byte, error) {
	var body io.Reader
	if payload != nil {
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(payload); err != nil {
			return 0, nil, err
		}
		body = bytes.NewReader(bytes.TrimSpace(b.Bytes()))
	}
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	if c == nil {
		c = defaultHTTP
	}
	res, err := c.Do(req) // #nosec G704 -- alamatnya dari pengaturan aplikasi, bukan dari pengunjung
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // tanpa alamat, yang bisa memuat nomor pesanan
		}
		return 0, nil, fmt.Errorf("%w: %s: %w", payment.ErrUnreachable, req.URL.Host, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %s: %w", payment.ErrUnreachable, req.URL.Host, err)
	}
	return res.StatusCode, raw, nil
}

func env(name string) string { return strings.TrimSpace(config.Env(name, "")) }

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

var wib = time.FixedZone("WIB", 7*60*60)

// clock membaca "2026-12-20 10:00:00" (WIB) atau RFC 3339.
func clock(v string) *time.Time {
	v = strings.TrimSpace(v)
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(layout, v, wib); err == nil {
			t = t.UTC()
			return &t
		}
	}
	return nil
}
