package admin

import (
	"net/http"
	"time"

	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/cachedata"
	"arvemart-go/app/services/gambar"
)

// shrinkImages memperkecil gambar yang sudah terlanjur diupload, di belakang layar.
func (a *Admin) shrinkImages(*web.Context, *Input) (Out, error) {
	if !gambar.Ringankan(a.App.DB, a.R2(), a.UploadDir, cachedata.Bust) {
		return Out{Message: "Gambar sedang diperkecil, tunggu sampai selesai"}, nil
	}
	return Out{Message: "Mulai memperkecil gambar. Muat ulang halaman ini untuk melihat kemajuannya."}, nil
}

// DownloadImages mengirim zip salinan gambar, untuk disimpan sebelum gambar
// lama ditimpa.
func (a *Admin) DownloadImages(c *web.Context) error {
	// Unduhan di HP bisa lebih lama dari batas tulis server.
	_ = http.NewResponseController(c.Response).SetWriteDeadline(time.Time{})
	c.SetHeader("Content-Type", "application/zip")
	c.SetHeader("Content-Disposition", `attachment; filename="arvemart-gambar-`+time.Now().Format("2006-01-02")+`.zip"`)
	c.SetHeader("Cache-Control", "no-store")
	if err := gambar.Salin(c.Context(), a.App.DB, a.R2(), a.UploadDir, c.Response); err != nil {
		a.log().Warn("[GAMBAR] unduh salinan gagal", "error", err)
		// Sebagian zip mungkin sudah terkirim: putuskan, supaya tidak dikira utuh.
		panic(http.ErrAbortHandler)
	}
	return nil
}
