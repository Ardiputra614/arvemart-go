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

// DownloadImages mengirim zip salinan semua file di R2 dan folder upload,
// untuk disimpan sebelum gambar lama ditimpa.
func (a *Admin) DownloadImages(c *web.Context) error {
	disk := a.R2()
	// Daftar diambil dulu: selama belum ada yang terkirim, galatnya masih bisa
	// ditampilkan sebagai halaman.
	r2, err := gambar.DaftarR2(disk)
	if err != nil {
		a.log().Warn("[GAMBAR] daftar file R2 gagal", "error", err)
		return web.Abort(http.StatusBadGateway, "Gagal membaca daftar file di R2. Coba lagi sebentar lagi.")
	}
	// Unduhan di HP bisa lebih lama dari batas tulis server.
	_ = http.NewResponseController(c.Response).SetWriteDeadline(time.Time{})
	c.SetHeader("Content-Type", "application/zip")
	c.SetHeader("Content-Disposition", `attachment; filename="arvemart-gambar-`+time.Now().Format("2006-01-02")+`.zip"`)
	c.SetHeader("Cache-Control", "no-store")
	gagal, err := gambar.Salin(c.Response, disk, a.UploadDir, r2)
	if err != nil {
		a.log().Warn("[GAMBAR] unduh salinan gagal", "error", err)
		// Sebagian zip mungkin sudah terkirim: putuskan, supaya tidak dikira utuh.
		panic(http.ErrAbortHandler)
	}
	if len(gagal) > 0 {
		a.log().Warn("[GAMBAR] sebagian file tidak masuk salinan", "jumlah", len(gagal), "pertama", gagal[0])
	}
	return nil
}
