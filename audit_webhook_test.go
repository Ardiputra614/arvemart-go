package main

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Ardiputra614/arves-go/arvestest"
	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// newOrder membuat pesanan QRIS tamu lewat API dan mengembalikan order id
// serta TransactionId iPaymu-nya.
func (e *tokoEnv) newOrder(t *testing.T, s seeded, customerNo string) (string, string) {
	t.Helper()
	var out map[string]any
	ext := arvestest.New(t, routesHandler(e.app))
	ext.JSON("POST", "/api/create-transaction", map[string]any{"product_id": s.diamond.ID, "product_name": "86", "customer_no": customerNo,
		"payment_method_name": "QRIS", "payment_method_id": s.qris.ID}).AssertOK().AssertJSON(&out)
	orderID := out["order_id"].(string)
	return orderID, deref(e.tx(t, orderID).IpaymuSessionID)
}

func (e *tokoEnv) callback(t *testing.T, orderID, trx, status string) *arvestest.Response {
	t.Helper()
	ext := arvestest.New(t, routesHandler(e.app))
	return ext.JSON("POST", "/api/webhook/ipaymu", map[string]any{"reference_id": orderID, "trx_id": trx, "status": status, "sid": "s"})
}

// Serangan: callback palsu berisi status "berhasil" untuk pesanan sendiri
// tanpa membayar. Kode lama memanggil "/payment/" (tidak ada Status di
// jawaban) lalu memercayai status dari isi callback.
func TestAttackFakeIpaymuCallbackDoesNotSettle(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	orderID, trx := e.newOrder(t, s, "123")
	e.callback(t, orderID, trx, "berhasil").AssertOK().AssertSee(`"status":"pending"`)
	if tr := e.tx(t, orderID); tr.PaymentStatus != "pending" || e.vip.orderCount() != 0 {
		t.Fatalf("callback palsu melunasi pesanan: %s, %d order", tr.PaymentStatus, e.vip.orderCount())
	}
	// trx_id kosong tidak dicek ke iPaymu.
	e.callback(t, orderID, "", "berhasil").AssertOK().AssertSee("pending_verification")
	if e.tx(t, orderID).PaymentStatus != "pending" {
		t.Fatal("trx_id kosong mengubah status")
	}
}

// Serangan: memakai trx_id pembayaran pesanan lain yang sudah lunas (dengan
// harga sama) untuk melunasi pesanan sendiri, saat iPaymu tidak mengirim
// ReferenceId di hasil cek.
func TestAttackReuseOtherOrdersIpaymuPayment(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	e.ip.noRef = true
	paidOrder, paidTrx := e.newOrder(t, s, "1")
	e.ip.mu.Lock()
	e.ip.status[paidTrx] = 1
	e.ip.mu.Unlock()
	e.callback(t, paidOrder, paidTrx, "berhasil").AssertOK().AssertSee("settlement")

	victim, _ := e.newOrder(t, s, "2")
	e.callback(t, victim, paidTrx, "berhasil").AssertStatus(400).AssertSee("Reference mismatch")
	if tr := e.tx(t, victim); tr.PaymentStatus != "pending" {
		t.Fatalf("pembayaran pesanan lain dipakai ulang: %s", tr.PaymentStatus)
	}
	if e.vip.orderCount() != 1 {
		t.Fatalf("order VIP = %d, ingin 1", e.vip.orderCount())
	}
}

// Serangan: pembayaran iPaymu dengan nominal kurang atau nol tidak melunasi
// pesanan.
func TestAttackIpaymuAmountTooLow(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	order, trx := e.newOrder(t, s, "1")
	for _, amount := range []float64{0, 1, 1000} {
		e.ip.mu.Lock()
		e.ip.status[trx], e.ip.amounts[trx] = 1, amount
		e.ip.mu.Unlock()
		e.callback(t, order, trx, "berhasil").AssertStatus(400).AssertSee("Amount mismatch")
	}
	if tr := e.tx(t, order); tr.PaymentStatus != "pending" {
		t.Fatalf("nominal kurang dianggap lunas: %s", tr.PaymentStatus)
	}
}

// Pesanan yang sudah ditandai kedaluwarsa lalu ternyata dibayar (VA masih
// berlaku) dibuka lagi dan dikirim, bukan dibiarkan "Gagal" dengan uang
// pembeli sudah masuk.
func TestPaidAfterExpireIsReopenedAndSent(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	orderID, trx := e.newOrder(t, s, "321")
	if ok, err := e.svc.ExpireOrder(context.Background(), orderID); !ok || err != nil {
		t.Fatalf("ExpireOrder: %v %v", ok, err)
	}
	e.ip.mu.Lock()
	e.ip.status[trx] = 1
	e.ip.mu.Unlock()
	e.callback(t, orderID, trx, "berhasil").AssertOK().AssertSee("settlement")
	tr := e.tx(t, orderID)
	if tr.PaymentStatus != "settlement" || e.vip.orderCount() != 1 || deref(tr.ProviderTrxID) == "" {
		t.Fatalf("pesanan dibayar setelah kedaluwarsa tidak dikirim: %+v (%d order)", tr, e.vip.orderCount())
	}
}

// Callback "pending" yang dicek sebelum callback lunas selesai tidak boleh
// menurunkan status lunas saat ia menulis belakangan.
func TestConcurrentPendingCallbackDoesNotDowngrade(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	orderID, trx := e.newOrder(t, s, "55")
	release := make(chan struct{})
	t.Cleanup(sync.OnceFunc(func() { close(release) }))
	entered := make(chan struct{})
	var calls int
	var mu sync.Mutex
	e.ip.mu.Lock()
	e.ip.onCheck = func(string) int {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n == 1 {
			close(entered)
			<-release
			return 0
		}
		return 1
	}
	e.ip.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.callback(t, orderID, trx, "pending")
	}()
	waitFor(t, entered)
	e.callback(t, orderID, trx, "berhasil").AssertOK().AssertSee("settlement")
	e.ip.mu.Lock()
	e.ip.onCheck = nil
	e.ip.mu.Unlock()
	release <- struct{}{}
	<-done
	if tr := e.tx(t, orderID); tr.PaymentStatus != "settlement" {
		t.Fatalf("callback terlambat menurunkan status lunas menjadi %q", tr.PaymentStatus)
	}
}

// Dua callback lunas untuk pesanan kedaluwarsa: yang terlambat tidak boleh
// mengembalikan pesanan yang sudah sukses dikirim ke "pending" (yang akan
// membuatnya dipesan lagi ke VIP).
func TestConcurrentReopenDoesNotResendFinishedOrder(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	orderID, trx := e.newOrder(t, s, "66")
	if _, err := e.svc.ExpireOrder(context.Background(), orderID); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	t.Cleanup(sync.OnceFunc(func() { close(release) }))
	entered := make(chan struct{})
	var calls int
	var mu sync.Mutex
	e.ip.mu.Lock()
	e.ip.onCheck = func(string) int {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n == 1 {
			close(entered)
			<-release
		}
		return 1
	}
	e.ip.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.callback(t, orderID, trx, "berhasil")
	}()
	waitFor(t, entered)
	e.callback(t, orderID, trx, "berhasil").AssertOK()
	tr := e.tx(t, orderID)
	if e.vip.orderCount() != 1 {
		t.Fatalf("order VIP = %d", e.vip.orderCount())
	}
	// VIP menyatakan sukses sebelum callback pertama selesai.
	ext := arvestest.New(t, routesHandler(e.app))
	ext.JSON("POST", "/api/webhook/vipreseller", map[string]any{"data": map[string]any{"trxid": deref(tr.ProviderTrxID), "status": "success", "note": "SN123"}}).AssertOK()
	if got := e.tx(t, orderID); !toko.Done(got.DigiflazzStatus) {
		t.Fatalf("setelah sukses: %s", got.DigiflazzStatus)
	}
	e.ip.mu.Lock()
	e.ip.onCheck = nil
	e.ip.mu.Unlock()
	release <- struct{}{}
	<-done
	got := e.tx(t, orderID)
	if !toko.Done(got.DigiflazzStatus) {
		t.Fatalf("callback terlambat membuka lagi pesanan sukses: %s", got.DigiflazzStatus)
	}
	_ = e.svc.RunDueRetries(context.Background())
	if e.vip.orderCount() != 1 {
		t.Fatalf("pesanan dikirim ulang ke VIP: %d order", e.vip.orderCount())
	}
}

// Kuota voucher tidak terlewati walau banyak pesanan memakai voucher yang
// sama bersamaan.
func TestVoucherQuotaUnderConcurrency(t *testing.T) {
	e := setupToko(t)
	e.seed(t)
	ctx := context.Background()
	now := time.Now().UTC()
	v := models.Voucher{Code: "RAME", DiscountType: "flat", DiscountValue: 1000, MaxUses: 3, ValidFrom: now.Add(-time.Hour), ValidUntil: now.Add(time.Hour), IsActive: true}
	if err := database.For[models.Voucher](e.app.DB).Create(ctx, &v); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	start := make(chan struct{})
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for attempt := 0; attempt < 20; attempt++ {
				_, _, err := toko.UseVoucher(ctx, e.app.DB, "RAME", 50000, time.Now().UTC())
				if err == nil {
					mu.Lock()
					ok++
					mu.Unlock()
					return
				}
				if toko.IsVoucherError(err) {
					return
				}
				// database terkunci (SQLite): coba lagi
				time.Sleep(time.Millisecond)
			}
		}()
	}
	close(start)
	wg.Wait()
	got, _ := toko.FindVoucher(ctx, e.app.DB, "RAME")
	if ok != 3 || got.UsedCount != 3 {
		t.Fatalf("voucher kuota 3 dipakai %d kali, used_count %d", ok, got.UsedCount)
	}
	// Pengembalian kuota juga dihitung di database.
	if err := toko.ReleaseVoucher(ctx, e.app.DB, v.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := toko.FindVoucher(ctx, e.app.DB, "RAME"); got.UsedCount != 2 {
		t.Fatalf("used_count setelah dikembalikan = %d", got.UsedCount)
	}
}

func waitFor(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal("cek status iPaymu tidak dipanggil")
	}
}

// Saat aplikasi berhenti, order yang sedang dikirim ke VIP ditunggu sampai
// hasilnya tersimpan; proses baru ditolak (dijalankan lagi oleh jadwal
// retry setelah start).
func TestDrainWaitsForOrderInFlight(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	orderID, trx := e.newOrder(t, s, "77")
	release := make(chan struct{})
	t.Cleanup(sync.OnceFunc(func() { close(release) }))
	entered := make(chan struct{})
	e.vip.mu.Lock()
	e.vip.onOrder = func() {
		close(entered)
		<-release
	}
	e.vip.mu.Unlock()
	e.ip.mu.Lock()
	e.ip.status[trx] = 1
	e.ip.mu.Unlock()
	go e.callback(t, orderID, trx, "berhasil")
	waitFor(t, entered)
	drained := make(chan bool)
	go func() { drained <- e.svc.Drain(5 * time.Second) }()
	select {
	case <-drained:
		t.Fatal("Drain selesai sebelum order yang sedang dikirim tersimpan")
	case <-time.After(100 * time.Millisecond):
	}
	release <- struct{}{}
	if !<-drained {
		t.Fatal("Drain kehabisan waktu")
	}
	if tr := e.tx(t, orderID); deref(tr.ProviderTrxID) != "VIP-1" {
		t.Fatalf("hasil order tidak tersimpan sebelum berhenti: %+v", tr.ProviderTrxID)
	}
	// Setelah berhenti, proses baru tidak dijalankan.
	other, _ := e.newOrder(t, s, "78")
	ot := e.tx(t, other)
	if _, err := e.svc.Transactions().Where("id", ot.ID).Update(context.Background(), map[string]any{"payment_status": "settlement"}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ProcessTopup(context.Background(), ot.ID); err != nil || e.vip.orderCount() != 1 {
		t.Fatalf("proses baru berjalan setelah Drain: %v %d", err, e.vip.orderCount())
	}
}

// updated_at (diisi trigger PostgreSQL / ON UPDATE MySQL) harus UTC walau
// zona waktu server database bukan UTC; cek status VIP memakai kolom ini.
func TestUpdatedAtIsUTC(t *testing.T) {
	e := setupToko(t)
	s := e.seed(t)
	orderID, _ := e.newOrder(t, s, "99")
	if _, err := e.svc.Transactions().Where("order_id", orderID).Update(context.Background(), map[string]any{"status_message": "x"}); err != nil {
		t.Fatal(err)
	}
	got := e.tx(t, orderID).UpdatedAt.UTC()
	if d := time.Since(got); d > time.Minute || d < -time.Minute {
		t.Fatalf("updated_at = %v, sekarang %v (selisih %v): bukan UTC", got, time.Now().UTC(), d)
	}
}
