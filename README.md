# ARVEMART (ARVES GO)

ARVEMART dibangun ulang dengan [ARVES GO](https://github.com/Ardiputra614/arves-go): satu aplikasi Go yang merender HTML di server, menggantikan aplikasi Next.js `arvemart-nextjs`. Tujuannya situs lebih cepat dan ringan dengan SEO yang tetap bagus.

- **Database sama:** tabel dan kolom sama dengan `arvemart-nextjs`, jadi database lama (MySQL, MariaDB atau PostgreSQL) langsung terbaca tanpa pindah data. Akun dan password lama tetap bisa dipakai.
- **URL sama:** halaman memakai alamat yang sama (`/login`, `/register`, `/verify?token=`, `/reset-password?token=`, `/profile`, dan seterusnya).
- **SEO:** setiap halaman dirender di server dengan title, description, canonical dan Open Graph; ada `/sitemap.xml` dan `/robots.txt`. Halaman akun diberi `noindex`.

Status: **tahap 2 (toko pembeli: katalog, checkout iPaymu, VIP Reseller, riwayat, webhook, job latar belakang)**. Lihat [docs/MIGRASI.md](docs/MIGRASI.md) untuk peta fitur dan tahapan.

## Menjalankan

Butuh Go 1.26 atau lebih baru dan CLI `arves`:

```bash
go install github.com/Ardiputra614/arves-go/cmd/arves@main
cp .env.example .env          # isi DB_CONNECTION dan DB_DSN
arves key:generate
arves migrate                 # aman di database lama: hanya membuat yang belum ada
arves serve                   # http://localhost:8080
```

`arves build` membuat satu file binary (tampilan dan CSS ikut di dalamnya, sekitar 19 MB) untuk server.

## Tes

```bash
go test ./...                 # memakai SQLite di memori, tidak menyentuh database di .env
```

CI juga menjalankan migrasi di MySQL 8.4 dan PostgreSQL 16 asli, termasuk skenario database lama yang tabelnya sudah ada.

## Struktur

| Folder | Isi |
|---|---|
| `routes/web.go` | URL akun dan beranda |
| `routes/toko.go` | URL toko: halaman layanan, riwayat, cek transaksi, API publik `/api/...`, webhook, `/realtime`; `routes.Handler` meneruskan webhook tanpa sesi/CSRF |
| `app/controllers/` | halaman: beranda, daftar/masuk/verifikasi/reset password, profil, toko (`toko_*.go`, `webhook.go`) |
| `app/services/toko/` | logika toko yang juga dipakai admin: checkout, voucher, margin, sync produk, sync saldo, proses topup dan retry, realtime |
| `app/services/ipaymu/`, `vip/`, `wa/` | klien iPaymu, VIP Reseller, wa-gateway dan Telegram |
| `public/js/toko.js` | JavaScript kecil tanpa framework (pencarian, form pesanan, status realtime, salin, hitung mundur) |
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

## Toko

- **Halaman:** beranda (banner, populer, kategori, pencarian `?q=`), `/{slug}` (pilih produk, isi nomor tujuan satu/dua input, jumlah Sosmed, cek nama PLN, metode bayar dengan biaya, voucher), `/{slug}/pascabayar`, `/cek-transaksi`, `/history` (login), `/history/{orderid}` (detail, QR/VA/kode bayar, status realtime, perbaiki nomor tujuan, invoice cetak). Halaman layanan masuk sitemap dan punya data terstruktur Product.
- **Harga dihitung di server** dari produk, metode bayar, biaya layanan dan voucher; harga yang dikirim browser diabaikan.
- **Pembayaran:** iPaymu (VA, QRIS, minimarket, e-wallet lewat redirect). Callback `POST /api/webhook/ipaymu` dicek tanda tangannya (jika ada) lalu statusnya selalu ditanyakan ulang ke iPaymu.
- **Pengiriman:** setelah lunas, job `toko:topup` memotong `saldo_vip`, memesan ke VIP Reseller dan menunggu `POST /api/webhook/vipreseller`. Gagal dicoba ulang (60 detik sampai 15 menit, maksimal 5 kali), lalu saldo dikembalikan sekali dan admin diberi tahu lewat WA/Telegram.
- **Jadwal** (berjalan di proses web, atau terpisah dengan `SCHEDULE_IN_WEB=false` + `arves schedule:work`): retry tiap menit, kedaluwarsa pembayaran tiap menit, cek status VIP tiap 5 menit, sync produk tiap 10 menit. Kunci jadwal di tabel `schedule_locks` membuat tiap jadwal hanya jalan di satu server.
- **WhatsApp:** lewat wa-gateway (`WA_GATEWAY_URL`, `WA_GATEWAY_KEY`), isi pesan sama dengan aplikasi lama. Jika env kosong, pesan dilewati dan dicatat di log.
- **Waktu toko WIB:** database menyimpan UTC; jam cut off, waktu kedaluwarsa iPaymu dan tampilan memakai Asia/Jakarta.

Env baru ada di `.env.example` (bagian iPaymu, VIP Reseller, wa-gateway, Telegram, antrean dan jadwal).
