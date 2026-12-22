# ARVEMART (ARVES GO)

ARVEMART dibangun ulang dengan [ARVES GO](https://github.com/Ardiputra614/arves-go): satu aplikasi Go yang merender HTML di server, menggantikan aplikasi Next.js `arvemart-nextjs`. Tujuannya situs lebih cepat dan ringan dengan SEO yang tetap bagus.

- **Database sama:** tabel dan kolom sama dengan `arvemart-nextjs`, jadi database lama (MySQL, MariaDB atau PostgreSQL) langsung terbaca tanpa pindah data. Akun dan password lama tetap bisa dipakai.
- **URL sama:** halaman memakai alamat yang sama (`/login`, `/register`, `/verify?token=`, `/reset-password?token=`, `/profile`, dan seterusnya).
- **SEO:** setiap halaman dirender di server dengan title, description, canonical dan Open Graph; ada `/sitemap.xml` dan `/robots.txt`. Halaman akun diberi `noindex`.

Status: **tahap 1 (fondasi, skema database, akun)**. Lihat [docs/MIGRASI.md](docs/MIGRASI.md) untuk peta fitur dan tahapan.

## Menjalankan

Butuh Go 1.26 atau lebih baru dan CLI `arves`:

```bash
go install github.com/Ardiputra614/arves-go/cmd/arves@main
cp .env.example .env          # isi DB_CONNECTION dan DB_DSN
arves key:generate
arves migrate                 # aman di database lama: hanya membuat yang belum ada
arves serve                   # http://localhost:8080
```

`arves build` membuat satu file binary (tampilan dan CSS ikut di dalamnya, sekitar 16 MB) untuk server.

## Tes

```bash
go test ./...                 # memakai SQLite di memori, tidak menyentuh database di .env
```

CI juga menjalankan migrasi di MySQL 8.4 dan PostgreSQL 16 asli, termasuk skenario database lama yang tabelnya sudah ada.

## Struktur

| Folder | Isi |
|---|---|
| `routes/web.go` | semua URL |
| `app/controllers/` | halaman: beranda, daftar/masuk/verifikasi/reset password, profil |
| `app/models/` | model tabel lama (`users`, `email_verifieds`, `password_resets`, `profil_aplikasis`) |
| `database/migrations/sql/` | skema dasar MySQL dan PostgreSQL, disalin dari `arvemart-nextjs` |
| `resources/views/` | tampilan HTML |
| `resources/css/app.css` | sumber Tailwind CSS (dibangun tanpa Node oleh `arves`) |

## Akun

- Daftar: nama, email, nomor HP, password (minimal 6). Link verifikasi dikirim lewat email dan berlaku 1 jam.
- Masuk hanya setelah email terverifikasi dan akun aktif. Peran `user` atau `superadmin` sama seperti sebelumnya.
- Lupa password: link reset berlaku 1 jam dan hanya sekali pakai.
- Sesi memakai cookie terenkripsi ARVES GO. Cookie login lama (JWT) tidak terbaca, jadi pengguna perlu masuk sekali lagi setelah pindah.

Isi `MAIL_*` di `.env` supaya email benar-benar terkirim. Dengan `MAIL_DRIVER=log`, isi email (termasuk link) tampil di log.
