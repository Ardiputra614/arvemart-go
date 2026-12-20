package admin

import (
	"context"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"
)

// Save menjalankan op dari form halaman. Berhasil: pesan sukses lalu ke
// next. Gagal: form tampil lagi dengan isian dan pesan kesalahannya.
func (a *Admin) Save(op Op, form func(c *web.Context) (Form, error), next func(c *web.Context, out Out) string) web.Handler {
	return func(c *web.Context) error {
		in := read(c)
		out, err := op(c, in)
		if err != nil {
			f, ferr := form(c)
			if ferr != nil {
				return ferr
			}
			return a.showForm(c, f, in, err)
		}
		c.Session().Flash("status", out.Message)
		return c.Redirect(next(c, out))
	}
}

// List menjawab GET daftar dengan {message: "Berhasil", data}.
func list[T any](rows []T, err error) (Out, error) {
	if err != nil {
		return Out{}, err
	}
	if rows == nil {
		rows = []T{}
	}
	return Out{Message: "Berhasil", Data: rows}, nil
}

// find memuat satu baris atau Err 404 dengan pesan msg.
func find[T any](ctx context.Context, q *database.Query[T], id int64, msg string) (T, error) {
	var zero T
	if id <= 0 {
		return zero, notFound(msg)
	}
	row, err := q.Where("id", id).First(ctx)
	if database.IsNotFound(err) {
		return zero, notFound(msg)
	}
	return row, err
}

// get menjalankan op tanpa input untuk handler GET JSON.
func (a *Admin) get(op func(c *web.Context) (Out, error)) web.Handler {
	return a.JSON(func(c *web.Context, _ *Input) (Out, error) { return op(c) })
}
