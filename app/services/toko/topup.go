package toko

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/vip"
	"arvemart-go/app/services/wa"
)

// MaxRetries dan Backoff sama dengan lib/jobs.ts: 5 kali coba dengan jeda
// 1, 3, 5, 10 lalu 15 menit.
const MaxRetries = 5

// Backoff adalah jeda percobaan ulang dalam detik.
var Backoff = []int{60, 180, 300, 600, 900}

// leaseFor adalah lama sebuah proses memegang transaksi. Kolom lama
// retry_at dipakai sebagai kunci supaya dua proses (misalnya dua rilis saat
// deploy) tidak mengirim pesanan yang sama dua kali.
const leaseFor = 2 * time.Minute

// Transactions memulai query ke tabel transactions.
func (s *Service) Transactions() *database.Query[models.Transaction] {
	return database.For[models.Transaction](s.DB)
}

// Load mengambil transaksi berdasarkan id.
func (s *Service) Load(ctx context.Context, id int64) (models.Transaction, error) {
	return s.Transactions().Find(ctx, id)
}

// LoadOrder mengambil transaksi berdasarkan order_id.
func (s *Service) LoadOrder(ctx context.Context, orderID string) (models.Transaction, error) {
	return s.Transactions().Where("order_id", orderID).First(ctx)
}

func (s *Service) set(ctx context.Context, id int64, vals map[string]any) error {
	_, err := s.Transactions().Where("id", id).Update(ctx, vals)
	return err
}

func (s *Service) claim(ctx context.Context, id int64) bool {
	if _, busy := s.locks.LoadOrStore(id, true); busy {
		return false
	}
	now := s.Now().UTC()
	n, err := s.Transactions().Where("id", id).
		WhereRaw("retry_at IS NULL OR retry_at < ?", now.Add(-leaseFor)).
		Update(ctx, map[string]any{"retry_at": now})
	if err != nil || n == 0 {
		s.locks.Delete(id)
		return false
	}
	return true
}

func (s *Service) release(id int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = s.set(ctx, id, map[string]any{"retry_at": nil})
	s.locks.Delete(id)
}

// CodeVIPPending menandai pesanan yang sudah diterima VIP dan menunggu
// callback. Kolom last_error_code hanya VARCHAR(10), jadi kode "VIP_PENDING"
// tersimpan terpotong "VIP_PENDIN", sama seperti data dari arvemart-nextjs.
const CodeVIPPending = "VIP_PENDIN"

// CodeVIPCheck menandai pesanan yang sedang atau sudah dikirim ke VIP tetapi
// jawabannya belum diketahui (batas waktu habis, koneksi putus, server mati
// di tengah jalan). VIP mungkin sudah menerimanya dan permintaan order tidak
// membawa nomor pesanan kita, jadi pesanan ini tidak pernah dikirim ulang
// otomatis. Admin mengecek riwayat di VIP, lalu menekan retry di monitor
// atau mengubah statusnya.
const CodeVIPCheck = "VIP_CHECK"

const (
	msgSending = "Mengirim pesanan ke provider..."
	msgCheck   = "Pesanan sedang dicek admin ke provider"
	// checkAfter: pengiriman yang belum ada hasilnya setelah selama ini
	// berarti prosesnya mati (batas waktu permintaan ke VIP 60 detik).
	checkAfter = 5 * time.Minute
)

// SafetyRetry adalah jadwal cadangan saat transaksi baru lunas: jika job
// topup di antrean hilang (misalnya server restart sebelum job berjalan),
// jadwal retry tiap menit tetap memprosesnya. Job yang berjalan normal
// mengosongkan atau mengganti next_retry_at, dan lease retry_at mencegah
// pesanan diproses dua kali bersamaan.
const SafetyRetry = 2 * time.Minute

// jamLog: format jam di log, waktu toko (WIB).
const jamLog = "2006-01-02 15:04:05 MST"

// samarkan membuang nomor tujuan, nomor WhatsApp dan nama pembeli dari
// pesan provider sebelum ditulis ke log.
func samarkan(t models.Transaction, msg string) string {
	rahasia := []string{t.CustomerNo, t.WaPembeli, deref(t.CustomerName)}
	rahasia = append(rahasia, strings.FieldsFunc(t.CustomerNo, func(r rune) bool { return r < '0' || r > '9' })...)
	for _, r := range rahasia {
		if len(r) >= 4 {
			msg = strings.ReplaceAll(msg, r, "***")
		}
	}
	return msg
}

// setBelumSukses mengubah pesanan kecuali yang sudah sukses, sehingga kabar
// pending atau gagal yang datang belakangan tidak membalikkan hasilnya.
func (s *Service) setBelumSukses(ctx context.Context, id int64, vals map[string]any) (bool, error) {
	n, err := s.Transactions().Where("id", id).
		WhereRaw("digiflazz_status IS NULL OR digiflazz_status NOT IN (?, ?)", "success", "Sukses").
		Update(ctx, vals)
	return n > 0, err
}

func sukses(t models.Transaction) bool {
	return t.DigiflazzStatus == "success" || t.DigiflazzStatus == "Sukses"
}

// Done memberi tahu apakah status pengiriman sudah akhir.
func Done(digiflazzStatus string) bool {
	switch digiflazzStatus {
	case "success", "Sukses", "cancelled", "failed", "Gagal":
		return true
	}
	return false
}

func txInfo(t models.Transaction) wa.Tx {
	return wa.Tx{OrderID: t.OrderID, ProductName: deref(t.ProductName), CustomerNo: t.CustomerNo,
		CustomerName: deref(t.CustomerName), WaPembeli: t.WaPembeli, GrossAmount: t.GrossAmount}
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// ProcessTopup mengirim transaksi yang sudah lunas ke VIP Reseller: cek
// cut off, potong saldo sekali, kirim order, lalu simpan hasilnya. Aman
// dijalankan ulang: transaksi yang sudah selesai, belum lunas, sedang
// diproses proses lain, atau sudah diterima VIP (menunggu callback)
// dilewati.
func (s *Service) ProcessTopup(ctx context.Context, id int64) error {
	if !s.running.TryRLock() {
		return nil // aplikasi sedang berhenti (Drain)
	}
	defer s.running.RUnlock()
	if !s.claim(ctx, id) {
		return nil
	}
	defer s.release(id)
	t, err := s.Load(ctx, id)
	if err != nil {
		if database.IsNotFound(err) {
			return nil
		}
		return err
	}
	if t.PaymentStatus != "settlement" || Done(t.DigiflazzStatus) {
		return nil
	}
	// Sudah diterima VIP dan menunggu callback: jangan pesan dua kali.
	if t.ProviderTrxID != nil && deref(t.LastErrorCode) == CodeVIPPending {
		return nil
	}
	// VIP sudah menolak atau menjawab gagal: hanya dikirim lagi atas
	// permintaan admin (Force Retry mengisi next_retry_at, perbaiki data
	// mengosongkan kodenya). Callback pembayaran yang berulang tidak boleh
	// memesan lagi.
	if code := deref(t.LastErrorCode); (code == "VIP_FAILED" || code == "VIP_ERR" || code == codeAPFailed) && t.NextRetryAt == nil {
		return nil
	}
	// Jawaban VIP belum diketahui: tunggu admin (lihat CodeVIPCheck).
	if deref(t.LastErrorCode) == CodeVIPCheck {
		return nil
	}
	// Sudah menyerah setelah batas retry (saldo sudah dikembalikan): hanya
	// diproses lagi jika admin menjadwalkan ulang (ForceRetry mengisi
	// next_retry_at) atau nomor diperbaiki (retry_count kembali 0).
	if t.RetryCount >= MaxRetries && t.NextRetryAt == nil {
		return nil
	}

	// Provider yang dimatikan tidak dikirimi: pindah ke pasangannya, atau
	// tunggu diaktifkan lagi. Kiriman yang hasilnya belum diketahui tetap
	// ditanyakan ke provider yang sama.
	if dari := providerDari(t); t.ProviderTrxID == nil && deref(t.ProviderFallback) != fallbackUnsure && s.ProviderMati(ctx, dari) {
		if ok, err := s.pindahCadangan(ctx, id, dari, "provider dinonaktifkan", false); ok || err != nil {
			return err
		}
		return s.handleError(ctx, id, "PROV_OFF", "Provider sedang dinonaktifkan")
	}

	if t.ProductID != nil {
		p, err := database.For[models.Product](s.DB).Find(ctx, *t.ProductID)
		if err == nil && p.BuyerSKUCode != t.BuyerSKUCode {
			p, err = database.For[models.Product](s.DB).Where("buyer_sku_code", t.BuyerSKUCode).First(ctx)
		}
		if err == nil {
			now := s.Now().In(s.Loc)
			if InCutoff(p.StartCutOff, p.EndCutOff, now) {
				return s.delayForCutoff(ctx, t, p, now)
			}
		}
	}

	if t.Provider == ProviderAidiPay {
		return s.topupAidiPay(ctx, t)
	}

	if t.SaldoDebitedAt == nil {
		if err := s.debitSaldo(ctx, t); err != nil {
			var re *retryErr
			if errors.As(err, &re) {
				if re.code == "INSUFF" {
					if ok, ferr := s.pindahCadangan(ctx, id, providerVIP, re.msg, false); ok || ferr != nil {
						return ferr
					}
				}
				return s.handleError(ctx, id, re.code, re.msg)
			}
			return err
		}
	}
	if err := s.set(ctx, id, map[string]any{"provider": "vipreseller", "provider_name": "VIPayment"}); err != nil {
		return err
	}

	client := s.VIP()
	if !client.Configured() {
		return s.handleError(ctx, id, "VIP_ERROR", "VIP-Reseller API error: VIP-Reseller credentials not configured")
	}
	// Tandai dulu sebelum mengirim. Bila proses mati atau hasilnya gagal
	// disimpan, tanda ini mencegah pesanan yang sama dikirim lagi.
	if err := s.set(ctx, id, map[string]any{"last_error_code": CodeVIPCheck, "status_message": msgSending,
		"next_retry_at": nil, "digiflazz_sent_at": s.Now().UTC()}); err != nil {
		return err
	}
	dataNo, zone := SplitZone(deref(t.ProductType), t.CustomerNo)
	res, err := client.Order(ctx, deref(t.ProductType), t.BuyerSKUCode, dataNo, zone, max(t.Quantity, 1))
	if err != nil && len(res.Raw) == 0 {
		if vip.NotSent(err) {
			return s.handleError(ctx, id, "VIP_ERROR", "VIP-Reseller API error: "+err.Error())
		}
		// ctx bisa sudah habis; pencatatan ini tidak boleh ikut batal
		return s.handleCheck(context.WithoutCancel(ctx), id, "jawaban VIP-Reseller tidak diterima: "+err.Error())
	}
	data := res.Order()
	now := s.Now().UTC()
	vals := map[string]any{"digiflazz_response": string(res.Raw), "digiflazz_sent_at": now}
	if data.TrxID != "" {
		vals["provider_trx_id"] = data.TrxID
	} else {
		vals["provider_trx_id"] = nil
	}
	if err := s.set(ctx, id, vals); err != nil {
		return err
	}
	// Callback bisa mendahului jawaban ini: pesanan yang sudah selesai atau
	// sudah dialihkan tidak disentuh lagi.
	if cur, err := s.Load(ctx, id); err != nil || providerDari(cur) != providerVIP || Done(cur.DigiflazzStatus) {
		return err
	}
	if !res.Result {
		msg := res.Message
		if msg == "" {
			msg = "Pesanan ditolak VipReseller"
		}
		if ok, err := s.pindahCadangan(ctx, id, providerVIP, msg, false); ok || err != nil {
			return err
		}
		return s.handleFailed(ctx, id, "VIP_FAILED", msg)
	}
	s.Log.Info("[JOB] pesanan diterima VIP", "order", t.OrderID, "trxid", data.TrxID, "status", data.Status)
	msg := res.Message
	switch data.Status {
	case "success":
		return s.markSuccess(ctx, id, serialVIP(t, data), data.TrxID)
	case "waiting", "pending", "processing":
		// "waiting" adalah status normal setelah pesanan dibuat.
		s.recordPartial(ctx, id, data.Status, data.Count, data.Remain)
		if msg == "" {
			msg = "Menunggu proses provider"
		}
		return s.handlePending(ctx, id, msg)
	case "error":
		if msg == "" {
			msg = "Terjadi kesalahan saat diproses"
		}
		if ok, err := s.pindahCadangan(ctx, id, providerVIP, msg, true); ok || err != nil {
			return err
		}
		return s.handleFailed(ctx, id, "VIP_ERR", msg)
	}
	if msg == "" {
		msg = "Status tidak dikenal"
	}
	if data.TrxID == "" {
		return s.handleCheck(ctx, id, "VIP-Reseller menjawab tanpa nomor transaksi: "+msg)
	}
	return s.handleUnknown(ctx, id, msg)
}

func (s *Service) delayForCutoff(ctx context.Context, t models.Transaction, p models.Product, now time.Time) error {
	next := CutoffEnd(p.StartCutOff, p.EndCutOff, now)
	at := now.Add(time.Hour)
	if next != nil {
		at = *next
	}
	msg := TruncateStatusMessage(fmt.Sprintf("Transaksi ditunda karena produk %s sedang cut off (%s - %s)",
		deref(t.ProductName), p.StartCutOff, p.EndCutOff))
	if err := s.set(ctx, t.ID, map[string]any{
		"digiflazz_status": "pending", "status_message": msg, "last_error_code": "CUTOFF", "next_retry_at": at.UTC(),
	}); err != nil {
		return err
	}
	s.Log.Warn("[JOB] pengiriman ke VIP ditunda", "order", t.OrderID, "kode", "CUTOFF",
		"alasan", "cut off "+p.StartCutOff+" - "+p.EndCutOff, "sampai", at.In(s.Loc).Format(jamLog))
	s.Dispatch(ctx, t.ID, max(at.Sub(now), time.Second))
	s.PublishID(ctx, t.ID)
	return nil
}

type retryErr struct{ code, msg string }

func (e *retryErr) Error() string { return e.code + ": " + e.msg }

// debitSaldo memotong saldo_vip sebesar harga beli dan menandai
// saldo_debited_at dalam satu transaksi database. Saldo yang kurang tidak
// pernah dipotong.
func (s *Service) debitSaldo(ctx context.Context, t models.Transaction) error {
	profil, err := database.For[models.ProfilAplikasi](s.DB).OrderBy("id").First(ctx)
	if database.IsNotFound(err) {
		return &retryErr{"NOPROF", "Konfigurasi aplikasi tidak ditemukan"}
	}
	if err != nil {
		return err
	}
	price := t.PurchasePrice
	if profil.SaldoVip < price {
		return &retryErr{"INSUFF", fmt.Sprintf("Saldo tidak cukup (saldo_vip): tersedia %v, dibutuhkan %v", profil.SaldoVip, price)}
	}
	now := s.Now().UTC()
	insufficient := false
	err = s.DB.Transaction(ctx, func(tx *database.DB) error {
		n, err := database.For[models.Transaction](tx).Where("id", t.ID).WhereNull("saldo_debited_at").
			Update(ctx, map[string]any{"saldo_debited_at": now, "saldo_hold_until": nil, "digiflazz_status": "processing",
				"status_message": "Saldo dipotong, memproses transaksi..."})
		if err != nil || n == 0 {
			return err // n == 0: sudah dipotong proses lain
		}
		res, err := tx.Exec(ctx, "UPDATE profil_aplikasis SET saldo_vip = saldo_vip - ? WHERE id = ? AND saldo_vip >= ?", price, profil.ID, price)
		if err != nil {
			return err
		}
		if rows, _ := res.RowsAffected(); rows == 0 {
			insufficient = true
			return errors.New("saldo kurang")
		}
		return nil
	})
	if insufficient {
		return &retryErr{"INSUFF", fmt.Sprintf("Saldo tidak cukup (saldo_vip): dibutuhkan %v", price)}
	}
	return err
}

// refundSaldo mengembalikan harga beli ke saldo_vip sekali saja: tanda
// saldo_debited_at dikosongkan bersama pengembaliannya.
func (s *Service) refundSaldo(ctx context.Context, t models.Transaction) error {
	profil, err := database.For[models.ProfilAplikasi](s.DB).OrderBy("id").First(ctx)
	if err != nil {
		return err
	}
	return s.DB.Transaction(ctx, func(tx *database.DB) error {
		n, err := database.For[models.Transaction](tx).Where("id", t.ID).WhereNotNull("saldo_debited_at").
			Update(ctx, map[string]any{"saldo_debited_at": nil})
		if err != nil || n == 0 {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE profil_aplikasis SET saldo_vip = saldo_vip + ? WHERE id = ?", t.PurchasePrice, profil.ID)
		if err == nil {
			s.Log.Info("[JOB] saldo dikembalikan", "order", t.OrderID, "jumlah", t.PurchasePrice)
		}
		return err
	})
}

// markSuccess menandai transaksi berhasil, lalu mengirim WA ke pembeli.
func (s *Service) markSuccess(ctx context.Context, id int64, sn, trxID string) error {
	vals := map[string]any{
		"digiflazz_status": "success", "payment_status": "settlement",
		"status_message": "Transaksi berhasil", "serial_number": nullable(sn),
		"retry_count": 0, "last_error_code": nil, "next_retry_at": nil,
	}
	if trxID != "" {
		vals["provider_trx_id"] = trxID
	}
	if err := s.set(ctx, id, vals); err != nil {
		return err
	}
	t, err := s.Load(ctx, id)
	if err != nil {
		return err
	}
	s.Log.Info("[JOB] topup sukses", "order", t.OrderID)
	s.notifySuccess(t, sn)
	s.Publish(t)
	return nil
}

func (s *Service) notifySuccess(t models.Transaction, sn string) {
	if t.WaPembeli == "" {
		return
	}
	s.Go(func(ctx context.Context) {
		info := txInfo(t)
		info.Store = models.Profil(ctx).ApplicationName
		if s.BaseURL != "" {
			info.Link = s.BaseURL + "/history/" + url.PathEscape(t.OrderID)
		}
		_ = s.WA.Send(ctx, t.WaPembeli, wa.SuccessText(info, sn), "arvemart:"+t.OrderID+":sukses")
	})
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// handlePending: VIP sudah menerima pesanan dan hasilnya datang lewat
// callback atau cek status. Jadwal retry dikosongkan supaya pesanan tidak
// dikirim ulang.
func (s *Service) handlePending(ctx context.Context, id int64, msg string) error {
	_, err := s.setBelumSukses(ctx, id, map[string]any{
		"digiflazz_status": "pending", "status_message": TruncateStatusMessage(msg),
		"last_error_code": CodeVIPPending, "next_retry_at": nil,
	})
	s.PublishID(ctx, id)
	return err
}

// handleFailed: saldo dikembalikan, pembeli tetap melihat pending, admin
// diberi tahu lewat WA dan Telegram. Tidak dijadwalkan ulang otomatis.
func (s *Service) handleFailed(ctx context.Context, id int64, rc, msg string) error {
	t, err := s.Load(ctx, id)
	if err != nil || sukses(t) {
		return err
	}
	if t.SaldoDebitedAt != nil {
		if err := s.refundSaldo(ctx, t); err != nil {
			s.Log.Error("[JOB] gagal mengembalikan saldo", "order", t.OrderID, "error", err)
		}
	}
	if ok, err := s.setBelumSukses(ctx, id, map[string]any{
		"digiflazz_status": "pending", "status_message": TruncateStatusMessage(msg),
		"last_error_code": TruncateErrorCode(rc), "next_retry_at": nil,
		// minimal 1 percobaan gagal, supaya tetap tampil di Monitor Provider
		"retry_count": max(t.RetryCount, 1),
	}); err != nil || !ok {
		return err
	}
	s.Log.Warn("[JOB] topup gagal (pembeli tetap melihat pending)", "order", t.OrderID, "rc", rc, "alasan", samarkan(t, msg))
	s.notifyAdmin(t, rc, msg, fmt.Sprintf("RC %s: %s", rc, msg))
	if wa.AsksBuyer(rc, msg) {
		s.notifyCheckTarget(t)
	}
	s.PublishID(ctx, id)
	return nil
}

func (s *Service) notifyAdmin(t models.Transaction, rc, msg, tg string) {
	s.Go(func(ctx context.Context) {
		if admin := wa.AdminPhone(); admin != "" {
			ref := fmt.Sprintf("arvemart:%s:gagal:%s:%d:%d", t.OrderID, rc, t.RetryCount, s.Now().Unix()/60)
			_ = s.WA.Send(ctx, admin, wa.FailedAdminText(txInfo(t), rc, msg), ref)
		}
		_ = wa.OrderFailedTelegram(ctx, t.OrderID, tg)
	})
}

// handleUnknown: VIP menerima pesanan (ada nomor transaksi) dengan status
// yang tidak dikenal. Hasilnya ditunggu lewat callback atau cek status, sama
// seperti pesanan pending; admin diberi tahu.
func (s *Service) handleUnknown(ctx context.Context, id int64, msg string) error {
	if err := s.tandaiRagu(ctx, id); err != nil {
		return err
	}
	if t, err := s.Load(ctx, id); err == nil {
		s.notifyAdmin(t, "VIP_UNKNOWN", msg, "RC VIP_UNKNOWN (tidak dikenal): "+msg)
	}
	return s.handlePending(ctx, id, msg)
}

// handleCheck: tidak diketahui apakah VIP menerima pesanan. Saldo tetap
// terpotong, tidak ada pengiriman ulang otomatis, dan admin diminta mengecek.
func (s *Service) handleCheck(ctx context.Context, id int64, why string) error {
	if err := s.tandaiRagu(ctx, id); err != nil {
		return err
	}
	if ok, err := s.setBelumSukses(ctx, id, map[string]any{
		"digiflazz_status": "pending", "status_message": msgCheck,
		"last_error_code": CodeVIPCheck, "next_retry_at": nil,
	}); err != nil || !ok {
		return err
	}
	t, err := s.Load(ctx, id)
	if err != nil {
		return err
	}
	s.Log.Error("[JOB] hasil pesanan VIP tidak diketahui, perlu dicek admin", "order", t.OrderID, "sebab", samarkan(t, why))
	nama := "VIP-Reseller"
	if t.Provider == ProviderAidiPay {
		nama = "AidiPay"
	}
	msg := "Cek riwayat di " + nama + " dulu. Kalau pesanan belum masuk, tekan retry di monitor. Kalau sudah masuk, ubah statusnya di halaman transaksi. (" + why + ")"
	s.notifyAdmin(t, CodeVIPCheck, msg, "RC "+CodeVIPCheck+": "+msg)
	s.PublishID(ctx, id)
	return nil
}

// checkInterrupted menemukan pengiriman yang tidak pernah selesai karena
// aplikasi mati di tengah jalan, lalu memintakan pengecekan ke admin.
func (s *Service) checkInterrupted(ctx context.Context) error {
	rows, err := s.Transactions().WhereIn("digiflazz_status", "pending", "processing").
		Where("last_error_code", CodeVIPCheck).Where("status_message", msgSending).
		Where("digiflazz_sent_at", "<", s.Now().UTC().Add(-checkAfter)).Select("id").Limit(20).Get(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := s.handleCheck(ctx, r.ID, "aplikasi berhenti saat pesanan dikirim"); err != nil {
			return err
		}
	}
	return nil
}

// handleError dipakai hanya bila pesanan pasti belum sampai ke VIP (koneksi
// gagal, saldo catatan kurang, konfigurasi belum ada): percobaan ulang
// dijadwalkan dengan jeda bertambah, dan setelah MaxRetries kali transaksi
// dianggap gagal (handleFailed).
func (s *Service) handleError(ctx context.Context, id int64, code, msg string) error {
	t, err := s.Load(ctx, id)
	if err != nil || sukses(t) {
		return err
	}
	retry := t.RetryCount
	// Kiriman AidiPay yang pernah tak terjawab tidak boleh dianggap gagal.
	if retry+1 >= MaxRetries && t.Provider == ProviderAidiPay && deref(t.ProviderFallback) == fallbackUnsure {
		return s.handleCheck(ctx, id, msg)
	}
	wait := Backoff[min(retry, len(Backoff)-1)]
	at := s.Now().UTC().Add(time.Duration(wait) * time.Second)
	if ok, err := s.setBelumSukses(ctx, id, map[string]any{
		"digiflazz_status": "pending", "last_error_code": TruncateErrorCode(code),
		"status_message": TruncateStatusMessage(msg), "retry_count": retry + 1, "next_retry_at": at,
	}); err != nil || !ok {
		return err
	}
	if retry+1 >= MaxRetries {
		s.Log.Warn("[JOB] batas retry tercapai", "order", t.OrderID)
		return s.handleFailed(ctx, id, code, fmt.Sprintf("Gagal setelah %dx retry: %s", MaxRetries, msg))
	}
	s.Log.Warn("[JOB] pengiriman ke provider diulang", "order", t.OrderID, "percobaan", fmt.Sprintf("%d/%d", retry+1, MaxRetries),
		"kode", code, "alasan", samarkan(t, msg), "jeda_detik", wait)
	s.Dispatch(ctx, id, time.Duration(wait)*time.Second)
	s.PublishID(ctx, id)
	return nil
}

// recordPartial mencatat Sosmed yang baru terisi sebagian (status
// processing dengan jumlah terisi dan sisa). Pembeli tidak dikirimi WA: ia
// hanya menerima WA menunggu pembayaran, berhasil, dan tujuan keliru.
func (s *Service) recordPartial(ctx context.Context, id int64, status string, count, remain *int64) {
	if status != "processing" || count == nil || remain == nil || *count <= 0 || *remain <= 0 {
		return
	}
	t, err := s.Load(ctx, id)
	if err != nil {
		return
	}
	qty := int64(max(t.Quantity, 1))
	_ = s.set(ctx, id, map[string]any{
		"partial_count": *count, "partial_remain": *remain,
		"status_message": TruncateStatusMessage(fmt.Sprintf("Sebagian pesanan berjalan: %d/%d terisi, sisa %d diproses provider", *count, qty, *remain)),
	})
}

// ApplyProviderStatus menerapkan status dari callback atau cek status VIP
// ke transaksi: success, waiting/pending/processing (termasuk partial
// Sosmed) dan error. Transaksi yang sudah sukses tidak diubah lagi.
func (s *Service) ApplyProviderStatus(ctx context.Context, t models.Transaction, d vip.OrderData) error {
	// t bisa sudah basi (callback dan cek status berjalan bersamaan).
	cur, err := s.Load(ctx, t.ID)
	if err != nil {
		return err
	}
	if providerDari(cur) != providerVIP || (t.ProviderTrxID != nil && deref(cur.ProviderTrxID) != *t.ProviderTrxID) {
		if d.Status == "success" {
			s.laporGanda(cur, "VIP-Reseller")
		}
		return nil
	}
	t = cur
	if sukses(t) {
		return nil
	}
	// Ditetapkan gagal atau batal (misalnya oleh admin): jangan dihidupkan
	// dan dikirim ulang oleh kabar gagal atau pending. Kabar sukses tetap
	// dicatat karena itu kenyataannya.
	if Done(t.DigiflazzStatus) && d.Status != "success" {
		return nil
	}
	if Done(t.DigiflazzStatus) {
		s.Log.Warn("[JOB] VIP melaporkan sukses untuk pesanan yang sudah ditandai gagal, periksa pengembalian dana", "order", t.OrderID)
	}
	switch d.Status {
	case "success":
		sn := serialVIP(t, d)
		if sn == "" {
			sn = s.serialDariStatus(ctx, t)
		}
		return s.markSuccess(ctx, t.ID, sn, "")
	case "waiting", "pending", "processing":
		s.recordPartial(ctx, t.ID, d.Status, d.Count, d.Remain)
		s.PublishID(ctx, t.ID)
		return nil
	case "error":
		// Hanya untuk pesanan yang sedang ditunggu hasilnya. Kalau sudah
		// diputuskan gagal, menunggu admin, atau sedang dikirim lagi, kabar
		// ini milik percobaan sebelumnya.
		if code := deref(t.LastErrorCode); code != CodeVIPPending && code != "" {
			return nil
		}
		note := d.Note
		if note == "" {
			note = "Terjadi kesalahan saat diproses"
		}
		if ok, err := s.pindahCadangan(ctx, t.ID, providerVIP, note, true); ok || err != nil {
			return err
		}
		return s.handleFailed(ctx, t.ID, "VIP_ERR", note)
	}
	return nil
}

// laporGanda memberi tahu admin bahwa provider yang sudah ditinggalkan
// melaporkan sukses: pembeli mungkin terisi dua kali.
func (s *Service) laporGanda(t models.Transaction, dari string) {
	msg := dari + " melaporkan sukses untuk pesanan yang sudah dialihkan atau dikirim ulang. Cek riwayat kedua provider, pembeli mungkin terisi dua kali."
	s.Log.Error("[CADANGAN] "+msg, "order", t.OrderID)
	s.notifyAdmin(t, "GANDA", msg, "RC GANDA: "+msg)
}

// RunDueRetries memproses transaksi lunas yang jadwal retry-nya sudah
// lewat (jadwal tiap menit; padanan startJobScheduler).
func (s *Service) RunDueRetries(ctx context.Context) error {
	rows, err := s.Transactions().WhereIn("digiflazz_status", "pending", "processing").
		Where("payment_status", "settlement").WhereNotNull("next_retry_at").
		Where("next_retry_at", "<=", s.Now().UTC()).Select("id").Limit(20).Get(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		s.Dispatch(ctx, r.ID, 0)
	}
	return nil
}

// CheckPendingStatus menanyakan status ke VIP untuk pesanan yang sudah
// diterima VIP tetapi callback-nya belum datang lebih dari 5 menit. Ini
// jaring pengaman jika callback hilang.
func (s *Service) CheckPendingStatus(ctx context.Context) error {
	if err := s.checkInterrupted(ctx); err != nil {
		return err
	}
	client := s.VIP()
	now := s.Now().UTC()
	rows, err := s.Transactions().WhereIn("digiflazz_status", "pending", "processing").
		Where("payment_status", "settlement").Where("last_error_code", CodeVIPPending).WhereNotNull("provider_trx_id").
		Where("updated_at", "<", now.Add(-5*time.Minute)).Where("created_at", ">", now.Add(-72*time.Hour)).
		OrderBy("id").Limit(20).Get(ctx)
	if err != nil {
		return err
	}
	for _, t := range rows {
		if t.Provider == ProviderAidiPay {
			if _, err := s.checkAidiPay(ctx, t); err != nil {
				s.Log.Warn("[JOB] cek status AidiPay gagal", "order", t.OrderID, "error", err)
				continue
			}
			_ = s.set(ctx, t.ID, map[string]any{"updated_at": s.Now().UTC()})
			continue
		}
		if !client.Configured() {
			continue
		}
		res, err := client.Status(ctx, deref(t.ProductType), deref(t.ProviderTrxID))
		if err != nil || !res.Result {
			continue
		}
		d := res.Order()
		if d.Status == "" {
			continue
		}
		if err := s.ApplyProviderStatus(ctx, t, d); err != nil {
			s.Log.Warn("[JOB] cek status gagal", "order", t.OrderID, "error", err)
			continue
		}
		// tandai sudah dicek supaya tidak ditanya lagi setiap 5 menit
		_ = s.set(ctx, t.ID, map[string]any{"updated_at": s.Now().UTC()})
	}
	return nil
}

// ExpireOrder menandai pembayaran pending sebagai kedaluwarsa, sama dengan
// POST /transaction/{orderid}/expire. Mengembalikan false jika transaksi
// sudah tidak pending.
func (s *Service) ExpireOrder(ctx context.Context, orderID string) (bool, error) {
	n, err := s.Transactions().Where("order_id", orderID).Where("payment_status", "pending").
		Update(ctx, map[string]any{"payment_status": "expired", "digiflazz_status": "Gagal", "status_message": "Pembayaran kadaluarsa"})
	if err != nil || n == 0 {
		return false, err
	}
	if t, err := s.LoadOrder(ctx, orderID); err == nil {
		s.Publish(t)
	}
	return true, nil
}

// ExpireOverdue menandai pembayaran yang batas waktunya (ipaymu_expiry,
// midtrans_expiry atau tripay_expiry) sudah lewat sebagai kedaluwarsa, walau
// halaman pembeli tidak dibuka. Pesanan Midtrans dan Tripay dicek ulang dulu
// ke gateway, supaya pembayaran yang notifikasinya belum sampai tidak ikut
// ditutup.
func (s *Service) ExpireOverdue(ctx context.Context) error {
	now := s.Now().UTC()
	rows, err := s.Transactions().Where("payment_status", "pending").WhereNotNull("ipaymu_expiry").
		Where("ipaymu_expiry", "<", now).Select("id", "order_id").Limit(100).Get(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if _, err := s.ExpireOrder(ctx, r.OrderID); err != nil {
			return err
		}
	}
	mt, err := s.Transactions().Where("payment_status", "pending").WhereNotNull("midtrans_expiry").
		Where("midtrans_expiry", "<", now).Limit(100).Get(ctx)
	if err != nil {
		return err
	}
	for _, t := range mt {
		if IsMidtrans(t) {
			st, err := s.MidtransVerify(ctx, t)
			if err != nil {
				s.Log.Warn("cek Midtrans sebelum kedaluwarsa gagal", "order", t.OrderID, "error", err)
				continue // dicoba lagi menit berikutnya
			}
			if st != "pending" {
				continue
			}
		}
		if _, err := s.ExpireOrder(ctx, t.OrderID); err != nil {
			return err
		}
	}
	ap, err := s.Transactions().Where("payment_status", "pending").WhereNotNull("aidipay_expiry").
		Where("aidipay_expiry", "<", now).Limit(100).Get(ctx)
	if err != nil {
		return err
	}
	for _, t := range ap {
		st, err := s.AidiPayVerify(ctx, t)
		if err != nil {
			s.Log.Warn("cek AidiPay sebelum kedaluwarsa gagal", "order", t.OrderID, "error", err)
			// Sehari lewat batas bayar: ditutup walau statusnya tak terbaca.
			if t.AidiPayExpiry != nil && now.Sub(*t.AidiPayExpiry) < 24*time.Hour {
				continue
			}
		} else if st != "pending" {
			continue
		}
		if _, err := s.ExpireOrder(ctx, t.OrderID); err != nil {
			return err
		}
	}
	tp, err := s.Transactions().Where("payment_status", "pending").WhereNotNull("tripay_expiry").
		Where("tripay_expiry", "<", now).Limit(100).Get(ctx)
	if err != nil {
		return err
	}
	for _, t := range tp {
		if IsTripay(t) {
			st, err := s.TripayVerify(ctx, t)
			if err != nil {
				s.Log.Warn("cek Tripay sebelum kedaluwarsa gagal", "order", t.OrderID, "error", err)
				continue // dicoba lagi menit berikutnya
			}
			if st != "pending" {
				continue
			}
		}
		if _, err := s.ExpireOrder(ctx, t.OrderID); err != nil {
			return err
		}
	}
	return nil
}

// ConfirmProvider mencatat nomor transaksi VIP untuk pesanan yang hasilnya
// belum diketahui (CodeVIPCheck), setelah admin menemukannya di riwayat VIP.
// Hasil akhirnya lalu diambil lewat callback atau cek status seperti biasa.
// Mengembalikan false bila pesanan tidak sedang menunggu pengecekan.
func (s *Service) ConfirmProvider(ctx context.Context, id int64, trxID string) (bool, error) {
	n, err := s.Transactions().Where("id", id).Where("last_error_code", CodeVIPCheck).Where("status_message", msgCheck).
		Update(ctx, map[string]any{"provider_trx_id": trxID, "last_error_code": CodeVIPPending, "status_message": "Menunggu proses provider",
			"updated_at": s.Now().UTC()})
	if err != nil || n == 0 {
		return false, err
	}
	s.PublishID(ctx, id)
	return true, nil
}

// RetryMeta adalah keterangan retry untuk monitor admin.
type RetryMeta struct {
	IsRetryable bool       `json:"is_retryable"`
	WillRetry   bool       `json:"will_retry"`
	NextRetryAt *time.Time `json:"next_retry_at"`
}

// MetaFor menghitung RetryMeta seperti retryMeta di lib/jobs.ts.
func MetaFor(t models.Transaction) RetryMeta {
	active := t.DigiflazzStatus == "pending" || t.DigiflazzStatus == "processing"
	return RetryMeta{
		IsRetryable: active && t.RetryCount < MaxRetries,
		WillRetry:   active && t.NextRetryAt != nil && t.RetryCount < MaxRetries,
		NextRetryAt: t.NextRetryAt,
	}
}
