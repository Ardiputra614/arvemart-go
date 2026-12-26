package admin

import (
	"strconv"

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

func (a *Admin) restoreImages(c *web.Context, _ *Input) (Out, error) {
	n, err := gambar.Kembalikan(c.Context(), a.App.DB)
	if err != nil {
		return Out{}, fail(400, "Gagal mengembalikan gambar: "+err.Error())
	}
	cachedata.Bust()
	return Out{Message: strconv.Itoa(n) + " gambar kembali memakai file asli"}, nil
}
