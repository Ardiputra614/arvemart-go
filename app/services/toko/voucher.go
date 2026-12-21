package toko

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
	"arvemart-go/app/services/wa"
)

// VoucherError adalah alasan voucher tidak bisa dipakai, dengan pesan yang
// sama seperti arvemart-nextjs. NotFound membedakan status 404.
type VoucherError struct {
	Message  string
	NotFound bool
}

func (e *VoucherError) Error() string { return e.Message }

// FindVoucher mencari voucher berdasarkan kode (persis, seperti Next).
func FindVoucher(ctx context.Context, db *database.DB, code string) (models.Voucher, error) {
	v, err := database.For[models.Voucher](db).Where("code", strings.TrimSpace(code)).First(ctx)
	if database.IsNotFound(err) {
		return v, &VoucherError{Message: "Kode voucher tidak ditemukan", NotFound: true}
	}
	return v, err
}

// CheckVoucher memeriksa voucher untuk total belanja dan mengembalikan
// potongannya. Potongan tidak pernah lebih dari total belanja.
func CheckVoucher(v models.Voucher, total float64, now time.Time) (float64, error) {
	switch {
	case !v.IsActive:
		return 0, &VoucherError{Message: "Voucher sudah tidak aktif"}
	case now.Before(v.ValidFrom):
		return 0, &VoucherError{Message: "Voucher belum berlaku"}
	case now.After(v.ValidUntil):
		return 0, &VoucherError{Message: "Voucher sudah kedaluwarsa"}
	case v.MaxUses > 0 && v.UsedCount >= v.MaxUses:
		return 0, &VoucherError{Message: "Kuota voucher sudah habis"}
	case total < v.MinPurchase:
		return 0, &VoucherError{Message: "Minimal belanja Rp" + wa.Rupiah(v.MinPurchase) + " untuk menggunakan voucher ini"}
	}
	d := v.DiscountValue
	if v.DiscountType == "percentage" {
		d = total * v.DiscountValue / 100
	}
	return math.Max(0, math.Min(d, total)), nil
}

// UseVoucher memeriksa voucher lalu menambah used_count dalam satu
// langkah atomik, supaya kuota tidak terlewati walau dua pesanan masuk
// bersamaan.
func UseVoucher(ctx context.Context, db *database.DB, code string, total float64, now time.Time) (models.Voucher, float64, error) {
	v, err := FindVoucher(ctx, db, code)
	if err != nil {
		return v, 0, err
	}
	discount, err := CheckVoucher(v, total, now)
	if err != nil {
		return v, 0, err
	}
	// used_count dinaikkan di database (bukan dari nilai yang dibaca), jadi
	// dua pesanan bersamaan tidak bisa sama-sama lolos saat kuota tinggal 1.
	res, err := db.Exec(ctx, Rebind(db, "UPDATE vouchers SET used_count = used_count + 1 WHERE id = ? AND (max_uses <= 0 OR used_count < max_uses)"), v.ID)
	if err != nil {
		return v, 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return v, 0, &VoucherError{Message: "Kuota voucher sudah habis"}
	}
	v.UsedCount++
	return v, discount, nil
}

// ReleaseVoucher mengembalikan satu pemakaian voucher (pesanan batal dibuat).
func ReleaseVoucher(ctx context.Context, db *database.DB, id int64) error {
	_, err := db.Exec(ctx, Rebind(db, "UPDATE vouchers SET used_count = used_count - 1 WHERE id = ? AND used_count > 0"), id)
	return err
}

// IsVoucherError memberi tahu apakah err berasal dari pemeriksaan voucher.
func IsVoucherError(err error) bool {
	var ve *VoucherError
	return errors.As(err, &ve)
}

// PaymentFee menghitung biaya metode pembayaran untuk harga, sama dengan
// calculateTotalFee di halaman layanan: flat, percentage atau mixed.
func PaymentFee(m models.PaymentMethod, price float64) float64 {
	switch m.FeeType {
	case "flat":
		return m.NominalFee
	case "percentage":
		if m.PercentageFee > 0 {
			return price * m.PercentageFee / 100
		}
		return 0
	case "mixed":
		f := m.NominalFee
		if m.PercentageFee > 0 {
			f += price * m.PercentageFee / 100
		}
		return f
	}
	return 0
}

// PascaFee menghitung biaya di halaman pascabayar: persen ditambah nominal.
func PascaFee(m models.PaymentMethod, price float64) float64 {
	f := m.NominalFee
	if m.PercentageFee > 0 {
		f += price * m.PercentageFee / 100
	}
	return f
}
