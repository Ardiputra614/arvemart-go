package toko

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/aidipay"
)

// PPOB AidiPay: pulsa, paket data dan token PLN prabayar. Game, sosmed dan
// pascabayar tetap lewat VIP Reseller. Saldo ada di AidiPay, jadi saldo VIP
// di toko tidak dipotong atau ditahan untuk pesanan ini.

const (
	// ProviderAidiPay adalah nilai kolom provider produk dan transaksi.
	ProviderAidiPay = "aidipay"
	// aidipaySKU membedakan kode produk AidiPay dari kode VIP yang sama.
	aidipaySKU = "AP-"
	// Kode kegagalan, paling banyak 10 karakter seperti kolomnya.
	codeAPFailed = "AP_FAILED"
	codeAPError  = "AP_ERROR"
)

// AidiPayPPOB adalah klien PPOB dengan kunci AidiPay.
func (s *Service) AidiPayPPOB() aidipay.Client { return aidipay.Client{AidiPay: s.AidiPay()} }

var aidipayCategories = map[string]string{"PULSA": "Pulsa", "DATA": "Data", "PLN_PRA": "PLN"}

func (s *Service) syncAidiPay(ctx context.Context, res *SyncResult, done func(bool, string) SyncResult, started time.Time) SyncResult {
	client := s.AidiPayPPOB()
	if !client.Configured() {
		return done(false, "AidiPay belum dikonfigurasi (AIDIPAY_API_KEY / AIDIPAY_PROJECT_ID kosong)")
	}
	remote, err := client.Products(ctx)
	if err != nil {
		return done(false, "Gagal mengambil data provider: "+err.Error())
	}
	if len(remote) == 0 {
		return done(true, "Tidak ada produk dari provider")
	}
	rules, err := LoadMarginRules(ctx, s.DB, ProviderAidiPay)
	if err == nil && rules.Empty() {
		// Tanpa aturan sendiri, pakai margin VIP supaya tidak dijual seharga modal.
		rules, err = LoadMarginRules(ctx, s.DB, "vipreseller")
	}
	if err != nil {
		return done(false, "Gagal menyimpan produk: "+err.Error())
	}
	res.Data.Total = len(remote)
	var fresh []models.Product
	counts := map[string]int{}
	seen := map[string]bool{}
	for _, r := range remote {
		cat := aidipayCategories[strings.ToUpper(r.Category)]
		name := clip255(strings.TrimSpace(r.Name))
		if cat == "" || r.Code == "" || name == "" || r.Price <= 0 || (r.Billing != "" && r.Billing != "markup") || seen[r.Code] {
			res.Data.Skipped++
			continue
		}
		seen[r.Code] = true
		brand := strings.ToUpper(strings.TrimSpace(r.Operator))
		if brand == "" {
			brand = "-"
		}
		price := int64(math.Round(r.Price))
		slug := Slug(name)
		if slug == "" {
			slug = Slug(r.Code)
		}
		active := r.Active && (r.Status == "" || strings.EqualFold(r.Status, "normal"))
		p := models.Product{
			ProductName: name, Slug: clip255(slug), Category: cat, Brand: clip255(brand), Type: "Umum",
			ProductType: SyncPrepaid, SellerName: "AidiPay", Price: price, SellingPrice: rules.Price(float64(price), cat, slug),
			BuyerSKUCode: aidipaySKU + r.Code, BuyerProductStatus: active, SellerProductStatus: active,
			StartCutOff: "00:00", EndCutOff: "00:00", Provider: ProviderAidiPay, UnlimitedStock: true,
			MinQuantity: 1, MaxQuantity: 1, IsActive: true, Stock: "0", MaxRetry: 3, RetryInterval: 5,
		}
		counts[cat]++
		fresh = append(fresh, p)
	}
	for c := range counts {
		res.Data.Categories = append(res.Data.Categories, c)
		if !rules.HasCategory(c) {
			res.Data.CategoriesWithoutMargin = append(res.Data.CategoriesWithoutMargin, c)
		}
	}
	sort.Strings(res.Data.Categories)
	sort.Strings(res.Data.CategoriesWithoutMargin)
	if err := s.saveProducts(ctx, SyncPrepaid, fresh, rules, &res.Data); err != nil {
		return done(false, fmt.Sprintf("Gagal menyimpan produk: %v", err))
	}
	if err := s.RefreshProviderCategories(ctx, ProviderAidiPay, counts); err != nil {
		s.Log.Warn("[SYNC] gagal update provider_categories", "error", err)
	}
	msg := fmt.Sprintf("Sync PPOB aidipay selesai: %d produk baru, %d diperbarui, %d dilewati (%dms)",
		res.Data.Inserted, res.Data.Updated, res.Data.Skipped, time.Since(started).Milliseconds())
	return done(true, msg)
}

// apRequest disimpan di digiflazz_request: attempt naik setiap AidiPay
// menjawab gagal, karena external_id yang sama akan mengembalikan transaksi
// gagal yang lama.
type apRequest struct {
	Attempt    int    `json:"attempt"`
	ExternalID string `json:"external_id,omitempty"`
}

func apState(t models.Transaction) apRequest {
	var r apRequest
	if t.DigiflazzRequest != nil {
		_ = json.Unmarshal([]byte(*t.DigiflazzRequest), &r)
	}
	return r
}

func apExternalID(orderID string, attempt int) string {
	if attempt == 0 {
		return orderID
	}
	return orderID + "-" + strconv.Itoa(attempt)
}

func (s *Service) apSend(ctx context.Context, t models.Transaction, externalID string) (aidipay.Transaction, error) {
	code := strings.TrimPrefix(t.BuyerSKUCode, aidipaySKU)
	return s.AidiPayPPOB().TopUp(ctx, code, t.CustomerNo, externalID)
}

// topupAidiPay mengirim pesanan PPOB ke AidiPay. Dipanggil ProcessTopup.
func (s *Service) topupAidiPay(ctx context.Context, t models.Transaction) error {
	id := t.ID
	if !s.AidiPayPPOB().Configured() {
		return s.handleError(ctx, id, codeAPError, "AidiPay belum dikonfigurasi")
	}
	r := apState(t)
	r.ExternalID = apExternalID(t.OrderID, r.Attempt)
	raw, _ := json.Marshal(r)
	if err := s.set(ctx, id, map[string]any{"provider": ProviderAidiPay, "provider_name": "AidiPay",
		"last_error_code": CodeVIPCheck, "status_message": msgSending, "next_retry_at": nil,
		"digiflazz_request": string(raw), "digiflazz_sent_at": s.Now().UTC()}); err != nil {
		return err
	}
	res, err := s.apSend(ctx, t, r.ExternalID)
	ctx = context.WithoutCancel(ctx)
	switch {
	case aidipay.Rejected(err):
		return s.handleFailed(ctx, id, codeAPFailed, err.Error())
	case aidipay.NoBalance(err):
		return s.handleError(ctx, id, "INSUFF", "Saldo AidiPay tidak cukup")
	case err != nil:
		// Hasil tidak diketahui: aman dikirim ulang dengan external_id yang
		// sama. Bila terus gagal, admin yang mengecek; jangan dianggap gagal.
		if t.RetryCount+1 >= MaxRetries {
			return s.handleCheck(ctx, id, err.Error())
		}
		return s.handleError(ctx, id, codeAPError, err.Error())
	}
	return s.applyAidiPay(ctx, id, res)
}

// applyAidiPay menerapkan status dari AidiPay (jawaban TopUp atau callback).
func (s *Service) applyAidiPay(ctx context.Context, id int64, res aidipay.Transaction) error {
	t, err := s.Load(ctx, id)
	if err != nil {
		return err
	}
	status := strings.ToUpper(res.Status)
	// Sudah selesai (misalnya callback mendahului jawaban TopUp): tidak diubah.
	if t.DigiflazzStatus == "success" || (Done(t.DigiflazzStatus) && status != "SUCCESS") {
		return nil
	}
	vals := map[string]any{"digiflazz_response": string(res.Raw)}
	if res.UUID != "" {
		vals["provider_trx_id"] = res.UUID
	}
	if err := s.set(ctx, id, vals); err != nil {
		return err
	}
	msg := res.Message
	switch status {
	case "SUCCESS":
		return s.markSuccess(ctx, id, res.Serial, res.UUID)
	case "FAILED", "REFUND":
		r := apState(t)
		if res.ExternalID != "" && res.ExternalID != apExternalID(t.OrderID, r.Attempt) {
			return nil // kabar percobaan sebelumnya
		}
		r.Attempt++
		r.ExternalID = ""
		raw, _ := json.Marshal(r)
		if err := s.set(ctx, id, map[string]any{"digiflazz_request": string(raw)}); err != nil {
			return err
		}
		if msg == "" {
			msg = "Pesanan digagalkan AidiPay"
		}
		return s.handleFailed(ctx, id, codeAPFailed, msg)
	}
	if msg == "" {
		msg = "Menunggu proses provider"
	}
	return s.handlePending(ctx, id, msg)
}

// ErrAidiPayUnknown berarti callback PPOB bukan milik pesanan yang dikenal.
var ErrAidiPayUnknown = errors.New("AidiPay: transaksi PPOB tidak dikenal")

// AidiPayCallback menerapkan callback PPOB. Pemanggil sudah memeriksa tanda
// tangannya.
func (s *Service) AidiPayCallback(ctx context.Context, raw []byte) error {
	var cb aidipay.Transaction
	if err := json.Unmarshal(raw, &cb); err != nil || cb.UUID == "" {
		return ErrAidiPayUnknown
	}
	cb.Raw = raw
	t, err := s.Transactions().Where("provider", ProviderAidiPay).Where("provider_trx_id", cb.UUID).First(ctx)
	if database.IsNotFound(err) {
		// Callback bisa mendahului jawaban TopUp: cari lewat external_id.
		order := cb.ExternalID
		t, err = s.LoadOrder(ctx, order)
		if i := strings.LastIndexByte(order, '-'); database.IsNotFound(err) && i > 0 {
			t, err = s.LoadOrder(ctx, order[:i])
		}
		if err == nil && (t.Provider != ProviderAidiPay || apState(t).ExternalID != cb.ExternalID) {
			return ErrAidiPayUnknown
		}
	}
	if database.IsNotFound(err) {
		return ErrAidiPayUnknown
	}
	if err != nil {
		return err
	}
	_, _ = s.Transactions().Where("id", t.ID).Update(ctx, map[string]any{"digiflazz_callback": string(raw)})
	return s.applyAidiPay(ctx, t.ID, cb)
}

// checkAidiPay menanyakan status pesanan yang sudah diterima AidiPay dengan
// external_id yang sama (mengembalikan transaksi yang sudah ada).
func (s *Service) checkAidiPay(ctx context.Context, t models.Transaction) (string, error) {
	ext := apState(t).ExternalID
	if ext == "" {
		return "", errors.New("external_id tidak tercatat")
	}
	res, err := s.apSend(ctx, t, ext)
	if err != nil {
		return "", err
	}
	return res.Status, s.applyAidiPay(ctx, t.ID, res)
}
