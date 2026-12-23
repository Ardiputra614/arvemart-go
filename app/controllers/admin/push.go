package admin

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
	"arvemart-go/app/services/push"
)

// Notifikasi HP: admin mengunggah berkas Firebase di /admin/notifikasi-hp,
// aplikasi mendaftarkan HP lewat /api/app/push.

func (a *Admin) push() *push.Service { return push.New(a.App) }

// PushPage menampilkan status Firebase dan form unggah. Kredensial tidak
// pernah ditampilkan kembali.
func (a *Admin) PushPage(c *web.Context) error {
	s := a.push()
	st, on, err := s.Settings(c.Context())
	if err != nil {
		return err
	}
	data := web.Map{"On": on, "SaldoMin": int64(100000), "Package": push.PackageName}
	if on {
		data["Project"], data["SaldoMin"], data["Since"] = st.ProjectID, st.SaldoMin, tanggal(st.EnabledAt)
		n, err := s.Count(c.Context())
		if err != nil {
			return err
		}
		data["Devices"] = n
	}
	return a.render(c, "admin/notifikasi-hp", "Notifikasi HP", data)
}

func (a *Admin) pushBack(c *web.Context, kind, msg string) error {
	c.Session().Flash(kind, msg)
	return c.Redirect("/admin/notifikasi-hp")
}

// SavePush menyimpan berkas Firebase dan batas saldo menipis. Password
// diminta lagi karena berkas ini menentukan ke mana data pesanan dikirim.
func (a *Admin) SavePush(c *web.Context) error {
	in, u := read(c), me(c)
	if msg := a.wrongPassword(c, u.Password, in.Raw("password")); msg != "" {
		return a.pushBack(c, "error", msg)
	}
	min := int64(in.Num("saldo_min"))
	if min < 0 {
		min = 0
	}
	ctx, s := c.Context(), a.push()
	google, err1 := formFile(in, "google_services")
	account, err2 := formFile(in, "service_account")
	if err1 != nil || err2 != nil {
		return a.pushBack(c, "error", "Berkas tidak bisa dibaca (maksimal 64 KB)")
	}
	if google == nil && account == nil {
		st, on, err := s.Settings(ctx)
		if err != nil {
			return err
		}
		if !on {
			return a.pushBack(c, "error", "Unggah kedua berkas Firebase dulu")
		}
		if err := s.SetSaldoMin(ctx, st, min); err != nil {
			return err
		}
		a.audit(c, "push.saldo_min", "push", st.ID, nil, nil, web.Map{"saldo_min": min})
		return a.pushBack(c, "status", "Batas saldo disimpan")
	}
	if google == nil || account == nil {
		return a.pushBack(c, "error", "Unggah kedua berkas sekaligus: google-services.json dan service account")
	}
	st, err := s.Save(ctx, google, account, min, a.saldoVIP(ctx))
	if err != nil {
		return a.pushBack(c, "error", err.Error())
	}
	a.audit(c, "push.firebase", "push", st.ID, nil, nil, web.Map{"project_id": st.ProjectID})
	return a.pushBack(c, "status", "Firebase tersambung: "+st.ProjectID+". Buka aplikasi di HP lalu nyalakan notifikasi.")
}

// TestPush mengirim notifikasi percobaan.
func (a *Admin) TestPush(c *web.Context) error {
	s := a.push()
	st, on, err := s.Settings(c.Context())
	if err != nil || !on {
		return a.pushBack(c, "error", "Firebase belum diunggah")
	}
	n, err := s.Test(c.Context(), st)
	if err != nil {
		a.log().Warn("[ADMIN] tes notifikasi gagal", "error", err)
		return a.pushBack(c, "error", "Sebagian notifikasi gagal dikirim, cek log server")
	}
	if n == 0 {
		return a.pushBack(c, "error", "Belum ada HP yang menyalakan notifikasi")
	}
	return a.pushBack(c, "status", fmt.Sprintf("Terkirim ke %d HP", n))
}

// DeletePush menghapus berkas Firebase dan daftar HP.
func (a *Admin) DeletePush(c *web.Context) error {
	in, u := read(c), me(c)
	if msg := a.wrongPassword(c, u.Password, in.Raw("password")); msg != "" {
		return a.pushBack(c, "error", msg)
	}
	if err := a.push().Delete(c.Context()); err != nil {
		return err
	}
	a.audit(c, "push.delete", "push", 0, nil, nil, nil)
	return a.pushBack(c, "status", "Berkas Firebase dihapus")
}

// formFile membaca berkas unggahan; nil bila tidak diisi.
func formFile(in *Input, field string) ([]byte, error) {
	h := in.Files[field]
	if h == nil || h.Size == 0 {
		return nil, nil
	}
	if h.Size > 64<<10 {
		return nil, fmt.Errorf("berkas terlalu besar")
	}
	f, err := h.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, 64<<10))
}

func (a *Admin) saldoVIP(ctx context.Context) float64 {
	if p, ok, err := a.firstProfil(ctx); err == nil && ok {
		return p.SaldoVip
	}
	return models.Profil(ctx).SaldoVip
}

// ---- API aplikasi ----

// AppPush: GET /api/app/push: konfigurasi Firebase untuk aplikasi dan
// pilihan notifikasi HP ini.
func (a *Admin) AppPush(c *web.Context) error {
	s := a.push()
	st, on, err := s.Settings(c.Context())
	if err != nil {
		return a.jsonErr(c, err)
	}
	if !on {
		return c.JSON(http.StatusOK, web.Map{"data": web.Map{"aktif": false}})
	}
	out := web.Map{"aktif": true, "konfigurasi": st.Android(), "channel": push.AndroidChannel, "perangkat": nil}
	if id, ok := auth.ViaToken(c); ok {
		d, found, err := s.Device(c.Context(), id)
		if err != nil {
			return a.jsonErr(c, err)
		}
		if found {
			out["perangkat"] = web.Map{"pesanan": d.Pesanan, "gagal": d.Gagal, "saldo": d.Saldo}
		}
	}
	return c.JSON(http.StatusOK, web.Map{"data": out})
}

// AppPushRegister: POST /api/app/push {token, pesanan, gagal, saldo}.
func (a *Admin) AppPushRegister(c *web.Context) error {
	id, ok := auth.ViaToken(c)
	if !ok {
		return a.appError(c, http.StatusUnauthorized, "Unauthorized")
	}
	s := a.push()
	if _, on, err := s.Settings(c.Context()); err != nil {
		return a.jsonErr(c, err)
	} else if !on {
		return a.appError(c, http.StatusConflict, "Firebase belum diunggah di web admin")
	}
	in := read(c)
	d := push.Device{UserID: me(c).ID, APITokenID: id, FCMToken: strings.TrimSpace(in.Str("token")),
		Pesanan: in.Truthy("pesanan", true), Gagal: in.Truthy("gagal", true), Saldo: in.Truthy("saldo", true)}
	if err := s.Register(c.Context(), d); err != nil {
		return a.appError(c, http.StatusBadRequest, err.Error())
	}
	return c.JSON(http.StatusOK, web.Map{"message": "Notifikasi HP disimpan"})
}

// AppPushForget: POST /api/app/push/hapus: matikan notifikasi HP ini.
func (a *Admin) AppPushForget(c *web.Context) error {
	if id, ok := auth.ViaToken(c); ok {
		if err := a.push().Forget(c.Context(), id); err != nil {
			return a.jsonErr(c, err)
		}
	}
	return c.JSON(http.StatusOK, web.Map{"message": "Notifikasi HP dimatikan"})
}
