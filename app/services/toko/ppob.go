package toko

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/aidipay"
	"arvemart-go/app/services/wa"
)

// PPOB AidiPay: pulsa, paket data, token PLN prabayar, saldo e-wallet, tagihan
// (PDAM, BPJS, PLN pascabayar, Telkom dan lainnya), serta produk game. VIP Reseller tetap bisa dipakai untuk game; sosmed hanya
// lewat VIP. Saldo ada di AidiPay, jadi
// saldo VIP di toko tidak dipotong atau ditahan untuk pesanan ini.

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

var aidipayCategories = map[string]string{"PULSA": "Pulsa", "DATA": "Data", "PLN_PRA": "PLN", "GAME": "Game", "EWALLET": "E-Money"}

// Kategori toko untuk tagihan.
const (
	billPDAM   = "PDAM"
	billBPJS   = "BPJS"
	billPLN    = "PLN Pascabayar"
	billTelkom = "Telkom"
	billOther  = "Tagihan"
)

var billCategories = []string{billPDAM, billBPJS, billPLN, billTelkom, billOther}

// billCategory mengembalikan kategori toko untuk tagihan (pascabayar).
func billCategory(r aidipay.Product) string {
	if !strings.EqualFold(r.Billing, "charge") && !strings.EqualFold(r.Billing, "potongan") {
		return ""
	}
	switch text := r.Code + " " + r.Operator + " " + r.Name; {
	case strings.EqualFold(r.Category, "PDAM"):
		return billPDAM
	case strings.EqualFold(r.Category, "PLN_PASCA"):
		return billPLN
	case !strings.EqualFold(r.Category, "PPOB"):
		return ""
	case strings.Contains(strings.ToUpper(text), "BPJS"):
		return billBPJS
	case hasWord(text, []string{"telkom", "indihome", "speedy"}):
		return billTelkom
	}
	return billOther
}

// IsBill: tagihan pascabayar AidiPay. Nominalnya baru diketahui saat dicek,
// jadi produknya tidak punya harga tetap.
func IsBill(p models.Product) bool {
	return p.Provider == ProviderAidiPay && p.ProductType == SyncPostpaid
}

var tulisanCekTagihan = regexp.MustCompile(`(?i)[\s\-–|:]*[(\[]?\bcek\s+tagihan\b[)\]]?[\s\-–|:]*`)

// NamaTagihan membuang tulisan "Cek Tagihan" dari nama produk tagihan.
func NamaTagihan(name string) string {
	if out := strings.Join(strings.Fields(tulisanCekTagihan.ReplaceAllString(name, " ")), " "); out != "" {
		return out
	}
	return name
}

// TagihanDitutup: selama kunci AidiPay masih sandbox, tagihan tidak benar-benar
// terbayar, jadi pembeli boleh mengecek tetapi belum boleh membayar. Pesanan
// cash admin tetap bisa, untuk uji coba.
func (s *Service) TagihanDitutup() bool { return s.AidiPayPPOB().Sandbox() }

// pesanTagihan menerjemahkan penolakan AidiPay, yang kadang berisi pesan
// mentah seperti "inquiry failed rc=03: ...", menjadi kalimat untuk pembeli.
func pesanTagihan(msg string) string {
	const umum = "Tagihan belum bisa dicek, coba lagi nanti"
	m := strings.ToLower(msg)
	switch {
	case strings.Contains(m, "produk") || strings.Contains(m, "product"):
		return umum
	case strings.Contains(m, "tidak terdaftar") || strings.Contains(m, "tidak ditemukan"):
		return "Nomor pelanggan tidak ditemukan. Periksa nomornya, dan pastikan wilayah atau produknya benar."
	case strings.Contains(m, "rc=") || strings.Contains(m, "failed") || strings.Contains(m, "penyedia"):
		return umum
	}
	return msg
}

// CekTagihan menanyakan tagihan ke AidiPay. Pesan error-nya untuk pembeli.
func (s *Service) CekTagihan(ctx context.Context, p models.Product, customerNo string) (aidipay.Bill, error) {
	client := s.AidiPayPPOB()
	if !client.Configured() {
		return aidipay.Bill{}, &CheckoutError{Status: 500, Message: "Pembayaran tagihan belum tersedia"}
	}
	if s.ProviderMati(ctx, ProviderAidiPay) {
		return aidipay.Bill{}, &CheckoutError{Status: 404, Message: "Tagihan ini sedang tidak tersedia"}
	}
	b, err := client.Inquiry(ctx, strings.TrimPrefix(p.BuyerSKUCode, aidipaySKU), customerNo)
	var ae *aidipay.Error
	switch {
	case aidipay.Rejected(err) && errors.As(err, &ae) && ae.Message != "":
		s.Log.Warn("[TAGIHAN] cek tagihan ditolak AidiPay", "sku", p.BuyerSKUCode, "error", err)
		return b, &CheckoutError{Status: 400, Message: pesanTagihan(ae.Message)}
	case err != nil:
		s.Log.Warn("[TAGIHAN] cek tagihan AidiPay gagal", "sku", p.BuyerSKUCode, "error", err)
		return b, &CheckoutError{Status: 502, Message: "Tagihan belum bisa dicek, coba lagi"}
	}
	return b, nil
}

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
	var fresh, bills, games []models.Product
	counts := map[string]int{}
	seen := map[string]bool{}
	// Operator yang digabung AidiPay, dan nama di dalamnya yang tidak jelas.
	campur, takJelas := map[string]string{}, map[string]int{}
	for _, r := range remote {
		cat := aidipayCategories[strings.ToUpper(r.Category)]
		name := clip255(strings.TrimSpace(r.Name))
		bill := billCategory(r)
		operator := r.Operator
		if dompet, ok := saldoDompet(name); ok && cat == "Game" {
			cat, operator = "E-Money", dompet
		} else if cat == "Game" && brandGameUmum(operator) {
			if brand, ok := saldoLainnya(name); ok {
				cat, operator = "E-Money", brand
			}
		}
		if bill != "" {
			cat, name = bill, NamaTagihan(name)
		} else if r.Price <= 0 || (r.Billing != "" && r.Billing != "markup" &&
			!(cat == "PLN" && r.Billing == "charge" && r.Nominal > 0)) {
			cat = ""
		}
		if cat == "" || r.Code == "" || name == "" || seen[r.Code] {
			res.Data.Skipped++
			continue
		}
		seen[r.Code] = true
		if (cat == "Pulsa" || cat == "Data") && bill == "" {
			if o, ok := operatorDariNama(name); !ok {
				takJelas[KunciMerek(operator)]++
			} else if KunciMerek(o) != KunciMerek(operator) {
				campur[KunciMerek(operator)] = strings.ToUpper(strings.TrimSpace(operator))
				operator = o
			}
		}
		brand := strings.ToUpper(strings.TrimSpace(operator))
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
		if bill != "" {
			// Tanpa modal dan harga jual: keduanya dari cek tagihan.
			p.ProductType, p.Price, p.SellingPrice = SyncPostpaid, 0, 0
			bills = append(bills, p)
			continue
		}
		if cat == "Game" {
			// Aktif seperti produk lain: dijual atau tidak mengikuti status di
			// AidiPay. Saklar Is Active milik admin, tidak ditimpa sync.
			p.ProductType = SyncGameFeature
			if brandGameUmum(operator) {
				if g, ok := gameDariNama(name); ok {
					p.Brand = g
				}
			}
			games = append(games, p)
			continue
		}
		fresh = append(fresh, p)
	}
	for c := range counts {
		res.Data.Categories = append(res.Data.Categories, c)
		if !rules.HasCategory(c) && !slices.Contains(billCategories, c) {
			res.Data.CategoriesWithoutMargin = append(res.Data.CategoriesWithoutMargin, c)
		}
	}
	sort.Strings(res.Data.Categories)
	sort.Strings(res.Data.CategoriesWithoutMargin)
	if err := s.saveProducts(ctx, SyncPrepaid, fresh, rules, &res.Data); err != nil {
		return done(false, fmt.Sprintf("Gagal menyimpan produk: %v", err))
	}
	for t, list := range map[string][]models.Product{SyncPostpaid: bills, SyncGameFeature: games} {
		if len(list) == 0 {
			continue
		}
		var d SyncData
		if err := s.saveProducts(ctx, t, list, rules, &d); err != nil {
			return done(false, fmt.Sprintf("Gagal menyimpan produk %s: %v", t, err))
		}
		res.Data.Inserted += d.Inserted
		res.Data.Updated += d.Updated
	}
	if err := s.RefreshProviderCategories(ctx, ProviderAidiPay, counts); err != nil {
		s.Log.Warn("[SYNC] gagal update provider_categories", "error", err)
	}
	moved, belum, err := s.pindahOperator(ctx, rules)
	if err != nil {
		s.Log.Warn("[SYNC] gagal memindahkan produk ke operatornya", "error", err)
	}
	linked, unknown, err := s.hubungkanGameAidiPay(ctx, rules)
	if err != nil {
		s.Log.Warn("[SYNC] gagal memasukkan game AidiPay ke layanan", "error", err)
	}
	paired, err := s.PasangkanProvider(ctx)
	if err != nil {
		s.Log.Warn("[SYNC] gagal memasangkan produk VIP dan AidiPay", "error", err)
	}
	msg := fmt.Sprintf("Sync PPOB aidipay selesai: %d produk baru, %d diperbarui, %d dilewati (%dms)",
		res.Data.Inserted, res.Data.Updated, res.Data.Skipped, time.Since(started).Milliseconds())
	if paired > 0 {
		msg += fmt.Sprintf(", %d produk dipasangkan dengan cadangan", paired)
	}
	if linked > 0 {
		msg += fmt.Sprintf(", %d produk game masuk layanan", linked)
	}
	if aturan, _ := s.AturanKategori(ctx); unknown > 0 && (aturan["game"].Utama == ProviderAidiPay || aturan["game"].Cadangan == ProviderAidiPay) {
		msg += fmt.Sprintf(", %d produk game belum dikenali (masukkan lewat tombol Produk di layanan)", unknown)
	}
	if moved > 0 {
		msg += fmt.Sprintf(", %d produk dipindah ke operator yang benar", moved)
	}
	for _, o := range slices.Sorted(maps.Keys(belum)) {
		msg += fmt.Sprintf(", %d produk %s belum punya layanan (tekan Buat otomatis dari produk di Services)", belum[o], o)
	}
	for _, k := range slices.Sorted(maps.Keys(campur)) {
		if n := takJelas[k]; n > 0 {
			msg += fmt.Sprintf(", %d nama tanpa operator tetap di %s", n, campur[k])
		}
	}
	return done(true, msg)
}

// apRequest disimpan di digiflazz_request: attempt naik setiap AidiPay
// menjawab gagal, karena external_id yang sama akan mengembalikan transaksi
// gagal yang lama.
type apRequest struct {
	Attempt    int    `json:"attempt"`
	ExternalID string `json:"external_id,omitempty"`
	// Semua ref yang pernah dikirim, dan ref yang berhasil.
	Refs   []string `json:"refs,omitempty"`
	Sukses string   `json:"sukses,omitempty"`
	// Khusus tagihan: nominal yang dibayar pembeli, periodenya, dan
	// inquiry_ref (untuk nomor No) dari permintaan yang sudah dikirim.
	BillAmount int64  `json:"bill_amount,omitempty"`
	Period     string `json:"period,omitempty"`
	Ref        string `json:"inquiry_ref,omitempty"`
	No         string `json:"inquiry_no,omitempty"`
}

func apState(t models.Transaction) apRequest {
	var r apRequest
	if t.DigiflazzRequest != nil {
		_ = json.Unmarshal([]byte(*t.DigiflazzRequest), &r)
	}
	return r
}

// apRef adalah ref ke AidiPay untuk kiriman berikutnya. Ref yang tersimpan
// dipakai lagi (hasilnya belum diketahui, ref baru bisa memesan dua kali).
// Kiriman pertama memakai nomor pesanan; kiriman ulang mendapat ref acak baru,
// karena ref berakhiran -1 ditolak "Duplikat transaksi".
func apRef(t models.Transaction, r apRequest) string {
	switch {
	case r.ExternalID != "":
		return r.ExternalID
	case r.Attempt == 0 && len(r.Refs) == 0:
		return t.OrderID
	}
	// Memuat ID baris transaksi supaya callback bisa dicari tanpa tergantung
	// bentuk kolom JSON di tiap database.
	return fmt.Sprintf("AR%08d", t.ID) + randomString(8, "0123456789")
}

// refTransaksi membaca ID transaksi dari ref kiriman ulang buatan apRef.
func refTransaksi(ext string) (int64, bool) {
	if len(ext) < 18 || !strings.HasPrefix(ext, "AR") || strings.Trim(ext[2:], "0123456789") != "" {
		return 0, false
	}
	id, err := strconv.ParseInt(ext[2:len(ext)-8], 10, 64)
	return id, err == nil && id > 0
}

// apRefLama: bentuk ref sebelum ref acak (nomor pesanan, lalu ORD...-1).
func apRefLama(orderID string, attempt int) string {
	if attempt == 0 {
		return orderID
	}
	return orderID + "-" + strconv.Itoa(attempt)
}

// apRefTerakhir adalah ref kiriman paling akhir.
func apRefTerakhir(orderID string, r apRequest) string {
	switch {
	case len(r.Refs) > 0:
		return r.Refs[len(r.Refs)-1]
	case r.Attempt > 0:
		return apRefLama(orderID, r.Attempt-1)
	}
	return ""
}

func (s *Service) apSend(ctx context.Context, t models.Transaction, r apRequest) (aidipay.Transaction, error) {
	code := strings.TrimPrefix(t.BuyerSKUCode, aidipaySKU)
	// Game dengan server/zona: ID dan zona disambung.
	no, zone := SplitZone(deref(t.ProductType), t.CustomerNo)
	return s.AidiPayPPOB().TopUp(ctx, code, no+zone, r.ExternalID, r.Ref, r.BillAmount)
}

// isPLNToken: token PLN prabayar, yang bisa mewajibkan bill_amount.
func (s *Service) isPLNToken(ctx context.Context, t models.Transaction) bool {
	if deref(t.ProductType) != SyncPrepaid {
		return false
	}
	p, err := database.For[models.Product](s.DB).Where("buyer_sku_code", t.BuyerSKUCode).First(ctx)
	return err == nil && p.Category == "PLN"
}

func (s *Service) apSave(ctx context.Context, id int64, r apRequest) error {
	raw, _ := json.Marshal(r)
	return s.set(ctx, id, map[string]any{"digiflazz_request": string(raw)})
}

// topupAidiPay mengirim pesanan PPOB ke AidiPay. Dipanggil ProcessTopup.
func (s *Service) topupAidiPay(ctx context.Context, t models.Transaction) error {
	id := t.ID
	if !s.AidiPayPPOB().Configured() {
		return s.handleError(ctx, id, codeAPError, "AidiPay belum dikonfigurasi")
	}
	r := apState(t)
	ext := apRef(t, r)
	if strings.EqualFold(deref(t.ProductType), SyncPostpaid) && (r.Ref == "" || r.ExternalID != ext || r.No != t.CustomerNo) {
		// Belum ada permintaan yang dikirim: minta inquiry_ref baru (yang lama
		// hanya berlaku sebentar) dan pastikan tagihannya masih sama.
		bill, err := s.AidiPayPPOB().Inquiry(ctx, strings.TrimPrefix(t.BuyerSKUCode, aidipaySKU), t.CustomerNo)
		switch {
		case aidipay.Rejected(err):
			return s.handleFailed(ctx, id, codeAPFailed, err.Error())
		case err != nil:
			return s.handleError(ctx, id, codeAPError, err.Error())
		case r.BillAmount <= 0 || int64(math.Round(bill.Amount)) != r.BillAmount:
			return s.handleFailed(ctx, id, codeAPFailed, fmt.Sprintf("Tagihan berubah: dibayar Rp%d, sekarang Rp%.0f. Perlu dicek admin.", r.BillAmount, bill.Amount))
		case math.Round(bill.Final) > t.SellingPrice:
			return s.handleFailed(ctx, id, codeAPFailed, "Biaya tagihan naik dari yang dibayar pembeli. Perlu dicek admin.")
		}
		r.Ref, r.No = bill.Ref, t.CustomerNo
	}
	if r.BillAmount == 0 && s.isPLNToken(ctx, t) {
		amount, err := s.AidiPayPPOB().PLNBillAmount(ctx, strings.TrimPrefix(t.BuyerSKUCode, aidipaySKU))
		if err != nil {
			return s.handleError(ctx, id, codeAPError, err.Error())
		}
		r.BillAmount = amount
	}
	r.ExternalID = ext
	if !slices.Contains(r.Refs, ext) {
		r.Refs = append(r.Refs, ext)
	}
	raw, _ := json.Marshal(r)
	if err := s.set(ctx, id, map[string]any{"provider": ProviderAidiPay, "provider_name": "AidiPay",
		"last_error_code": CodeVIPCheck, "status_message": msgSending, "next_retry_at": nil,
		"digiflazz_request": string(raw), "digiflazz_sent_at": s.Now().UTC()}); err != nil {
		return err
	}
	res, err := s.apSend(ctx, t, r)
	ctx = context.WithoutCancel(ctx)
	// AidiPay pasti tidak membuat transaksi: inquiry_ref tidak dipakai lagi,
	// dan bila ditolak (tanpa pernah tak terjawab) kiriman berikutnya memakai
	// ref baru.
	if aidipay.Rejected(err) || aidipay.NoBalance(err) {
		r.Ref = ""
		if aidipay.Rejected(err) && deref(t.ProviderFallback) != fallbackUnsure {
			r.ExternalID = ""
		}
		if err := s.apSave(ctx, id, r); err != nil {
			return err
		}
	}
	// Callback bisa mendahului jawaban ini: pesanan yang sudah dialihkan,
	// selesai, atau sudah dijawab callback tidak disentuh lagi.
	if now, lerr := s.Load(ctx, id); lerr != nil || now.Provider != ProviderAidiPay || Done(now.DigiflazzStatus) ||
		(err != nil && deref(now.LastErrorCode) != CodeVIPCheck) {
		return lerr
	}
	switch {
	case aidipay.Rejected(err) || aidipay.NoBalance(err):
		why := err.Error()
		if aidipay.NoBalance(err) {
			why = "Saldo AidiPay tidak cukup"
		}
		if ok, ferr := s.pindahCadangan(ctx, id, ProviderAidiPay, why, false); ok || ferr != nil {
			return ferr
		}
		if aidipay.NoBalance(err) {
			return s.handleError(ctx, id, "INSUFF", why)
		}
		return s.handleFailed(ctx, id, codeAPFailed, why)
	case err != nil:
		if err := s.tandaiRagu(ctx, id); err != nil {
			return err
		}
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
	if t.Provider != ProviderAidiPay {
		return nil // sudah dialihkan ke provider lain
	}
	status := strings.ToUpper(res.Status)
	r := apState(t)
	// Kiriman lain juga sukses sesudah pesanan selesai: pembeli terisi dua kali.
	if t.DigiflazzStatus == "success" && status == "SUCCESS" && res.ExternalID != "" && r.Sukses != "" && res.ExternalID != r.Sukses {
		s.laporGanda(t, "AidiPay")
		return s.set(ctx, id, map[string]any{"status_message": "AidiPay: kiriman ref " + res.ExternalID + " juga sukses. Cek dashboard AidiPay, pembeli mungkin terisi dua kali."})
	}
	// Sudah selesai (misalnya callback mendahului jawaban TopUp): tidak diubah.
	if t.DigiflazzStatus == "success" || (Done(t.DigiflazzStatus) && status != "SUCCESS") {
		return nil
	}
	// Kabar pending atau gagal milik percobaan sebelumnya diabaikan.
	if status != "SUCCESS" && res.ExternalID != "" && res.ExternalID != r.ExternalID {
		// Kecuali alasan kegagalannya, yang datang sesudah jawaban pertama.
		if r.ExternalID == "" && res.Message != "" && deref(t.LastErrorCode) == codeAPFailed &&
			res.ExternalID == apRefTerakhir(t.OrderID, r) {
			alasan := apAlasan(res.Message)
			if err := s.set(ctx, id, map[string]any{"status_message": TruncateStatusMessage(alasan)}); err != nil {
				return err
			}
			// Jawaban pertama tanpa alasan: pembeli baru bisa diminta
			// mengecek sekarang.
			if wa.AsksBuyer(codeAPFailed, alasan) && AskBuyerBlock(t) == "" {
				s.notifyCheckTarget(t)
			}
			return nil
		}
		return nil
	}
	if status == "SUCCESS" && Done(t.DigiflazzStatus) {
		s.Log.Warn("[JOB] AidiPay melaporkan sukses untuk pesanan yang sudah ditandai gagal, periksa pengembalian dana", "order", t.OrderID)
		s.notifyAdmin(t, "GANDA", "AidiPay melaporkan sukses untuk pesanan yang sudah ditandai gagal. Periksa pengembalian dananya.", "RC GANDA: sukses setelah gagal")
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
		ref := res.ExternalID
		if ref == "" {
			ref = r.ExternalID
		}
		lama := ref != r.ExternalID && percobaanLama(t, ref)
		r.Sukses = ref
		if err := s.apSave(ctx, id, r); err != nil {
			return err
		}
		if err := s.markSuccess(ctx, id, res.Serial, res.UUID); err != nil || !lama {
			return err
		}
		if last := apRefTerakhir(t.OrderID, r); last != "" && last != ref {
			s.laporGanda(t, "AidiPay")
		}
		return s.set(ctx, id, map[string]any{"status_message": "Transaksi berhasil (kiriman sebelumnya, ref " + ref + ")"})
	case "FAILED", "REFUND":
		ref := r.ExternalID
		if ref != "" && !slices.Contains(r.Refs, ref) {
			r.Refs = append(r.Refs, ref)
		}
		r.Attempt++
		r.ExternalID, r.Ref = "", ""
		if err := s.apSave(ctx, id, r); err != nil {
			return err
		}
		duplikat := apDuplikat(msg)
		if msg == "" {
			msg = "AidiPay menjawab " + status + " tanpa alasan. Cek di dashboard AidiPay, ref " + apRefTerakhir(t.OrderID, r)
		} else {
			msg = apAlasan(msg)
		}
		// Duplikat berarti percobaan sebelumnya mungkin sudah masuk: jangan
		// dikirim lagi lewat provider lain.
		if !duplikat {
			if ok, err := s.pindahCadangan(ctx, id, ProviderAidiPay, msg, true); ok || err != nil {
				return err
			}
		}
		return s.handleFailed(ctx, id, codeAPFailed, msg)
	}
	if msg == "" {
		msg = "Menunggu proses provider"
	}
	return s.handlePending(ctx, id, msg)
}

func apDuplikat(msg string) bool {
	m := strings.ToLower(msg)
	return strings.Contains(m, "duplikat") || strings.Contains(m, "duplicate")
}

// apAlasan adalah alasan gagal dari AidiPay untuk admin.
func apAlasan(msg string) string {
	if apDuplikat(msg) {
		return "AidiPay: " + msg + ". Cek dulu di dashboard apakah percobaan sebelumnya sukses, baru proses ulang."
	}
	return "AidiPay: " + msg
}

// percobaanLama: ext adalah ref kiriman yang sudah lewat.
func percobaanLama(t models.Transaction, ext string) bool {
	r := apState(t)
	if slices.Contains(r.Refs, ext) {
		return ext != r.ExternalID
	}
	for i := range r.Attempt {
		if ext == apRefLama(t.OrderID, i) {
			return true
		}
	}
	return false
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
		// Ref acak: ambil barisnya, lalu pastikan ref itu memang pernah dikirim.
		if n, ok := refTransaksi(order); ok && database.IsNotFound(err) {
			t, err = s.Transactions().Where("id", n).First(ctx)
			if err == nil && !slices.Contains(apState(t).Refs, order) {
				return ErrAidiPayUnknown
			}
		}
		if err == nil && t.Provider != ProviderAidiPay && strings.EqualFold(cb.Status, "SUCCESS") && deref(t.ProviderFallback) == ProviderAidiPay {
			s.laporGanda(t, "AidiPay")
		}
		// Sukses dari percobaan yang lalu tetap dicatat: pembelinya sudah
		// terisi, jadi pesanan tidak boleh dikirim lagi.
		lama := err == nil && strings.EqualFold(cb.Status, "SUCCESS") && percobaanLama(t, cb.ExternalID)
		if err == nil && (t.Provider != ProviderAidiPay || apState(t).ExternalID != cb.ExternalID && !lama) {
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
	// Hanya pesanan yang masih menunggu di AidiPay yang boleh ditanyakan:
	// pertanyaannya berupa TopUp ulang dengan external_id yang sama.
	t, err := s.Load(ctx, t.ID)
	if err != nil {
		return "", err
	}
	if t.Provider != ProviderAidiPay || Done(t.DigiflazzStatus) {
		return t.DigiflazzStatus, nil
	}
	r := apState(t)
	if r.ExternalID == "" {
		return "", errors.New("external_id tidak tercatat")
	}
	if strings.EqualFold(deref(t.ProductType), SyncPostpaid) && r.Ref == "" {
		return "", errors.New("tagihan belum terkirim ke AidiPay")
	}
	res, err := s.apSend(ctx, t, r)
	if err != nil {
		return "", err
	}
	return res.Status, s.applyAidiPay(ctx, t.ID, res)
}
