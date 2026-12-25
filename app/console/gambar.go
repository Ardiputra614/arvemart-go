package console

import (
	"context"
	"os"
	"slices"

	"github.com/Ardiputra614/arves-go/foundation"

	"arvemart-go/app/services/gambar"
)

// pindahR2 menyalin gambar lama ke Cloudflare R2. Tanpa --yes hanya menghitung:
//
//	go run . gambar:r2
//	go run . gambar:r2 --yes
func pindahR2(a *foundation.App, args []string) error {
	return gambar.Pindah(context.Background(), a.DB, gambar.R2(), gambar.UploadDir(), slices.Contains(args, "--yes"), os.Stdout)
}
