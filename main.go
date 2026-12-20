// ARVEMART versi ARVES GO: toko top up game, pulsa dan tagihan.
package main

import (
	"embed"
	"io/fs"

	"github.com/Ardiputra614/arves-go/config"
	"github.com/Ardiputra614/arves-go/errs"
	"github.com/Ardiputra614/arves-go/foundation"
	_ "github.com/go-sql-driver/mysql" // DB_CONNECTION=mysql atau mariadb
	_ "github.com/jackc/pgx/v5/stdlib" // DB_CONNECTION=postgres

	"arvemart-go/app/console"
	"arvemart-go/app/providers"
	_ "arvemart-go/database/migrations"
	_ "arvemart-go/database/seeders"
	"arvemart-go/routes"
)

//go:embed resources/views
var views embed.FS

//go:embed public
var public embed.FS

func main() {
	app, err := newApp()
	if err != nil {
		errs.Exit(err)
	}
	errs.Exit(app.Start())
}

// newApp merakit aplikasi; dipakai juga oleh tes.
func newApp() (*foundation.App, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	viewFS, _ := fs.Sub(views, "resources/views")
	publicFS, _ := fs.Sub(public, "public")
	app, err := foundation.New(cfg, foundation.Options{Views: viewFS, Public: publicFS})
	if err != nil {
		return nil, err
	}
	routes.Web(app)
	providers.Register(app)
	console.Register(app)
	return app, nil
}
