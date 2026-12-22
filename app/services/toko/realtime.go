package toko

import (
	"context"

	"arvemart-go/app/models"
)

// Channel realtime. Isinya hanya status, tanpa data pribadi, karena siapa
// pun yang tahu order id bisa mendengarkan; halaman memuat ulang detailnya
// lewat server yang memeriksa hak akses.
const (
	// ChannelPublic berisi transaksi terbaru yang disamarkan (cek-transaksi).
	ChannelPublic = "transactions"
	// EventOrder dikirim di channel "order.{order_id}".
	EventOrder = "order_update"
	// EventPublic dikirim di ChannelPublic.
	EventPublic = "public_update"
)

// OrderChannel adalah nama channel satu transaksi.
func OrderChannel(orderID string) string { return "order." + orderID }

// OrderUpdate adalah isi event order_update, sama dengan data
// broadcastOrderUpdate di Next tanpa nomor seri.
type OrderUpdate struct {
	OrderID         string `json:"order_id"`
	PaymentStatus   string `json:"payment_status"`
	DigiflazzStatus string `json:"digiflazz_status"`
}

// PublicRow adalah baris transaksi terbaru yang disamarkan, sama dengan
// /api/transactions/recent.
type PublicRow struct {
	OrderID       string `json:"order_id"`
	CustomerNo    string `json:"customer_no"`
	GrossAmount   string `json:"gross_amount"`
	PaymentStatus string `json:"payment_status"`
	CreatedAt     string `json:"created_at"`
}

// Mask menyamarkan transaksi untuk daftar publik.
func (s *Service) Mask(t models.Transaction) PublicRow {
	return PublicRow{
		OrderID: MaskOrderID(t.OrderID), CustomerNo: MaskCustomerNo(t.CustomerNo),
		GrossAmount: MaskAmount(t.GrossAmount), PaymentStatus: t.PaymentStatus,
		CreatedAt: FormatIndoDateTime(t.CreatedAt, s.Loc),
	}
}

// Publish mengirim status transaksi ke halaman yang sedang terbuka.
func (s *Service) Publish(t models.Transaction) {
	if s.Hub == nil {
		return
	}
	s.Hub.Publish(OrderChannel(t.OrderID), EventOrder, OrderUpdate{OrderID: t.OrderID, PaymentStatus: t.PaymentStatus, DigiflazzStatus: t.DigiflazzStatus})
	s.Hub.Publish(ChannelPublic, EventPublic, s.Mask(t))
}

// PublishID memuat transaksi lalu mengirim statusnya.
func (s *Service) PublishID(ctx context.Context, id int64) {
	if t, err := s.Load(ctx, id); err == nil {
		s.Publish(t)
	}
}
