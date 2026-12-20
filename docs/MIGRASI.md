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
| 3 | Admin: dasbor, produk, margin, layanan, kategori, provider, metode bayar, pengguna, transaksi, monitor, WhatsApp | belum |
| 4 | Blog (artikel, story, komentar, rating), banner, FAQ, halaman kebijakan, laporan untuk ARVE Agent | belum |

## Catatan

- **Zona waktu:** ARVES GO menyimpan waktu dalam UTC. `arvemart-nextjs` di MySQL menyimpan waktu WIB (pool `timezone: +07:00`). Jalankan `go run . waktu:utc --dari=+07:00 --yakin` sekali setelah backup saat pindah. Toko memakai WIB untuk jam cut off, waktu kedaluwarsa iPaymu dan tampilan, apa pun `APP_TIMEZONE`.
- **Sesi:** cookie JWT lama tidak dipakai; pengguna masuk ulang sekali.
- **Rollback:** `arves migrate:rollback` untuk skema dasar ditolak saat `APP_ENV=production`, supaya data toko tidak terhapus.
- Tabel `email_verifieds` dan `password_resets` tetap menyimpan hash SHA-256 token, jadi link yang dikirim aplikasi lama masih berlaku sampai kedaluwarsa.

## Tahap 2: toko pembeli

**Sama dengan Next:** URL halaman (`/{slug}`, `/{slug}/pascabayar`, `/cek-transaksi`, `/history`, `/history/{orderid}`, `POST /transaction/{orderid}/expire`), API publik dengan path dan bentuk JSON yang sama (`/api/categories`, `/api/services` (+`search`, `popular`), `/api/service/{slug}`, `/api/products/{slug}`, `/api/pasca/{slug}`, `/api/payment-method`, `/api/inquiry`, `/api/inquiry-pln`, `/api/create-transaction`, `/api/payment-status/{order_id}`, `/api/payment-status/update`, `/api/history`, `/api/history/{order_id}`, `/api/transactions/recent`, `/api/transaction/{order_id}/retry-with-number`, `/api/vouchers/validate`, `/api/me`), webhook `/api/webhook/ipaymu` dan `/api/webhook/vipreseller`, rumus margin/biaya/voucher, aturan cut off, backoff retry, isi pesan WA dan Telegram, aturan sync produk (joki dilewati, kode ganda, kolom yang dijaga admin).

**Sengaja berbeda (keamanan/kebenaran):**

- `create-transaction` menghitung ulang harga di server; `user_id` dari sesi, bukan dari body; transaksi cash (`is_admin`) hanya untuk superadmin (403).
- `/api/history` hanya milik pengguna yang login (401 tanpa login). `/api/history/{id}` dan halaman detail memberi data lengkap hanya ke pemilik (pengguna yang sama, admin, atau browser yang membuat pesanan tamu); orang lain melihat versi tanpa data pribadi (nomor disamarkan, tanpa SN, WA, email, harga pokok).
- `/api/payment-status/update` hanya untuk superadmin (di Next pengguna bisa menandai transaksinya sendiri lunas).
- Callback iPaymu ditolak bila `ReferenceId` atau nominal dari iPaymu tidak cocok dengan pesanan; status lunas tidak bisa turun lagi.
- Retry dibatasi: setelah 5 kali gagal saldo dikembalikan **sekali**, `next_retry_at` dikosongkan dan pesanan tidak dipesan ulang otomatis. Pesanan yang sudah diterima VIP (`VIP_PENDING`) tidak dikirim dua kali. Callback `error` VIP juga mengikuti batas retry.
- Order id `ORD-<detik><4 angka acak>` (Next `ORD-<detik>` bisa bentrok).
- Kode status HTTP bermakna (401/403/404/429), bentuk JSON-nya tetap.
- Sync produk tidak menimpa `slug` produk/pascabayar yang sudah ada (slug menghubungkan produk ke halaman layanan). Produk nonaktif dan gangguan tidak bisa dipesan.
- Jadwal cadangan: transaksi yang baru lunas diberi `next_retry_at` (+2 menit) supaya tetap diproses bila job antrean hilang saat restart.

- Sync: produk tanpa jadwal maintenance di katalog VIP diberi cut off `00:00`-`00:00` (tidak ada cut off). Next memberi `00:00`-`23:59`, yang oleh aturan cut off-nya sendiri dianggap cut off seharian, sehingga pesanan produk itu selalu ditunda. Aturan `00:00`-`23:59` = cut off seharian tetap sama untuk produk yang diatur admin. Nama katalog yang lebih dari 255 karakter dipotong.
- `last_error_code` hanya VARCHAR(10): kode "menunggu callback" disimpan `VIP_PENDIN` (sama dengan hasil potong di Next), sehingga PostgreSQL dan MySQL strict tidak menolak.
- QRIS yang lebih dari 255 karakter tidak dimasukkan ke `ipaymu_qr_string` (VARCHAR 255) supaya INSERT tidak gagal; nilainya dibaca dari `ipaymu_response`. Kolom tidak diubah.

**Diuji langsung** di PostgreSQL 16 dan MariaDB 10.11 (mode strict) dengan iPaymu/VIP palsu: checkout, callback iPaymu, potong saldo, order VIP, callback partial dan sukses, halaman detail/invoice/QR, job kedaluwarsa dan kunci jadwal.

**Lainnya:** status realtime lewat SSE `/realtime` (channel `order.{order_id}` hanya status, `transactions` data disamarkan) menggantikan server WebSocket; QR dibuat di server (PNG); invoice berupa halaman cetak, bukan PDF jsPDF; job kedaluwarsa dan cek status VIP berjalan otomatis; tabel baru `schedule_locks` (migrasi bawaan ARVES).

**Webhook tanpa CSRF:** `routes.Handler(app)` meneruskan webhook (selalu) dan POST API publik dari klien tanpa cookie sesi langsung ke router tanpa middleware sesi/CSRF. POST dari halaman toko sendiri (punya cookie) tetap wajib token CSRF.
