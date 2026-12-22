package admin

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Ardiputra614/arves-go/packages/wagateway"
	"github.com/Ardiputra614/arves-go/web"
)

// Halaman WhatsApp. Next menjalankan WA engine Node sendiri (banyak
// perangkat); di sini notifikasi lewat wa-gateway milik toko
// (WA_GATEWAY_URL, WA_GATEWAY_KEY) yang menautkan satu nomor. Halaman ini
// memakai API gateway: status, QR, pairing code, logout, kirim tes dan
// daftar pesan terakhir.

func (a *Admin) WhatsAppPage(c *web.Context) error {
	client := a.WA()
	data := web.Map{"Configured": client.Configured(), "Error": "", "Status": wagateway.Status{}, "Messages": []wagateway.Message{},
		"State": "", "StateTone": "gray", "Filter": c.Query("status"),
		"Statuses": []string{"queued", "sending", "sent", "delivered", "read", "failed", "cancelled"}}
	if client.Configured() {
		st, err := client.Status(c.Context())
		if err != nil {
			data["Error"] = "Tidak bisa menghubungi wa-gateway: " + err.Error()
		} else {
			data["Status"] = st
			data["State"], data["StateTone"] = stateText(st.WhatsApp.State)
			msgs, err := client.Messages(c.Context(), c.Query("status"), 20)
			if err == nil && msgs != nil {
				data["Messages"] = msgs
			}
		}
	}
	return a.render(c, "admin/whatsapp", "WhatsApp", data)
}

func stateText(s string) (string, string) {
	switch s {
	case "open":
		return "Terhubung", "green"
	case "qr":
		return "Menunggu scan QR", "amber"
	case "pairing":
		return "Menunggu pairing code", "amber"
	case "closed":
		return "Menyambung ulang", "amber"
	case "logged_out":
		return "Keluar (perlu ditautkan)", "red"
	case "replaced":
		return "Sesi dipakai proses lain", "red"
	case "starting":
		return "Memulai", "blue"
	}
	return s, "gray"
}

// WhatsAppQR meneruskan QR penautan (PNG) dari wa-gateway.
func (a *Admin) WhatsAppQR(c *web.Context) error {
	png, err := a.WA().QR(c.Context())
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, wagateway.ErrNoQR) {
			status = http.StatusNotFound
		}
		return web.Abort(status, err.Error())
	}
	c.SetHeader("Content-Type", "image/png")
	c.SetHeader("Cache-Control", "no-store")
	c.Response.WriteHeader(http.StatusOK)
	_, err = c.Response.Write(png)
	return err
}

func (a *Admin) waPairing(c *web.Context, in *Input) (Out, error) {
	phone := wagateway.Phone(in.Str("phone"))
	if len(phone) < 9 || len(phone) > 16 {
		return Out{}, fail(http.StatusBadRequest, "Nomor WhatsApp tidak valid")
	}
	code, err := a.WA().PairingCode(c.Context(), phone)
	if err != nil {
		return Out{}, fail(http.StatusBadGateway, err.Error())
	}
	return Out{Message: "Pairing code: " + code + " (masukkan di WhatsApp > Perangkat tertaut > Tautkan dengan nomor telepon)"}, nil
}

func (a *Admin) waLogout(c *web.Context, _ *Input) (Out, error) {
	if err := a.WA().Logout(c.Context()); err != nil {
		return Out{}, fail(http.StatusBadGateway, err.Error())
	}
	a.audit(c, AuditSettingsUpdated, "whatsapp", "logout", nil, nil, nil)
	return Out{Message: "Nomor diputus. Scan QR baru untuk menautkan lagi."}, nil
}

func (a *Admin) waSend(c *web.Context, in *Input) (Out, error) {
	to, text := in.Str("to"), strings.TrimSpace(in.Raw("text"))
	if wagateway.Phone(to) == "" {
		return Out{}, fail(http.StatusBadRequest, "Nomor tujuan wajib diisi")
	}
	if text == "" {
		text = "Tes pesan dari admin " + me(c).Name
	}
	if len(text) > 4096 {
		return Out{}, fail(http.StatusBadRequest, "Pesan maksimal 4096 karakter")
	}
	m, err := a.WA().Client.Send(c.Context(), to, text, "")
	if err != nil {
		return Out{}, fail(http.StatusBadGateway, err.Error())
	}
	return Out{Message: "Pesan masuk antrean wa-gateway (status: " + m.Status + ")"}, nil
}
