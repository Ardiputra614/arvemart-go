# Midtrans

Midtrans adalah pilihan gateway kedua (bawaan Tripay, lihat docs/TRIPAY.md) dan jalur **kartu kredit/debit internasional**
untuk pembeli luar negeri. Pilihan gateway untuk pesanan **baru** diatur dengan `PAYMENT_GATEWAY` (`tripay`, `midtrans`,
`ipaymu`); bila kosong: Tripay bila kuncinya lengkap, lalu Midtrans bila server key ada, lalu iPaymu. Pesanan yang sudah ada tetap diselesaikan
lewat gateway yang membuatnya: pesanan Midtrans dikenali dari kolom `midtrans_order_id`, sisanya iPaymu. Jadi `PAYMENT_GATEWAY`
bisa diganti kapan saja tanpa memutus pesanan yang masih pending.

## Cara memasang

1. Daftar di **dashboard.midtrans.com** (data usaha, rekening pencairan). Selama verifikasi, mode Sandbox sudah bisa dipakai.
2. **Settings > Access Keys**: salin **Server Key**. Sandbox diawali `SB-Mid-server-`. Client Key tidak dipakai.
3. **Settings > Payment > Notification URL**: isi `https://DOMAIN/api/webhook/midtrans` (untuk arvemart.com:
   `https://arvemart.com/api/webhook/midtrans`). Server juga mengirim URL ini per transaksi (header `X-Override-Notification`
   = `APP_URL` + `/api/webhook/midtrans`), jadi `APP_URL` wajib alamat publik https. Redirect URL boleh kosong; halaman
   selesai Snap dikirim per transaksi ke `/history/{orderid}`.
   Pakai akun/merchant Midtrans khusus ARVEMART (kunci di env ARVEMART sendiri). Satu akun untuk beberapa usaha hanya bila
   Midtrans mengizinkannya.
4. Aktifkan metode bayar yang dipakai (VA BCA/BNI/BRI/CIMB/Permata, QRIS, Alfamart/Indomaret, GoPay/ShopeePay, dll.).
5. Isi `.env` lalu restart:
   ```
   PAYMENT_GATEWAY=midtrans
   MIDTRANS_SERVER_KEY=SB-Mid-server-xxxx
   MIDTRANS_IS_PRODUCTION=        # kosong: sandbox bila key diawali SB-, selain itu production
   ```
6. Biaya per metode di admin > Payment Method mengikuti tarif gateway yang aktif; sesuaikan bila tarif Midtrans berbeda.

## Kartu internasional

Metode **Kartu Kredit/Debit Internasional** (jenis `kartu_internasional`) selalu lewat Midtrans, juga saat gateway bawaan Tripay:
Snap hanya menampilkan kartu (`enabled_payments: credit_card`, `credit_card.secure: true` untuk 3D Secure) dan tidak jatuh ke
metode lain. Menurut dokumentasi Midtrans, pembayaran hanya dalam IDR, kartu yang terbit di luar negeri bisa diterima, dan
Visa/Mastercard yang mengonversi mata uangnya. Minta Midtrans mengaktifkan kartu kredit di akun (biasanya perlu dokumen usaha
tambahan) sebelum metode ini dipakai di production. Metode disembunyikan selama `MIDTRANS_SERVER_KEY` kosong.

## Metode bayar

Kode metode di admin > Payment Method dipetakan begini:

| Jenis (`type`) | Kode | Midtrans |
|---|---|---|
| `bank_transfer` | `bca`, `bni`, `bri`, `cimb` | Core API `bank_transfer`, nomor VA tampil di halaman toko |
| `bank_transfer` | `permata` | Core API `permata` |
| `qris` | apa saja | Core API `qris`, QR tampil di halaman toko (berlaku 1 jam) |
| `cstore` | `alfamart`, `indomaret` | Core API `cstore`, kode bayar tampil di halaman toko |
| lainnya | `gopay`, `shopeepay`, `mandiri`, `kredivo`, `akulaku`, ... | Snap (pembeli diarahkan ke halaman Midtrans). Kode yang dikenal dibatasi ke metode itu; bila metode belum aktif di akun, semua metode aktif ditampilkan |

VA, gerai dan Snap berlaku 24 jam. Bila metode VA/gerai/QRIS dibayar lewat Snap, `payment_type` pesanan dicatat `snap` supaya
halaman menampilkan tombol Bayar Sekarang.

## Keamanan

- Notifikasi wajib `signature_key` = SHA512(order_id + status_code + gross_amount + Server Key); salah = 401.
- Isi notifikasi tidak pernah dipakai sebagai bukti lunas. Status selalu dicek ulang lewat GET Status (`/v2/{order_id}/status`).
  Lunas hanya bila `settlement`, atau `capture` dengan `fraud_status=accept`; `order_id` harus sama dan `gross_amount` sama persis
  dengan pesanan (selain itu 400). `pending` dan `capture` + `challenge` tetap pending; `expire`, `cancel`, `deny`, `failure`
  menutup pesanan yang masih pending.
- Status lunas tidak turun karena notifikasi terlambat; notifikasi ganda tidak mengirim pesanan dua kali. Pesanan tertutup yang
  ternyata dibayar dibuka lagi lewat jalur yang sama dengan iPaymu (`toko.Settle`).
- Midtrans tidak bisa dihubungi: dijawab 503 supaya Midtrans mengirim ulang. Pesanan tidak dikenal (tombol tes notifikasi di
  dashboard) atau pesanan iPaymu: dijawab 200 dan diabaikan.
- Cadangan: jadwal `toko:cek-midtrans` tiap 5 menit mengecek pesanan Midtrans pending 2 hari terakhir. Job kedaluwarsa
  mengecek Midtrans dulu sebelum menutup pesanan yang lewat batas bayar.

## Data

Kolom lama di `transactions`: `midtrans_order_id`, `midtrans_transaction_id`, `midtrans_payment_type`, `midtrans_payment_url`,
`midtrans_snap_token`, `midtrans_va` (nomor VA atau kode bayar gerai), `midtrans_qr_string` (QRIS di atas 255 karakter dibaca
dari `midtrans_response`), `midtrans_expiry`, `midtrans_response` (JSON: `charge` = jawaban pembuatan, `status` = hasil cek
terakhir). Tidak ada migrasi baru.
