package controllers

import (
	"context"

	"github.com/Ardiputra614/arves-go/auth"
	"github.com/Ardiputra614/arves-go/seo"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/cachedata"
	"arvemart-go/app/models"
)

// page merender halaman dengan data yang dipakai layout di semua halaman:
// pengguna yang login (atau nil), profil toko dan tag SEO.
func page(c *web.Context, name string, meta seo.Meta, data web.Map) error {
	if data == nil {
		data = web.Map{}
	}
	profil := profilTampil(c.Context())
	if meta.Title == "" {
		meta.Title = profil.ApplicationName
	} else if meta.Title != profil.ApplicationName {
		meta.Title += " - " + profil.ApplicationName
	}
	data["SEO"] = meta
	data["Title"] = meta.Title
	data["Profil"] = profil
	user := currentUser(c)
	data["User"] = user
	data["Initials"] = ""
	if user != nil {
		data["Initials"] = initials(user.Name)
	}
	data["Shell"] = shellFor(c, profil)
	return c.View(name, data)
}

// profilTampil adalah profil toko untuk tampilan (dari cache, lihat
// app/cachedata). Saldo dan biaya checkout tetap dibaca langsung dengan
// models.Profil.
func profilTampil(ctx context.Context) models.ProfilAplikasi {
	p, _ := cachedata.Remember(ctx, "profil", func() (models.ProfilAplikasi, error) { return models.Profil(ctx), nil })
	return p
}

// currentUser mengambil pengguna yang login, atau nil untuk tamu.
func currentUser(c *web.Context) *models.User {
	id := auth.ID(c)
	if id == 0 {
		return nil
	}
	u, err := models.Users().Find(c.Context(), id)
	if err != nil {
		return nil
	}
	return &u
}
