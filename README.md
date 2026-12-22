# ARVEMART (ARVES GO)

ARVEMART dibangun ulang dengan [ARVES GO](https://github.com/Ardiputra614/arves-go): satu aplikasi Go yang merender HTML di server, menggantikan aplikasi Next.js `arvemart-nextjs`. Tujuannya situs lebih cepat dan ringan dengan SEO yang tetap bagus.

- **Database sama:** tabel dan kolom sama dengan `arvemart-nextjs`, jadi database lama (MySQL, MariaDB atau PostgreSQL) langsung terbaca tanpa pindah data. Akun dan password lama tetap bisa dipakai.
- **URL sama:** halaman memakai alamat yang sama (`/login`, `/register`, `/verify?token=`, `/reset-password?token=`, `/profile`, dan seterusnya).
- **SEO:** setiap halaman dirender di server dengan title, description, canonical dan Open Graph; ada `/sitemap.xml` dan `/robots.txt`. Halaman akun diberi `noindex`.

Status: **tahap 3 (admin: dasbor, produk, margin, layanan, kategori, provider, metode bayar, pengguna, transaksi, monitor, top up cash, voucher, banner, FAQ, profil aplikasi, WhatsApp, blog)**. Lihat [docs/MIGRASI.md](docs/MIGRASI.md) untuk peta fitur dan tahapan.

## Menjalankan

Butuh Go 1.26 atau lebih baru dan CLI `arves`:

```bash
go install github.com/Ardiputra614/arves-go/cmd/arves@main
cp .env.example .env          # isi DB_CONNECTION dan DB_DSN
arves key:generate
arves migrate                 # aman di database lama: hanya membuat yang belum ada
arves serve                   # http://localhost:8080
```

`arves build` membuat satu file binary (tampilan dan CSS ikut di dalamnya, sekitar 21 MB) untuk server.

## Tes

```bash
go test ./...                 # memakai SQLite di memori, tidak menyentuh database di .env
```

Tes yang sama bisa dijalankan di database asli yang **kosong dan khusus tes** (semua tabel dihapus dan dibuat ulang per tes):

```bash
TEST_DB_CONNECTION=postgres TEST_DB_DSN="postgres://user:pass@localhost:5432/arvemart_test?sslmode=disable" go test -p 1 .
TEST_DB_CONNECTION=mysql TEST_DB_DSN="user:pass@tcp(127.0.0.1:3306)/arvemart_test?parseTime=true" go test -p 1 .
```

CI menjalankan migrasi dan semua tes di MySQL 8.4 dan PostgreSQL 16 asli, termasuk skenario database lama yang tabelnya sudah ada.

## Struktur

| Folder | Isi |
|---|---|
| `routes/web.go` | URL akun dan beranda |
| `routes/admin.go` | URL admin: halaman `/admin/...`, API `/api/admin/...` (hanya superadmin) dan `/uploads/...` |
| `app/controllers/admin/` | admin: satu logika per aksi dipakai form HTML dan API JSON, upload gambar, audit log |
| `app/htmlaman/` | pembersih HTML (allowlist) untuk artikel dan kebijakan yang ditulis admin |
| `app/services/cloudinary/` | klien upload/hapus Cloudinary (signed upload, tanpa SDK) |
| `public/js/admin.js` | JavaScript admin: konfirmasi hapus, filter otomatis, editor artikel |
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

## Admin

Masuk dengan akun `superadmin` lalu buka `/admin` (pengguna lain dan tamu ditolak: halaman dialihkan, API menjawab 401/403). Semua halaman admin `noindex` dan tidak di-cache.

- **Menu** sama dengan Next: Dashboard (statistik, transaksi terbaru, laporan CSV per tanggal), Profil Aplikasi (logo, kebijakan, saldo VIP), Produk (filter, edit, prioritas, sync dari VIP), Margin (aturan per provider dan kategori, impor, hitung ulang harga), Layanan, Kategori, Provider, Metode Pembayaran, Pengguna, Transaksi (filter, detail, ganti nomor tujuan), Monitor (job tertunda, retry, force retry), Top Up (transaksi cash admin), Voucher, Banner, FAQ, WhatsApp, Blog (artikel, kategori, komentar, story dan halamannya), Edit Profil.
- **API JSON** di `/api/admin/...` memakai path, method dan bentuk JSON yang sama dengan `arvemart-nextjs`. Dari browser yang sudah login, kirim header `X-CSRF-Token`.
- **Sync produk dan hitung ulang margin** memanggil logika toko yang sama dengan jadwal (`app/services/toko`).
- **Upload gambar** (JPG, PNG, WebP, GIF, maksimal 5 MB; SVG ditolak) ke Cloudinary bila `CLOUDINARY_*` diisi, gambar lama dihapus lewat `public_id`. Tanpa Cloudinary, gambar disimpan di `UPLOAD_DIR` (bawaan `storage/uploads`) dan dilayani di `/uploads/...`; di Docker pakai Cloudinary atau pasang volume yang bisa ditulis di `/app/storage`.
- **Audit log:** aksi penting (pengguna, sync produk, margin, profil aplikasi, force retry, top up cash, dll.) dicatat di tabel `audit_logs` beserta IP dan user agent.
- **Artikel dan kebijakan:** HTML disimpan apa adanya, ditampilkan setelah dibersihkan (`app/htmlaman`: tanpa script, iframe, event handler atau link `javascript:`).
- **WhatsApp:** memakai wa-gateway (`WA_GATEWAY_URL`, `WA_GATEWAY_KEY`): status, QR, kode pairing, logout, kirim pesan tes dan daftar pesan terakhir. Satu gateway = satu nomor.

Env baru tahap 3 (opsional): `CLOUDINARY_CLOUD_NAME`, `CLOUDINARY_API_KEY`, `CLOUDINARY_API_SECRET` (nama sama dengan Next) dan `UPLOAD_DIR`.
