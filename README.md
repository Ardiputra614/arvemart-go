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

## Blog dan halaman informasi (tahap 4)

| URL | Isi |
|---|---|
| `/blog` | daftar artikel: pencarian (`?search=`), kategori (`?category=slug`), artikel utama di halaman 1, paginasi (`?page=`) |
| `/blog/{slug}` | artikel, rating, komentar |
| `/blog/story` | daftar cerita bersambung |
| `/blog/story/{slug}?halaman=N` | cerita per halaman; setiap halaman punya URL, judul dan komentar sendiri |
| `/faq`, `/contact`, `/privacy-policy`, `/refund-policy`, `/term-condition` | dari tabel `faqs` dan `profil_aplikasis` |

- **Tanpa JavaScript:** rating dan komentar memakai form biasa (dengan token CSRF), navigasi cerita memakai link. Halaman blog memakai layout sendiri (`layouts/blog.html`) seperti `app/blog/layout.jsx` di Next.
- **Isi dari editor aman:** HTML artikel, halaman cerita dan kebijakan disaring (`app/konten/sanitasi.go`): hanya tag teks, link, gambar dan tabel yang lolos; `script`, `iframe`, `on...=`, `style` dan URL `javascript:` dibuang. Perataan teks dan ukuran gambar dari TipTap diubah menjadi kelas CSS (`resources/css/konten.css`).
- **Komentar:** hanya yang disetujui (`is_approved`) yang tampil. Seperti Next, komentar biasa langsung tampil; komentar dengan lebih dari 2 link menunggu moderasi admin. Anti spam: field jebakan (honeypot), isi sama ditolak 1 jam, maksimal 5 kiriman per 10 menit per IP. Email komentator tidak pernah ditampilkan.
- **Rating:** satu IP satu rating per artikel/cerita; rating berikutnya mengganti yang lama. `avg_rating` dan `rating_count` cerita ikut diperbarui.
- **Pembaca:** `blog_views` dan `view_count` bertambah sekali per IP per 24 jam (halaman, `GET /api/blog/articles/{slug}` dan `POST /api/blog/views` memakai aturan yang sama). Crawler tidak dihitung.
- **SEO:** title dari `meta_title` dan description dari `meta_desc` bila ada, canonical, `og:image` sampul, `og:type=article`, JSON-LD `BlogPosting`/`Article` dan `BreadcrumbList`; FAQ dengan JSON-LD `FAQPage`; kontak dengan `Organization`. Hasil pencarian diberi `noindex`. Untuk sitemap: `konten.BlogSitemapURLs(ctx, app.DB, app.Config.URL)` dan `konten.HalamanSitemapURLs(app.Config.URL)`.
- **Gambar:** halaman konten mengizinkan gambar dari `https:` di CSP (sampul dan gambar artikel ada di Cloudinary).
- **Iklan (opsional):** isi `BLOG_ADS_SCRIPT` dengan alamat `invoke.js` Adsterra (`https://<host>/<kode>/invoke.js`) untuk menampilkan slot iklan seperti di Next. Saat diisi, CSP halaman blog dilonggarkan untuk skrip dan iframe `https:`; kosong berarti tanpa iklan dan CSP ketat.

API JSON (path dan bentuk sama dengan Next): `GET /api/blog/categories`, `/api/blog/articles`, `/api/blog/articles/{slug}`, `/api/blog/stories`, `/api/blog/stories/{slug}`, `GET|POST /api/blog/comments`, `GET|POST /api/blog/ratings`, `POST /api/blog/views`, `GET /api/faq`, `/api/banners`, `/api/profil-aplikasi` (tanpa `saldo` dan `saldo_vip`). POST dari browser wajib membawa header `X-CSRF-Token` dari `<meta name="csrf-token">`.

## Laporan untuk ARVE Agent

ARVEMART menyediakan ringkasan bisnis untuk [ARVE Agent](https://github.com/Ardiputra614/arve-agent) dalam dua arah. Isinya hanya angka gabungan: tanpa nama pembeli, nomor HP, email, nomor tujuan atau order id. Tanggal dihitung dalam WIB.

**Arah dorong (disarankan).** Isi di `.env`:

```
ARVE_AGENT_REPORT_URL=https://agent.domainmu/api/v1/reports/ingest
ARVE_AGENT_REPORT_TOKEN=arvr_...      # dari: arve laporan add arvemart "ARVEMART"
```

Jadwal `arve-agent:laporan` (tiap 30 menit, butuh `arves schedule:work`) mengirim laporan `daily_summary` hari kemarin dan lusa sekali sehari, bertanda tangan HMAC (`X-Arve-Signature`). Kiriman ulang aman karena penerima menimpa laporan bertanggal sama. Kirim manual: `go run . arve:laporan --tanggal=2026-12-18`. Alamat wajib `https` (http hanya ke localhost). Kosong = tidak mengirim.

**Arah tarik.** Isi `ARVE_AGENT_READ_TOKEN` dengan token acak panjang, lalu di agent: `ARVEMART_REPORT_URL=https://<domain>/api/agent/v1` dan `ARVEMART_REPORT_TOKEN=<token yang sama>`.

```
GET /api/agent/v1/reports/{laporan}?start=YYYY-MM-DD&end=YYYY-MM-DD
Authorization: Bearer <ARVE_AGENT_READ_TOKEN>
```

| Laporan | Isi |
|---|---|
| `sales` | per tanggal: `orders`, `gross`, `net`, `profit`, plus `total` |
| `transactions` | `orders`, `paid`, `pending`, `cancelled`, `success`, `processing`, `failed`, `avg_order_value` |
| `products` | 100 produk terlaris (`sku`, `name`, `qty`, `orders`, `gross`, `profit`) dan per kategori |
| `revenue` | `gross`, `discount`, `fees`, `net`, `profit`, per metode bayar, dan `previous_period` |
| `status` | jumlah per `payment_status` dan `digiflazz_status`, alasan gagal terbanyak |
| `balance` | saldo provider (`saldo`, `saldo_vip`) dari profil aplikasi |

Bawaan 7 hari terakhir, maksimal 366 hari. Kode: 401 token salah, 404 laporan tidak ada atau `ARVE_AGENT_READ_TOKEN` kosong, 422 tanggal salah. Batas 60 permintaan per menit per IP.

Definisi: **sukses** = `digiflazz_status` success (produk terkirim); **gross** = `gross_amount` transaksi sukses; **net** = gross dikurangi `fee` payment gateway; **profit** = kolom `profit` (atau `selling_price - purchase_price - fee` bila kosong); **failed** = sudah bayar tetapi gagal di provider; **cancelled** = pembayaran kedaluwarsa/gagal.

Tes konten bisa dijalankan di database asli: `KONTEN_TEST_DB=postgres KONTEN_TEST_DSN=postgres://... go test -run 'Blog|Komentar|Rating|View|API|Kebijakan|Sitemap|Laporan' .` (pakai database kosong khusus tes; tabelnya dibuat dan dihapus).
