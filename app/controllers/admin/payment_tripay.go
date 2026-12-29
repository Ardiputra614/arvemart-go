package admin

import (
	"arvemart-go/app/services/aidipay"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/Ardiputra614/arves-go/packages/payment"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/toko"
)

// tripayType memetakan jenis channel Tripay ke tipe metode toko (menentukan
// apakah halaman pesanan menampilkan nomor VA, kode gerai, QR atau tombol).
func tripayType(ch payment.Channel) string {
	switch ch.Kind {
	case payment.QRIS:
		return "qris"
	case payment.VA:
		return "bank_transfer"
	case payment.Store:
		return "cstore"
	}
	return "ewallet"
}

// tripayFee adalah biaya yang ditanggung merchant, ditambahkan toko ke total
// pesanan. Biaya yang diatur "dibebankan ke pembeli" di dashboard Tripay
// ditambahkan Tripay sendiri, jadi tidak ikut supaya tidak dobel.
func tripayFee(ch payment.Channel) (feeType string, nominal, percent float64) {
	nominal, percent = ch.FeeMerchant.Flat, ch.FeeMerchant.Percent
	switch {
	case nominal > 0 && percent > 0:
		return "mixed", nominal, percent
	case percent > 0:
		return "percentage", 0, percent
	}
	return "flat", nominal, 0
}

// syncTripayMethods menyamakan daftar metode bayar dengan channel merchant
// Tripay: biaya dan status aktif diperbarui, channel baru ditambahkan, dan
// metode yang tidak ada di Tripay dinonaktifkan. Nama, tipe, logo dan urutan
// metode lama tidak ditimpa. Kartu internasional (Midtrans) tidak disentuh.
func (a *Admin) syncTripayMethods(c *web.Context, _ *Input) (Out, error) {
	ctx := c.Context()
	if a.Svc.ActiveGateway() != toko.GatewayTripay {
		return Out{}, fail(http.StatusConflict, "Gateway aktif bukan Tripay. Isi PAYMENT_GATEWAY=tripay dan kunci Tripay dulu.")
	}
	channels, err := a.Svc.Tripay().Channels(ctx)
	if errors.Is(err, payment.ErrUnreachable) {
		return Out{}, fail(http.StatusBadGateway, "Tripay tidak bisa dihubungi, coba lagi")
	}
	if err != nil {
		return Out{}, fail(http.StatusBadGateway, err.Error())
	}
	if len(channels) == 0 {
		return Out{}, fail(http.StatusBadGateway, "Tripay tidak mengembalikan channel apa pun; tidak ada yang diubah")
	}
	return a.syncMethods(c, "Tripay", channels, payment.TripayCode)
}

// syncAidiPayMethods sama untuk channel AidiPay.
func (a *Admin) syncAidiPayMethods(c *web.Context, _ *Input) (Out, error) {
	if a.Svc.ActiveGateway() != toko.GatewayAidiPay {
		return Out{}, fail(http.StatusConflict, "Gateway aktif bukan AidiPay. Isi PAYMENT_GATEWAY=aidipay dan kunci AidiPay dulu.")
	}
	channels, err := a.Svc.AidiPay().Channels(c.Context())
	if errors.Is(err, payment.ErrUnreachable) {
		return Out{}, fail(http.StatusBadGateway, "AidiPay tidak bisa dihubungi, coba lagi")
	}
	if err != nil {
		return Out{}, fail(http.StatusBadGateway, err.Error())
	}
	if len(channels) == 0 {
		return Out{}, fail(http.StatusBadGateway, "Belum ada channel aktif di project AidiPay; tidak ada yang diubah")
	}
	return a.syncMethods(c, "AidiPay", channels, aidipay.Code)
}

// syncMethods menerapkan channel gateway ke daftar metode bayar. code
// memberi kode channel untuk kode metode toko.
func (a *Admin) syncMethods(c *web.Context, gateway string, channels []payment.Channel, code func(string) string) (Out, error) {
	ctx := c.Context()
	rows, err := a.methods().OrderBy("sort_order").OrderBy("id").Get(ctx)
	if err != nil {
		return Out{}, err
	}
	order := 0
	for _, m := range rows {
		order = max(order, m.SortOrder)
	}

	var added, updated, disabled int
	var billed, seen []string
	for _, ch := range channels {
		seen = append(seen, ch.Code)
		feeType, nominal, percent := tripayFee(ch)
		if ch.Active && (ch.FeeCustomer.Flat > 0 || ch.FeeCustomer.Percent > 0) {
			billed = append(billed, ch.Code)
		}
		found := false
		for _, m := range rows {
			if m.Type == toko.TypeCardIntl || code(m.Code) != ch.Code {
				continue
			}
			found = true
			vals := map[string]any{"fee_type": feeType, "nominal_fee": nominal, "percentage_fee": percent, "is_active": ch.Active}
			if deref(m.Logo) == "" && ch.Icon != "" {
				vals["logo"] = ch.Icon
			}
			if _, err := a.methods().Where("id", m.ID).Update(ctx, vals); err != nil {
				return Out{}, err
			}
			updated++
		}
		if found || !ch.Active {
			continue
		}
		order++
		m := models.PaymentMethod{Name: ch.Name, Code: ch.Code, Type: tripayType(ch), FeeType: feeType,
			NominalFee: nominal, PercentageFee: percent, IsActive: true, SortOrder: order}
		if ch.Icon != "" {
			m.Logo = &ch.Icon
		}
		if err := a.methods().Create(ctx, &m); err != nil {
			return Out{}, err
		}
		added++
	}
	for _, m := range rows {
		if !m.IsActive || m.Type == toko.TypeCardIntl || m.Type == "cash" || slices.Contains(seen, code(m.Code)) {
			continue
		}
		if _, err := a.methods().Where("id", m.ID).Update(ctx, map[string]any{"is_active": false}); err != nil {
			return Out{}, err
		}
		disabled++
	}

	msg := fmt.Sprintf("Disamakan dengan %s: %d diperbarui, %d baru, %d dinonaktifkan.", gateway, updated, added, disabled)
	if len(billed) > 0 {
		msg += " Biaya " + strings.Join(billed, ", ") + " diatur dibebankan ke pembeli di Tripay, jadi total di toko belum termasuk biaya itu."
	}
	a.audit(c, AuditSettingsUpdated, "payment_method", strings.ToLower(gateway), nil, web.Map{"message": msg}, nil)
	return Out{Message: msg, NoData: true}, nil
}
