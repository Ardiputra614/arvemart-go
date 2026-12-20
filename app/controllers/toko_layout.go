package controllers

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Ardiputra614/arves-go/cache"
	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
)

// Shell adalah data header, footer dan tombol kontak di layout
// (components/home/header.jsx, Footer.jsx, ChatCustomer.jsx).
type Shell struct {
	Path     string
	Year     int
	WA       string // nomor WhatsApp toko, hanya angka
	Methods  []models.PaymentMethod
	Contacts []Contact
	Socials  []Contact
	Phone    string
	Email    string
	Address  string
}

// Contact adalah satu tautan kontak.
type Contact struct {
	Name, Desc, Link, Icon, Class string
}

var nonDigit = regexp.MustCompile(`[^0-9]`)
var urlPrefix = regexp.MustCompile(`^https?://(www\.)?`)

// methodsCache menyimpan metode bayar aktif sebentar supaya footer tidak
// membaca database di setiap halaman.
var methodsCache = cache.NewMemory()

func footerMethods(ctx context.Context) []models.PaymentMethod {
	key := fmt.Sprintf("payment_methods:%p", database.Default())
	rows, err := cache.Remember(ctx, methodsCache, key, 30*time.Second, func() ([]models.PaymentMethod, error) {
		return ActivePaymentMethods(ctx)
	})
	if err != nil {
		return nil
	}
	return rows
}

// shellFor menyusun data layout dari profil aplikasi.
func shellFor(c *web.Context, p models.ProfilAplikasi) Shell {
	s := Shell{Path: c.Request.URL.Path, Year: time.Now().Year(), Methods: footerMethods(c.Context())}
	s.Phone = orText(p.BusinessPhone, "+62 878-6470-5664")
	s.Email = orText(p.BusinessEmail, "arfenaz@gmail.com")
	s.Address = orText(p.BusinessAddress, "Purbalingga, Central Java")
	if wa := nonDigit.ReplaceAllString(p.NoWa, ""); wa != "" {
		s.WA = wa
		s.Contacts = append(s.Contacts, Contact{Name: "Customer Service WhatsApp", Desc: "Respon cepat 24 jam", Link: "https://wa.me/" + wa})
	}
	for _, x := range []struct{ name, url, icon, class string }{
		{"Instagram", p.Instagram, "instagram", "bg-pink-600"},
		{"Facebook", p.Facebook, "facebook", "bg-blue-600"},
		{"Twitter", p.Twitter, "twitter", "bg-sky-500"},
	} {
		u := strings.TrimSpace(x.url)
		if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
			continue
		}
		s.Contacts = append(s.Contacts, Contact{Name: x.name, Desc: urlPrefix.ReplaceAllString(u, ""), Link: u})
	}
	// Urutan ikon sosial di footer sama dengan Next: Facebook, Instagram, Twitter.
	for _, x := range []struct{ name, url, icon, class string }{
		{"Facebook", p.Facebook, "facebook", "bg-blue-600"},
		{"Instagram", p.Instagram, "instagram", "bg-pink-600"},
		{"Twitter", p.Twitter, "twitter", "bg-sky-500"},
	} {
		u := strings.TrimSpace(x.url)
		if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
			s.Socials = append(s.Socials, Contact{Name: x.name, Link: u, Icon: x.icon, Class: x.class})
		}
	}
	if p.BusinessEmail != "" {
		s.Contacts = append(s.Contacts, Contact{Name: "Email", Desc: p.BusinessEmail, Link: "mailto:" + p.BusinessEmail})
	}
	return s
}

func orText(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

// initials mengambil huruf depan setiap kata nama (avatar di header).
func initials(name string) string {
	var b strings.Builder
	for _, w := range strings.Fields(name) {
		b.WriteString(strings.ToUpper(string([]rune(w)[0])))
	}
	return b.String()
}
