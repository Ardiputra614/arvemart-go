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
| 2 | Katalog layanan dan produk, checkout iPaymu, VIP Reseller, voucher, riwayat dan cek transaksi, job latar belakang, status realtime | selesai |
| 3 | Admin: dasbor, produk, margin, layanan, kategori, provider, metode bayar, pengguna, transaksi, monitor, top up cash, voucher, banner, FAQ, profil aplikasi, WhatsApp, blog (pengelolaan) | selesai |
| 4 | Blog (artikel, story, komentar, rating), banner, FAQ, halaman kebijakan, laporan untuk ARVE Agent | selesai |
| 5 | Audit paritas, keamanan, ketahanan, performa, SEO, database asli dan kesiapan rilis | selesai (lihat bagian Tahap 5) |

## Catatan

- **Zona waktu:** ARVES GO menyimpan waktu dalam UTC. `arvemart-nextjs` di MySQL menyimpan waktu WIB (pool `timezone: +07:00`). Jalankan `go run . time:utc --from=+07:00 --yes` sekali setelah backup saat pindah. Toko memakai WIB untuk jam cut off, waktu kedaluwarsa iPaymu dan tampilan, apa pun `APP_TIMEZONE`.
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
## Tahap 2: toko pembeli

**Sama dengan Next:** URL halaman (`/{slug}`, `/{slug}/pascabayar`, `/cek-transaksi`, `/history`, `/history/{orderid}`, `POST /transaction/{orderid}/expire`), API publik dengan path yang sama (`/api/categories`, `/api/services` (+`search`, `popular`), `/api/service/{slug}`, `/api/products/{slug}`, `/api/pasca/{slug}`, `/api/payment-method`, `/api/inquiry`, `/api/inquiry-pln`, `/api/create-transaction`, `/api/payment-status/{order_id}`, `/api/history`, `/api/history/{order_id}`, `/api/transactions/recent`, `/api/transaction/{order_id}/retry-with-number`, `/api/vouchers/validate`, `/api/me`), webhook `/api/webhook/ipaymu` dan `/api/webhook/vipreseller`, rumus margin/biaya/voucher, aturan cut off, backoff retry, isi pesan WA dan Telegram, aturan sync produk (joki dilewati, kode ganda, kolom yang dijaga admin).

**Sengaja berbeda (keamanan/kebenaran):**

- `create-transaction` menghitung ulang harga di server; `user_id` dari sesi, bukan dari body; transaksi cash (`is_admin`) hanya untuk superadmin (403).
- `/api/history` hanya milik pengguna yang login (401 tanpa login). `/api/history/{id}` dan halaman detail memberi data lengkap hanya ke pemilik (pengguna yang sama, admin, atau browser yang membuat pesanan tamu); orang lain melihat versi tanpa data pribadi (nomor disamarkan, tanpa SN, WA, email, harga pokok).
- `/api/payment-status/update` ditutup (di Next pengguna bisa menandai transaksinya sendiri lunas). Admin memakai **Cek ulang pembayaran** dan **Ubah status** di detail transaksi.
- API publik hanya mengirim kolom yang dibutuhkan pembeli (daftarnya di `app/controllers/toko_publik.go`). Harga modal, keuntungan, provider, penjual, kode SKU, pesan dan jawaban mentah provider tidak dikirim dari `/api/products`, `/api/pasca`, `/api/service*`, `/api/history*`, `/api/transaction/{order_id}/retry-with-number`, `/api/inquiry` dan `/api/inquiry-pln`. Next mengirim semuanya. Admin yang login tetap mendapat data lengkap dari `/api/history/{order_id}`.
- Akun penulis blog (role `penulis`, kolom baru `blog_articles.writer_id`, API `/api/penulis`); Next tidak punya. Lihat docs/PENULIS.md.
- Admin bisa menandai pesanan gagal sebagai **Sudah direfund** (kolom baru `transactions.refunded_at`); Next tidak punya.
- Callback iPaymu ditolak bila `ReferenceId` atau nominal dari iPaymu tidak cocok dengan pesanan; bila iPaymu tidak mengirim `ReferenceId`, `trx_id` harus sama dengan transaksi iPaymu yang dicatat saat pesanan dibuat. Status lunas tidak bisa turun lagi, juga saat dua callback datang bersamaan.
- Status dicek lewat endpoint cek transaksi iPaymu v2 (`POST /transaction`, kode -2/0/1/2/3/4/5/6/7). Next memanggil `/payment/` (endpoint pembuat pembayaran, tanpa `Status`) lalu memercayai status `berhasil` dari isi callback, sehingga callback palsu bisa melunasi pesanan. Di sini lunas hanya dari hasil cek (kode 1 atau 6). **Wajib diuji dengan sandbox iPaymu sebelum rilis** (lihat docs/RILIS.md).
- Pesanan yang sudah kedaluwarsa tetapi tetap dibayar (VA masih berlaku) dibuka lagi dan dikirim, selama belum pernah dikirim ke provider. Kuota voucher dinaikkan/dikembalikan langsung di database (`used_count = used_count + 1`), jadi tidak terlewati saat banyak pesanan bersamaan; kuota pesanan yang tidak dibayar dikembalikan sesudah batas bayarnya lewat (kolom `transactions.voucher_held`).
- Retry dibatasi: setelah 5 kali gagal saldo dikembalikan **sekali**, `next_retry_at` dikosongkan dan pesanan tidak dipesan ulang otomatis. Pesanan yang sudah diterima VIP (`VIP_PENDING`) tidak dikirim dua kali. Berbeda dari Next, penolakan atau callback `error` VIP tidak diulang otomatis; admin yang memutuskan. Pembeli dikirimi WA sekali untuk mengecek nomor tujuannya hanya bila alasannya menyebut tujuan keliru. WA "sebagian selesai" untuk Sosmed tidak dikirim lagi. Admin juga bisa mengirim WA cek nomor dari detail transaksi, sekali per pesanan.
- Order id `ORD-<detik><8 angka acak>` (Next `ORD-<detik>` bisa bentrok).
- Kode status HTTP bermakna (401/403/404/429), bentuk JSON-nya tetap.
- Sync produk tidak menimpa `slug` produk/pascabayar yang sudah ada (slug menghubungkan produk ke halaman layanan). Produk nonaktif dan gangguan tidak bisa dipesan.
- Pesanan yang jawabannya tidak diterima dari VIP ditandai `VIP_CHECK` dan menunggu admin, tidak dikirim ulang otomatis seperti di Next (bisa terpesan dua kali). Lihat docs/RILIS.md.
- Password baru minimal 8 dan paling banyak 72 karakter (Next: 6). Password lama yang lebih pendek tetap bisa dipakai masuk.
- Admin bisa memakai verifikasi dua langkah (`/admin/keamanan`, tabel baru `user_two_factors`); Next tidak punya.
- Password salah dibatasi per akun, bukan hanya per alamat IP seperti di Next (5 per jaringan dan 50 dari semua jaringan per 15 menit).
- Ganti atau reset password mengeluarkan semua perangkat lain, logout berlaku di server, dan akun yang dinonaktifkan atau dihapus langsung keluar (tabel baru `user_sessions`).
- Ulasan bintang per layanan dari pembeli dengan pesanan berhasil, admin hanya bisa menyembunyikan (tabel baru `service_reviews`); Next tidak punya.
- Gabungkan layanan game yang terpisah per wilayah menjadi satu, bisa dipisahkan lagi (tabel baru `service_merges`; layanan asal hanya dihapus sementara); Next tidak punya.
- Jadwal cadangan: transaksi yang baru lunas diberi `next_retry_at` (+2 menit) supaya tetap diproses bila job antrean hilang saat restart.

- Sync: produk tanpa jadwal maintenance di katalog VIP diberi cut off `00:00`-`00:00` (tidak ada cut off). Next memberi `00:00`-`23:59`, yang oleh aturan cut off-nya sendiri dianggap cut off seharian, sehingga pesanan produk itu selalu ditunda. Aturan `00:00`-`23:59` = cut off seharian tetap sama untuk produk yang diatur admin. Nama katalog yang lebih dari 255 karakter dipotong.
- `last_error_code` hanya VARCHAR(10): kode "menunggu callback" disimpan `VIP_PENDIN` (sama dengan hasil potong di Next), sehingga PostgreSQL dan MySQL strict tidak menolak.
- QRIS yang lebih dari 255 karakter tidak dimasukkan ke `ipaymu_qr_string` (VARCHAR 255) supaya INSERT tidak gagal; nilainya dibaca dari `ipaymu_response`. Kolom tidak diubah.
- Midtrans (tambahan, Desember 2026) memakai kolom `midtrans_*` yang sudah ada di tabel `transactions`; tidak ada kolom baru. Rinciannya di docs/MIDTRANS.md.
- Tripay (tambahan, Desember 2026) menambah kolom `tripay_*` dan index `idx_transactions_tripay_reference` lewat migrasi `2026_12_22_000001_kolom_tripay` (hanya menambah). Migrasi `2026_12_22_000002_kartu_internasional` menambah satu baris metode bayar `card_intl` (pembeli luar negeri, lewat Midtrans) bila belum ada. Rinciannya di docs/TRIPAY.md.

**Diuji langsung** di PostgreSQL 16 dan MariaDB 10.11 (mode strict) dengan iPaymu/VIP palsu: checkout, callback iPaymu, potong saldo, order VIP, callback partial dan sukses, halaman detail/invoice/QR, job kedaluwarsa dan kunci jadwal.

**Lainnya:** status realtime lewat SSE `/realtime` (channel `order.{order_id}` hanya status, `transactions` data disamarkan) menggantikan server WebSocket; QR dibuat di server (PNG); invoice berupa halaman cetak, bukan PDF jsPDF; job kedaluwarsa dan cek status VIP berjalan otomatis; tabel baru `schedule_locks` (migrasi bawaan ARVES).

**Webhook tanpa CSRF:** `app.Stateless` di `routes/toko.go` menerima webhook (selalu) dan POST API publik dari klien tanpa cookie sesi, tanpa sesi dan CSRF. POST dari halaman toko sendiri (punya cookie) tetap wajib token CSRF.

## Tahap 3: admin

**Sama dengan Next:** semua halaman `app/admin/**` dengan menu dan urutan yang sama (dashboard, profil-aplikasi, products, margin, services, categories, providers, payment-method, users, transaction (+detail), monitor, topup dan `topup/{slug}`, vouchers, banners, faq, whatsapp, blog: articles, categories, comments, stories (+halaman story), profile); semua rute `app/api/admin/**` dengan path, method dan bentuk JSON yang sama (`{success, message, data}`, daftar produk dengan `meta`, `/api/admin/users` berupa array, dst.); sync produk dan hitung ulang harga memakai logika toko tahap 2; aturan margin per provider dan kategori (arvemart-go menambah margin per kategori toko yang menang atas kategori VIP, dan melewati aturan bernilai 0; lihat README), provider-categories (tarik dari VIP, backfill, aktif/nonaktif); upload Cloudinary dengan env yang sama, folder `{folder}/{tahun}/{bulan}`; audit log ke tabel `audit_logs` untuk aksi yang diaudit Next (pengguna, sync produk, margin, profil aplikasi, force retry, pengaturan).

**Sengaja berbeda:**

- Kategori, FAQ, provider, voucher dan kategori blog memakai ARVES Panel: tampilannya berbeda, isian dan aturannya sama. Alamat formulir tambah menjadi `/admin/.../create`.
- Hanya `superadmin` (API Next juga menerima peran `admin`, padahal halaman admin Next hanya untuk superadmin). Tamu: halaman dialihkan ke `/login`, API 401; pengguna lain dan superadmin nonaktif: halaman dialihkan ke `/`, API 403.
- Kode status HTTP bermakna (404, 409, 422 dengan `errors` per kolom, 502, 503) menggantikan 400 untuk semua kesalahan; bentuk JSON tetap. Pesan kesalahan database tidak dikirim ke browser.
- Dashboard menghitung transaksi `settlement` dan `success` (Next hanya `success`, sehingga omzet selalu 0). Tombol laporan membuat CSV di `/admin/dashboard/report?from=&to=` (Next memanggil `/api/admin/report` yang tidak ada).
- Validasi tambahan: SVG ditolak saat upload (bisa berisi script), link banner dan URL gambar harus http(s) atau path lokal, `buyer_sku_code` produk wajib dan unik, slug layanan tidak boleh memakai path yang sudah dipakai situs dan tidak bentrok dengan layanan terhapus, `customer_no_format` divalidasi, tanggal voucher dibaca sebagai WIB.
- Akun admin sendiri tidak bisa diturunkan perannya, dinonaktifkan atau dihapus (mencegah terkunci dari admin).
- Perbaiki data tujuan lebih ketat dari Next: hanya pesanan yang pasti gagal (lihat `toko.EditBlock`), tidak untuk pascabayar; pesanan tanpa kode error ditolak. Force retry pada pesanan yang sudah diterima VIP mengecek status, tidak mengirim ulang.
- Force retry menerima id maupun `order_id` (halaman monitor Next mengirim `order_id` ke rute yang mengharapkan angka).
- Audit tambahan: aturan margin dibuat/diubah/dihapus/hitung ulang, sync saldo, logout WhatsApp, ganti nomor tujuan, top up cash. Kolom `public_id` (logo, banner, cover) kini terisi saat upload sehingga gambar lama bisa dihapus.
- **WhatsApp:** Next punya WA engine multi-perangkat (tabel `whatsapps`). Versi ini memakai wa-gateway sendiri yang melayani **satu nomor**: status, QR, kode pairing, logout, kirim pesan tes, daftar pesan terakhir. Tambah/hapus perangkat tidak ada; tabel `whatsapps` dibiarkan.
- **Editor artikel:** contenteditable dengan toolbar dan mode sumber HTML (Next memakai TipTap dan mengubah gambar ke WebP di browser). HTML disimpan apa adanya dan ditampilkan lewat pembersih allowlist.
- Modal diganti halaman tambah/edit tersendiri (tanpa JavaScript inline, sesuai CSP). Urutan halaman story diatur dengan tombol naik/turun. Top up cash setelah berhasil membuka detail transaksi.
- Upload tanpa Cloudinary jatuh ke penyimpanan lokal (`UPLOAD_DIR`, dilayani di `/uploads/...`) agar admin tetap bisa dipakai saat env belum diisi.

**Diuji** dengan SQLite, PostgreSQL 16 dan MariaDB 10.11 (strict): semua rute admin menolak tamu, pengguna biasa dan superadmin nonaktif (disapu dari daftar rute terdaftar); CRUD tiap sumber lewat form dan API; sync produk dan hitung ulang margin dengan VIP palsu; force retry; top up cash; upload/hapus ke Cloudinary palsu (tanda tangan dicek dengan contoh dokumentasi Cloudinary); audit log. Pengujian di PostgreSQL menemukan upsert `provider_categories` (juga dipakai sync tahap 2) yang menulis `updated_at` dua kali dan ditolak PostgreSQL; sudah diperbaiki.

**Belum bisa dibuktikan tanpa kunci asli:** upload ke akun Cloudinary sungguhan, wa-gateway sungguhan, katalog dan saldo VIP Reseller sungguhan.

## Tahap 5: audit sampai rilis

Dokumen: [PARITAS.md](PARITAS.md) (dibuat `scripts/paritas.py` dari kode kedua repo: 214 item, 185 sama, 29 sengaja berbeda, 0 belum), [PERFORMA.md](PERFORMA.md) (angka hasil ukur), [RILIS.md](RILIS.md) (deploy, daftar periksa, kembali ke Next).

Diperbaiki (setiap perbaikan punya tes yang gagal di kode lama, file `audit_*_test.go`):

- **Pembayaran:** callback iPaymu palsu berisi `status=berhasil` bisa melunasi pesanan tanpa bayar (cek status memanggil `/payment/` yang tidak mengembalikan `Status`, lalu status dari isi callback dipercaya; perilaku Next). Kini cek lewat `POST /transaction`, lunas hanya dari hasil cek. `trx_id` milik pesanan lain ditolak walau iPaymu tidak mengirim `ReferenceId`. Callback pending yang terlambat tidak menurunkan status lunas. Pesanan kedaluwarsa yang tetap dibayar dibuka lagi dan dikirim; dua callback bersamaan tidak membuka lagi pesanan yang sudah sukses.
- **Voucher:** kuota dinaikkan/dikembalikan di database (`used_count + 1`), 20 pesanan bersamaan dengan kuota 3 tepat memakai 3.
- **Berhenti aman:** saat SIGTERM, order yang sedang dikirim ke VIP ditunggu sampai tersimpan sebelum database ditutup (sebelumnya bisa dipesan ulang setelah restart).
- **Zona waktu:** sesi database dipaksa UTC (trigger `set_updated_at` PostgreSQL di server WIB mengisi `updated_at` 7 jam lebih maju sehingga cek status VIP tertunda). perintah lama `waktu:utc` (sekarang `arves time:utc`) menimpa `updated_at` dengan waktu sekarang (ON UPDATE MySQL dan trigger PostgreSQL); kini satu UPDATE per tabel. `APP_ENV=PRODUCTION` dari `.env` Next kini dianggap production (sebelumnya: mode debug, robots.txt menutup situs, webhook VIP terbuka untuk semua IP).
- **Keamanan:** dua pembersih HTML disatukan (`app/sanitasi`, aturan paling ketat, fuzz). Jalur tanpa CSRF (`app.Stateless`) kini membawa header keamanan dan ikut mode perawatan; diuji tidak bisa dipakai dengan cookie sesi asli/palsu. Galat database dan jaringan tidak dikirim ke pembeli. Batas laju halaman per order id (detail, QR, invoice) supaya order id tidak bisa ditebak.
- **Paritas:** subdomain `blog.*` (middleware.ts), `/favicon.ico`, `/ads.txt`, nomor WA admin bawaan, `/path/` dialihkan 308 ke `/path`.
- **Performa:** index `products.slug`, `transactions.provider_trx_id`, `next_retry_at`, `created_at`; cache tampilan dengan invalidasi; gzip. Halaman layanan 3,15 ms menjadi 1,4 ms, beranda 1,58 ms menjadi 0,65 ms (PERFORMA.md).
- **Operasional:** `/readyz` (cek database).

Diuji di SQLite, PostgreSQL 16 dan MariaDB 10.11 (mode strict, zona waktu server WIB), termasuk `go test -race`; migrasi di skema lama buatan Next diuji dengan `scripts/uji-skema-lama.py`.

Belum bisa dibuktikan tanpa kunci/layanan asli: kode status endpoint cek transaksi iPaymu (sandbox), callback VIP dari IP asli, wa-gateway, Cloudinary, SMTP, Telegram. Lihat daftar periksa di RILIS.md.
