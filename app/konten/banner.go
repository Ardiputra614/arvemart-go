package konten

import (
	"context"

	"github.com/Ardiputra614/arves-go/database"

	"arvemart-go/app/models"
)

// BannerAktif membaca banner aktif untuk beranda dan GET /api/banners,
// urut kolom order lalu id terbaru (sama dengan Next). Banner yang sudah
// dihapus (soft delete) tidak ikut, berbeda dengan Next yang ikut mengirimnya.
func BannerAktif(ctx context.Context, db *database.DB) ([]models.Banner, error) {
	rows, err := database.For[models.Banner](db).Where("is_active", true).OrderBy("order").OrderBy("-id").Get(ctx)
	if rows == nil {
		rows = []models.Banner{}
	}
	return rows, err
}
