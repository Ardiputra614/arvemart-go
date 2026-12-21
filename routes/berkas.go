package routes

import (
	"bytes"
	"io/fs"
	"net/http"
	"time"

	"github.com/Ardiputra614/arves-go/foundation"
	"github.com/Ardiputra614/arves-go/web"
)

// RootFiles menyajikan berkas yang harus ada di akar domain, sama dengan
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
}
