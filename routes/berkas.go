package routes

import (
	"bytes"
	"context"
	"io/fs"
	"net/http"
	"time"

	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/web"
)

// RootFiles menyajikan /readyz dan berkas di akar domain, sama dengan
// Next: /favicon.ico (app/favicon.ico) dan /ads.txt (public/ads.txt,
// verifikasi penerbit iklan). Berkasnya ada di public/.
func RootFiles(app *foundation.App, public fs.FS) {
	for _, name := range []string{"favicon.ico", "ads.txt"} {
		app.Router.Get("/"+name, func(c *web.Context) error {
			b, err := fs.ReadFile(public, name)
			if err != nil {
				return web.Abort(http.StatusNotFound, "Not Found")
			}
			c.SetHeader("Cache-Control", "public, max-age=86400")
			http.ServeContent(c.Response, c.Request, name, time.Time{}, bytes.NewReader(b))
			return nil
		}).Name("root." + name)
	}
	// /readyz untuk health check reverse proxy atau pemantau: 200 bila
	// database bisa dihubungi, 503 bila tidak. /healthz (bawaan ARVES)
	// hanya menandakan proses hidup.
	app.Router.Get("/readyz", func(c *web.Context) error {
		c.SetHeader("Cache-Control", "no-store")
		if app.DB == nil {
			return c.JSON(http.StatusServiceUnavailable, web.Map{"status": "error", "database": "tidak diatur"})
		}
		ctx, cancel := context.WithTimeout(c.Context(), 2*time.Second)
		defer cancel()
		if err := app.DB.SQL().PingContext(ctx); err != nil {
			app.Logger.Error("readyz: database tidak bisa dihubungi", "error", err)
			return c.JSON(http.StatusServiceUnavailable, web.Map{"status": "error", "database": "down"})
		}
		return c.JSON(http.StatusOK, web.Map{"status": "ok", "database": "ok"})
	}).Name("readyz")
}
