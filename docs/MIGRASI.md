# Migrasi dari arvemart-nextjs

Sumber: repo `arvemart-nextjs` (Next.js full-stack: 94 rute API, halaman pembeli dan admin, job latar belakang, server WebSocket, WA engine). Repo lama tidak diubah.

## Keputusan

1. **Database:** tabel sama persis (`lib/schema.ts`, `lib/schema-pg.ts`, `lib/migrate.ts`). MySQL/MariaDB dan PostgreSQL didukung lewat `DB_CONNECTION`.
2. **URL:** halaman, `/api/...` yang masih dipakai pihak luar, dan webhook iPaymu serta VIP Reseller tetap di alamat yang sama.
3. **Bentuk:** satu aplikasi ARVES GO (HTML dari server + htmx) menggantikan Next.js.
4. **Acuan tampilan:** halaman di `arvemart-nextjs`.
5. **WhatsApp:** lewat wa-gateway (wa.arvepos.com), bukan WA engine Node.

## Tahapan

| Tahap | Isi | Status |
|---|---|---|
| 1 | Fondasi, skema database, daftar/masuk/verifikasi/reset password, profil, SEO dasar | selesai |
| 2 | Katalog layanan dan produk, checkout iPaymu, VIP Reseller, voucher, riwayat dan cek transaksi, job latar belakang, status realtime | belum |
| 3 | Admin: dasbor, produk, margin, layanan, kategori, provider, metode bayar, pengguna, transaksi, monitor, WhatsApp | belum |
| 4 | Blog (artikel, story, komentar, rating), banner, FAQ, halaman kebijakan, laporan untuk ARVE Agent | selesai (branch `tahap-4-konten`) |

## Catatan

- **Zona waktu:** ARVES GO menyimpan waktu dalam UTC. `arvemart-nextjs` di MySQL menyimpan waktu WIB (pool `timezone: +07:00`). Baris lama dan baru bisa berbeda 7 jam sampai ini diselesaikan di tahap 2, sebelum transaksi dipindah.
- **Sesi:** cookie JWT lama tidak dipakai; pengguna masuk ulang sekali.
- **Rollback:** `arves migrate:rollback` untuk skema dasar ditolak saat `APP_ENV=production`, supaya data toko tidak terhapus.
- Tabel `email_verifieds` dan `password_resets` tetap menyimpan hash SHA-256 token, jadi link yang dikirim aplikasi lama masih berlaku sampai kedaluwarsa.

## Tahap 4: konten publik

Disamakan dengan Next:

| Next | ARVES GO |
|---|---|
| `app/blog/page.jsx`, `layout.jsx` | `/blog` (`BlogController.Index`, `layouts/blog.html`) |
| `app/blog/[slug]/page.jsx` | `/blog/{slug}` + form `POST /blog/{slug}/komentar` dan `/rating` |
| `app/blog/story/page.jsx` | `/blog/story` |
| `app/blog/story/[slug]/page.jsx` | `/blog/story/{slug}?halaman=N` + form komentar per halaman dan rating |
| `app/(user)/faq`, `contact`, `privacy-policy`, `refund-policy`, `term-condition` | halaman yang sama (`HalamanController`) |
| `app/api/blog/*`, `app/api/faq`, `app/api/banners`, `app/api/profil-aplikasi` | path dan bentuk JSON sama (`KontenAPIController`) |
| (baru) laporan ARVE Agent | `/api/agent/v1/reports/{laporan}` dan jadwal `arve-agent:laporan` (`app/laporan`) |

Perbedaan yang disengaja:

- Halaman dirender di server (Next memuat data dengan `fetch` di browser), jadi isi artikel terbaca mesin pencari. Komentar, rating dan navigasi cerita memakai form dan link biasa tanpa JavaScript.
- HTML dari editor disanitasi sebelum ditampilkan (Next memakai `dangerouslySetInnerHTML` tanpa sanitasi). Atribut `style` diganti kelas CSS karena CSP menolak style inline. `<h1>` di isi menjadi `<h2>`.
- Kebijakan dan FAQ: teks biasa tetap di-escape dan baris barunya dipertahankan seperti Next; bila admin menulis HTML, HTML itu disanitasi lalu ditampilkan (Next menampilkan tag sebagai teks).
- View dihitung sekali per IP per 24 jam dan crawler tidak dihitung (Next menambah `view_count` setiap `GET /api/blog/articles/{slug}` dan mencatat `blog_views` setiap `POST /api/blog/views`).
- Komentar: email komentator tidak dikirim di API (kunci `email` tetap ada, nilainya `null`); target artikel/cerita dan halaman cerita dicek; anti spam (honeypot, isi ganda, banyak link menunggu moderasi, rate limit). Komentar biasa tetap langsung tampil seperti Next.
- Galat API: bentuk `{"success": false, "message"}` sama, tetapi kode status sesuai arti (404 tidak ditemukan, 500 galat server); Next selalu memakai 400.
- `/api/profil-aplikasi` tidak mengirim `saldo` dan `saldo_vip`. `/api/banners` tidak mengirim banner yang sudah dihapus.
- Halaman daftar juga menampilkan kategori bertipe `both` (Next hanya `article`/`story`); API kategori tetap sama dengan Next.
- Halaman cerita 1 menampilkan komentar halaman 1 dan komentar cerita tanpa halaman (Next menampilkan semua komentar cerita sampai pengunjung pindah halaman).
- Iklan Adsterra hanya muncul bila `BLOG_ADS_SCRIPT` diisi (CSP blog lalu dilonggarkan untuk skrip `https:`).
- `POST /api/blog/*` dari browser butuh header `X-CSRF-Token` (aturan CSRF ARVES GO).

Catatan untuk bagian lain:

- Sitemap: `HomeController.Sitemap` sebaiknya menambahkan `konten.BlogSitemapURLs(ctx, app.DB, base)` dan `konten.HalamanSitemapURLs(base)`.
- Beranda bisa memakai `konten.BannerAktif(ctx, db)` untuk slider banner.
- Jadwal laporan ARVE Agent berjalan lewat `arves schedule:work` (proses terpisah), sama seperti job lain.
- CSP bawaan (`img-src 'self' data:`) menolak gambar Cloudinary. Halaman konten sudah mengganti CSP sendiri (`controllers.CSPKonten`); halaman lain (beranda, katalog) butuh `foundation.Options{CSP: ...}` di `main.go` dengan `img-src 'self' data: https:`.
- Link footer ke `/faq`, `/contact`, `/privacy-policy`, `/refund-policy`, `/term-condition` dan `/blog` ada di layout utama (bagian lain).
