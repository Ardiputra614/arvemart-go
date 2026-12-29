package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/controllers"
	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// Ubah status oleh admin (detail transaksi web dan aplikasi). Status pesanan
// ditetapkan dengan alasan dan password akun; pembayaran hanya dicek ulang ke
// gateway. Semuanya tercatat di audit log.

const (
	AuditTxStatus  = "transaction.set_status"
	AuditTxRecheck = "transaction.recheck_payment"
	AuditTxRefund  = "transaction.mark_refunded"
	AuditTxSwitch  = "transaction.switch_provider"
)

// ManualForm adalah pilihan ubah status untuk satu transaksi.
type ManualForm struct {
	Status  bool   `json:"status"`  // boleh ditetapkan berhasil/gagal
	Reason  string `json:"reason"`  // kalau tidak boleh, kenapa
	Recheck bool   `json:"recheck"` // pembayaran bisa dicek ulang
	IPaymu  bool   `json:"ipaymu"`  // cek ulang perlu nomor transaksi iPaymu
	TrxID   string `json:"trx_id"`
	Refund  bool   `json:"refund"` // boleh ditandai sudah direfund
	// AskBuyer: WA cek nomor bisa dikirim; AskedAt: sudah pernah dikirim.
	AskBuyer bool       `json:"ask_buyer"`
	AskedAt  *time.Time `json:"asked_at"`
	// Ganti provider untuk pesanan gagal. SwitchWarn harus ditegaskan
	// (yakin=1 dan password); SwitchBlock: kenapa tidak bisa dipindah.
	SwitchTo    string `json:"switch_to"`
	SwitchWarn  string `json:"switch_warn"`
	SwitchBlock string `json:"switch_block"`
}

func manualForm(t models.Transaction) ManualForm {
	f := ManualForm{Reason: toko.ManualBlock(t)}
	f.Status = f.Reason == ""
	f.Refund = toko.RefundBlock(t) == ""
	f.Recheck = t.PaymentStatus != "settlement" && !strings.EqualFold(deref(t.PaymentType), "cash")
	if f.Recheck && !toko.IsTripay(t) && !toko.IsAidiPay(t) && !toko.IsMidtrans(t) {
		f.IPaymu, f.TrxID = true, deref(t.IpaymuReference)
	}
	return f
}

// txForm melengkapi manualForm dengan status WA cek nomor.
func (a *Admin) txForm(ctx context.Context, t models.Transaction) ManualForm {
	f := manualForm(t)
	al := a.Svc.PilihanAlihan(ctx, t)
	f.SwitchTo, f.SwitchWarn, f.SwitchBlock = al.Tujuan, al.Ingat, al.Halang
	asked, err := a.Svc.BuyerAsked(ctx, t.OrderID)
	if err != nil {
		a.log().Warn("[ADMIN] status WA cek nomor gagal dibaca", "order", t.OrderID, "error", err)
		return f
	}
	f.AskedAt = asked
	f.AskBuyer = asked == nil && toko.AskBuyerBlock(t) == ""
	return f
}

// askBuyer mengirim WA cek nomor ke pembeli, sekali per pesanan.
func (a *Admin) askBuyer(c *web.Context, _ *Input) (Out, error) {
	t, err := a.findTx(c.Context(), c.Param("id"))
	if err != nil {
		return Out{}, err
	}
	sent, err := a.Svc.SendBuyerCheck(context.WithoutCancel(c.Context()), t.ID)
	if err != nil {
		return Out{}, asAdminErr(err)
	}
	a.audit(c, toko.AuditTxAskBuyer, "transaction", sent.OrderID, nil, nil, nil)
	return Out{Message: "WA cek nomor dikirim ke pembeli"}, nil
}

// cekPassword meminta password akun admin sekali lagi, dengan batas tebakan
// yang sama seperti halaman lain.
func (a *Admin) cekPassword(c *web.Context, password string) error {
	if password == "" {
		return failOn(http.StatusBadRequest, "password", "Masukkan password akun kamu")
	}
	if wait := a.Guard.AllowUser(c); wait > 0 {
		return fail(http.StatusTooManyRequests, controllers.PesanTunggu(wait))
	}
	if !auth.Check(me(c).Password, password) {
		return failOn(http.StatusBadRequest, "password", "Password salah")
	}
	a.Guard.PassedUser(c)
	return nil
}

// setOrderStatus: status "success" atau "failed", alasan, password.
func (a *Admin) setOrderStatus(c *web.Context, in *Input) (Out, error) {
	t, err := a.findTx(c.Context(), c.Param("id"))
	if err != nil {
		return Out{}, err
	}
	status := in.Str("status")
	if !slices.Contains([]string{"success", "failed"}, status) {
		return Out{}, failOn(http.StatusBadRequest, "status", "Pilih Berhasil atau Gagal")
	}
	reason := in.Str("alasan")
	if len([]rune(reason)) < 5 || len(reason) > 500 {
		return Out{}, failOn(http.StatusBadRequest, "alasan", "Tulis alasannya (5 sampai 500 karakter)")
	}
	serial := in.Str("serial_number")
	if len(serial) > 255 {
		return Out{}, failOn(http.StatusBadRequest, "serial_number", "Serial number terlalu panjang")
	}
	if err := a.cekPassword(c, in.Raw("password")); err != nil {
		return Out{}, err
	}
	before, after, err := a.Svc.SetOrderStatus(context.WithoutCancel(c.Context()), t.ID, status == "success", serial)
	if err != nil {
		return Out{}, asAdminErr(err)
	}
	a.audit(c, AuditTxStatus, "transaction", t.OrderID,
		web.Map{"digiflazz_status": before.DigiflazzStatus, "last_error_code": before.LastErrorCode},
		web.Map{"digiflazz_status": after.DigiflazzStatus, "serial_number": after.SerialNumber},
		web.Map{"alasan": reason})
	msg := "Pesanan ditandai berhasil"
	if status == "failed" {
		msg = "Pesanan ditandai gagal. Uang pembeli tidak dikembalikan otomatis."
	}
	return Out{Message: msg, Data: txFull(after)}, nil
}

// markRefunded: alasan dan password. Hanya menandai, tidak mengirim uang.
func (a *Admin) markRefunded(c *web.Context, in *Input) (Out, error) {
	t, err := a.findTx(c.Context(), c.Param("id"))
	if err != nil {
		return Out{}, err
	}
	reason := in.Str("alasan")
	if len([]rune(reason)) < 5 || len(reason) > 500 {
		return Out{}, failOn(http.StatusBadRequest, "alasan", "Tulis alasannya (5 sampai 500 karakter)")
	}
	if err := a.cekPassword(c, in.Raw("password")); err != nil {
		return Out{}, err
	}
	after, err := a.Svc.MarkRefunded(context.WithoutCancel(c.Context()), t.ID)
	if err != nil {
		return Out{}, asAdminErr(err)
	}
	a.audit(c, AuditTxRefund, "transaction", t.OrderID,
		web.Map{"refunded_at": nil}, web.Map{"refunded_at": after.RefundedAt}, web.Map{"alasan": reason})
	return Out{Message: "Pesanan ditandai sudah direfund", Data: txFull(after)}, nil
}

// switchProvider memindah pesanan gagal ke provider lain. Kalau belum pasti
// provider lama menolak, perlu yakin=1 dan password akun.
func (a *Admin) switchProvider(c *web.Context, in *Input) (Out, error) {
	t, err := a.findTx(c.Context(), c.Param("id"))
	if err != nil {
		return Out{}, err
	}
	yakin := false
	if al := a.Svc.PilihanAlihan(c.Context(), t); al.Ingat != "" {
		if !in.Truthy("yakin", false) {
			return Out{}, failOn(http.StatusBadRequest, "yakin", al.Ingat)
		}
		if err := a.cekPassword(c, in.Raw("password")); err != nil {
			return Out{}, err
		}
		yakin = true
	}
	before, after, err := a.Svc.GantiProvider(context.WithoutCancel(c.Context()), t.ID, yakin)
	if err != nil {
		return Out{}, asAdminErr(err)
	}
	a.audit(c, AuditTxSwitch, "transaction", t.OrderID,
		web.Map{"provider": before.Provider, "last_error_code": before.LastErrorCode},
		web.Map{"provider": after.Provider, "buyer_sku_code": after.BuyerSKUCode},
		web.Map{"ditegaskan": yakin})
	return Out{Message: "Pesanan dikirim lewat " + deref(after.ProviderName), Data: txFull(after)}, nil
}

// recheckPayment mengecek pembayaran ke gateway.
func (a *Admin) recheckPayment(c *web.Context, in *Input) (Out, error) {
	t, err := a.findTx(c.Context(), c.Param("id"))
	if err != nil {
		return Out{}, err
	}
	status, err := a.Svc.RecheckPayment(context.WithoutCancel(c.Context()), t, in.Str("ipaymu_trx"))
	if err != nil {
		if _, ok := toko.IsCheckoutError(err); ok {
			return Out{}, asAdminErr(err)
		}
		a.log().Warn("[ADMIN] cek ulang pembayaran gagal", "order", t.OrderID, "error", err)
		return Out{}, fail(http.StatusBadGateway, "Gateway belum bisa dicek, coba lagi nanti")
	}
	a.audit(c, AuditTxRecheck, "transaction", t.OrderID, web.Map{"payment_status": t.PaymentStatus}, web.Map{"payment_status": status}, nil)
	label := map[string]string{"settlement": "lunas", "pending": "belum dibayar", "expired": "kedaluwarsa",
		"failed": "gagal", "cancel": "dibatalkan", "deny": "ditolak"}[status]
	if label == "" {
		label = status
	}
	return Out{Message: "Status pembayaran di gateway: " + label, Data: web.Map{"payment_status": status}}, nil
}

// ManualLog adalah satu baris riwayat ubah status.
type ManualLog struct {
	At       time.Time
	By, Text string
}

func jsonInto(s *string, v any) {
	if s != nil {
		_ = json.Unmarshal([]byte(*s), v)
	}
}

// riwayatManual adalah catatan ubah status sebuah transaksi untuk halaman
// detail: siapa, kapan, alasannya.
func (a *Admin) riwayatManual(ctx context.Context, orderID string) []ManualLog {
	rows, err := database.For[models.AuditLog](a.App.DB).Where("target_type", "transaction").Where("target_id", orderID).
		WhereIn("action", AuditTxStatus, AuditTxRecheck, AuditTxRefund, AuditTxSwitch, toko.AuditTxAskBuyer).OrderBy("id", "desc").Limit(20).Get(ctx)
	if err != nil {
		a.log().Warn("[ADMIN] riwayat ubah status gagal dibaca", "order", orderID, "error", err)
		return nil
	}
	out := make([]ManualLog, 0, len(rows))
	for _, r := range rows {
		l := ManualLog{At: r.CreatedAt, Text: "Cek ulang pembayaran", By: "-"}
		if r.Action == toko.AuditTxAskBuyer {
			l.Text = "WA cek nomor dikirim ke pembeli"
			if r.UserID == nil {
				l.By = "Otomatis"
			}
		}
		if r.UserID != nil {
			if u, err := models.Users().WithTrashed().Where("id", *r.UserID).First(ctx); err == nil {
				l.By = u.Name
			}
		}
		if r.Action == AuditTxStatus {
			var newData struct {
				Status string `json:"digiflazz_status"`
			}
			var meta struct {
				Alasan string `json:"alasan"`
			}
			jsonInto(r.NewData, &newData)
			jsonInto(r.Metadata, &meta)
			l.Text = "Ditandai " + map[string]string{"success": "berhasil", "failed": "gagal"}[newData.Status] + ": " + meta.Alasan
		}
		if r.Action == AuditTxSwitch {
			var newData struct {
				Provider string `json:"provider"`
			}
			jsonInto(r.NewData, &newData)
			l.Text = "Dipindah ke provider " + newData.Provider
		}
		if r.Action == AuditTxRefund {
			var meta struct {
				Alasan string `json:"alasan"`
			}
			jsonInto(r.Metadata, &meta)
			l.Text = "Ditandai sudah direfund: " + meta.Alasan
		}
		out = append(out, l)
	}
	return out
}
