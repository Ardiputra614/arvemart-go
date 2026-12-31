package toko

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/packages/wagateway"

	"arvemart-go/app/models"
	"arvemart-go/app/services/wa"
)

// WA "cek nomor" ke pembeli: dikirim otomatis saat provider menolak karena
// tujuan keliru (wa.AsksBuyer), atau lewat tombol admin. Sekali per pesanan; tercatat
// di audit log sehingga tombolnya tahu pesan sudah dikirim.

// AuditTxAskBuyer adalah aksi audit log untuk WA cek nomor.
const AuditTxAskBuyer = "transaction.ask_buyer_check"

// AskBuyerBlock menjelaskan kenapa WA cek nomor tidak bisa dikirim, atau
// kosong kalau bisa. Hanya pesanan lunas yang ditolak VIP dan belum selesai.
func AskBuyerBlock(t models.Transaction) string {
	code := deref(t.LastErrorCode)
	switch {
	case t.PaymentStatus != "settlement":
		return "Pesanan belum lunas"
	case t.DigiflazzStatus != "pending" && t.DigiflazzStatus != "processing":
		return "Status pesanan sudah diputuskan"
	case t.RefundedAt != nil:
		return "Pesanan sudah direfund"
	case code != "VIP_FAILED" && code != "VIP_ERR" && code != codeAPFailed:
		return "Hanya untuk pesanan yang ditolak provider"
	case wagateway.Phone(t.WaPembeli) == "":
		return "Nomor WhatsApp pembeli tidak ada atau tidak valid"
	}
	return ""
}

// BuyerAsked adalah waktu WA cek nomor terakhir dikirim, atau nil.
func (s *Service) BuyerAsked(ctx context.Context, orderID string) (*time.Time, error) {
	row, err := database.For[models.AuditLog](s.DB).Where("target_type", "transaction").Where("target_id", orderID).
		Where("action", AuditTxAskBuyer).OrderBy("id", "desc").First(ctx)
	if database.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	at := row.CreatedAt
	return &at, nil
}

// SendBuyerCheck mengirim WA cek nomor atas permintaan admin. Pemanggil yang
// mencatat audit log, supaya pengirimnya ikut tercatat.
func (s *Service) SendBuyerCheck(ctx context.Context, id int64) (models.Transaction, error) {
	if !s.claim(ctx, id) {
		return models.Transaction{}, ErrBusy
	}
	defer s.release(id)
	t, err := s.Load(ctx, id)
	if err != nil {
		return t, err
	}
	if why := AskBuyerBlock(t); why != "" {
		return t, conflict(why)
	}
	asked, err := s.BuyerAsked(ctx, t.OrderID)
	if err != nil {
		return t, err
	}
	if asked != nil {
		return t, conflict("WA cek nomor sudah dikirim untuk pesanan ini")
	}
	if !s.WA.Configured() {
		return t, conflict("WhatsApp belum diatur (WA_GATEWAY_URL dan WA_GATEWAY_KEY)")
	}
	if err := s.sendCheckTarget(ctx, t); err != nil {
		return t, conflict("WA belum terkirim, coba lagi sebentar")
	}
	return t, nil
}

// sendCheckTarget mengirim pesannya. ref hanya memakai nomor pesanan, jadi
// wa-gateway juga menolak kiriman dobel.
func (s *Service) sendCheckTarget(ctx context.Context, t models.Transaction) error {
	p := models.Profil(ctx)
	info := txInfo(t)
	info.Store = p.ApplicationName
	info.Jenis = s.jenisTujuan(ctx, t)
	return s.WA.Send(ctx, t.WaPembeli, wa.CheckTargetText(info, storeWALink(p.NoWa)), "arvemart:"+t.OrderID+":cek-tujuan")
}

// jenisTujuan memilih kalimat pesan cek tujuan menurut jenis produknya.
func (s *Service) jenisTujuan(ctx context.Context, t models.Transaction) string {
	if t.ProductID == nil {
		return ""
	}
	p, err := database.For[models.Product](s.DB).Find(ctx, *t.ProductID)
	if err != nil {
		return ""
	}
	switch jenisProduk(p) {
	case "game":
		return "game"
	case "pulsa", "data", "emoney":
		return "hp"
	case "pln":
		return "pln"
	case jenisTagihan:
		if p.Category == "PLN Pascabayar" {
			return "pln"
		}
		return "tagihan"
	}
	return ""
}

// notifyCheckTarget adalah kiriman otomatis setelah provider menolak.
func (s *Service) notifyCheckTarget(t models.Transaction) {
	if t.WaPembeli == "" {
		return
	}
	s.Go(func(ctx context.Context) {
		if asked, err := s.BuyerAsked(ctx, t.OrderID); err != nil || asked != nil {
			return
		}
		if err := s.sendCheckTarget(ctx, t); err != nil || !s.WA.Configured() || wagateway.Phone(t.WaPembeli) == "" {
			return
		}
		row := models.AuditLog{Action: AuditTxAskBuyer, TargetType: "transaction", TargetID: fmt.Sprint(t.OrderID), CreatedAt: s.Now().UTC()}
		if err := database.For[models.AuditLog](s.DB).Create(ctx, &row); err != nil {
			s.Log.Warn("[WA] kiriman cek nomor gagal dicatat", "order", t.OrderID, "error", err)
		}
	})
}

// storeWALink membuat tautan wa.me dari nomor WhatsApp di Profil Aplikasi.
// Nomor berawalan 0 dianggap nomor Indonesia.
func storeWALink(no string) string {
	d := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, no)
	if strings.HasPrefix(d, "0") {
		d = "62" + d[1:]
	}
	if d == "" {
		return ""
	}
	return "https://wa.me/" + d
}
