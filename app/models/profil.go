package models

import (
	"context"

	"github.com/Ardiputra614/arves-go/database"
)

// ProfilAplikasi berisi nama toko, logo, kontak dan halaman kebijakan.
type ProfilAplikasi struct {
	database.Model
	ApplicationName string  `db:"application_name" json:"application_name"`
	ApplicationFee  string  `db:"application_fee" json:"application_fee"`
	Saldo           float64 `db:"saldo" json:"saldo"`
	SaldoVip        float64 `db:"saldo_vip" json:"saldo_vip"`
	SaldoAidiPay    float64 `db:"saldo_aidipay" json:"saldo_aidipay"`
	TermsCondition  string  `db:"terms_condition" json:"terms_condition"`
	PrivacyPolicy   string  `db:"privacy_policy" json:"privacy_policy"`
	RefundPolicy    string  `db:"refund_policy" json:"refund_policy"`
	Logo            string  `db:"logo" json:"logo"`
	NoWa            string  `db:"no_wa" json:"no_wa"`
	Instagram       string  `db:"instagram" json:"instagram"`
	Facebook        string  `db:"facebook" json:"facebook"`
	Twitter         string  `db:"twitter" json:"twitter"`
	BusinessEmail   string  `db:"business_email" json:"business_email"`
	BusinessPhone   string  `db:"business_phone" json:"business_phone"`
	BusinessAddress string  `db:"business_address" json:"business_address"`
	// BatasHargaModal: harga modal tertinggi produk yang dijual; 0 tanpa batas.
	BatasHargaModal int64 `db:"batas_harga_modal" json:"batas_harga_modal"`
}

// TableName memakai nama tabel lama.
func (ProfilAplikasi) TableName() string { return "profil_aplikasis" }

// Profil mengambil profil aplikasi pertama. Jika belum ada, nama toko
// bawaan "ARVEMART" dipakai supaya halaman tetap tampil.
func Profil(ctx context.Context) ProfilAplikasi {
	p, err := database.For[ProfilAplikasi](database.Default()).OrderBy("id").First(ctx)
	if err != nil || p.ApplicationName == "" {
		return ProfilAplikasi{ApplicationName: "ARVEMART"}
	}
	return p
}
