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
| 4 | Blog (artikel, story, komentar, rating), banner, FAQ, halaman kebijakan, laporan untuk ARVE Agent | belum |

## Catatan

- **Zona waktu:** ARVES GO menyimpan waktu dalam UTC. `arvemart-nextjs` di MySQL menyimpan waktu WIB (pool `timezone: +07:00`). Baris lama dan baru bisa berbeda 7 jam sampai ini diselesaikan di tahap 2, sebelum transaksi dipindah.
- **Sesi:** cookie JWT lama tidak dipakai; pengguna masuk ulang sekali.
- **Rollback:** `arves migrate:rollback` untuk skema dasar ditolak saat `APP_ENV=production`, supaya data toko tidak terhapus.
- Tabel `email_verifieds` dan `password_resets` tetap menyimpan hash SHA-256 token, jadi link yang dikirim aplikasi lama masih berlaku sampai kedaluwarsa.
