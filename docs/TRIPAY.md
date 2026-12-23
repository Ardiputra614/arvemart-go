# Tripay

Tripay adalah gateway bawaan untuk pesanan **baru**. Bila `PAYMENT_GATEWAY` kosong, toko memakai Tripay selama
`TRIPAY_API_KEY`, `TRIPAY_PRIVATE_KEY` dan `TRIPAY_MERCHANT_CODE` terisi; bila kunci Tripay belum lengkap, toko memakai Midtrans
(bila `MIDTRANS_SERVER_KEY` ada), lalu iPaymu. Jadi server yang belum punya kunci Tripay tidak rusak setelah update.
`PAYMENT_GATEWAY` yang diisi (`tripay`, `midtrans`, `ipaymu`) selalu dipakai, walau kuncinya kosong (checkout lalu menolak
dengan pesan "credentials not configured"). Pesanan yang sudah ada tetap diselesaikan
lewat gateway yang membuatnya: pesanan Tripay dikenali dari kolom `tripay_reference`, pesanan Midtrans dari `midtrans_order_id`,
sisanya iPaymu. `PAYMENT_GATEWAY` bisa diganti kapan saja tanpa memutus pesanan yang masih pending.

## Cara memasang

1. Daftar merchant di **tripay.co.id**. Pakai merchant khusus ARVEMART: satu merchant per usaha, dan satu merchant untuk
   beberapa usaha hanya bila Tripay mengizinkannya.
2. Selama verifikasi pakai mode **Sandbox**. Di **Merchant > Detail Merchant** salin **API Key** (sandbox diawali `DEV-`),
   **Private Key** dan **Kode Merchant**.
3. Isi **URL Callback** merchant dengan `https://DOMAIN/api/webhook/tripay` (untuk arvemart.com:
   `https://arvemart.com/api/webhook/tripay`). Server juga mengirim URL ini per transaksi (`callback_url`), jadi `APP_URL`
   wajib alamat publik https.
4. Aktifkan channel pembayaran yang dipakai di dashboard Tripay.
5. Isi `.env` lalu jalankan migrasi dan restart:
   ```
   PAYMENT_GATEWAY=tripay
   TRIPAY_API_KEY=DEV-xxxx
   TRIPAY_PRIVATE_KEY=xxxxx-xxxxx-xxxxx-xxxxx-xxxxx
   TRIPAY_MERCHANT_CODE=T0000
   TRIPAY_IS_PRODUCTION=          # kosong: sandbox bila API key diawali DEV-, selain itu production
   ```
   ```
   ./arvemart migrate             # menambah kolom tripay_* (migrasi 2026_12_22_000001_kolom_tripay)
   ```
6. Buka admin > **Payment Method** > **Samakan dengan Tripay** (tombol tampil bila gateway aktifnya Tripay). Channel dan
   biaya diambil dari `GET merchant/payment-channel`: metode yang cocok diperbarui biaya dan statusnya (nama, logo dan urutan
   tetap), channel baru ditambahkan, dan metode yang tidak ada di akun Tripay dinonaktifkan (kartu internasional Midtrans
   tidak disentuh). Ulangi bila channel atau tarif di Tripay berubah. Toko menambahkan `fee_merchant` ke total pesanan, jadi
   di dashboard Tripay biarkan biaya **ditanggung merchant**; biaya yang dibebankan ke pembeli ditambahkan Tripay di atas total
   toko. Biaya minimum dan nominal minimum per channel tidak ikut: pesanan di bawah nominal minimum channel ditolak Tripay.
7. Setelah merchant disetujui, ganti ke kunci production (API key tanpa `DEV-`) dan uji satu pesanan nominal kecil.

## Pembeli luar negeri

Tripay melayani pembeli di Indonesia (VA, QRIS, gerai, e-wallet lokal). Dashboard Tripay punya channel kartu kredit, tetapi
dokumentasi dan syarat Tripay yang terbaca tidak menyebut kartu yang terbit di luar negeri, jadi toko tidak memakainya untuk
pembeli luar negeri. Untuk mereka ada metode **Kartu Kredit/Debit Internasional (Visa, Mastercard, JCB, Amex)** (jenis
`kartu_internasional`, kode `card_intl`, ditambah migrasi `2026_12_22_000002_kartu_internasional`). Metode ini selalu lewat
halaman Snap Midtrans khusus kartu dengan 3D Secure, apa pun `PAYMENT_GATEWAY`, dan hanya tampil bila `MIDTRANS_SERVER_KEY`
terisi. Harga tetap rupiah karena Midtrans hanya menerima IDR; jaringan kartu (Visa/Mastercard) mengonversi ke mata uang kartu
pembeli. Kartu kredit di Midtrans perlu diaktifkan terpisah oleh Midtrans (lihat docs/MIDTRANS.md). Biaya metode bawaan
Rp2.000 + 2,9%; sesuaikan di admin > Payment Method.

## Metode bayar

Tripay memakai closed payment: satu channel per pesanan, sesuai metode yang dipilih pembeli. Kode metode di admin > Payment
Method dipetakan ke kode channel Tripay; kode yang tidak ada di tabel dikirim dalam huruf besar apa adanya, jadi admin juga bisa
menulis kode channel Tripay langsung (misalnya `QRISC`, `BSIVA`).

| Kode toko | Channel Tripay | Tampilan |
|---|---|---|
| `bca`, `bni`, `bri`, `mandiri`, `permata`, `cimb`, `bsi`, `danamon`, `muamalat`/`bmi`, `ocbc`, `maybank` | `BCAVA`, `BNIVA`, `BRIVA`, `MANDIRIVA`, `PERMATAVA`, `CIMBVA`, `BSIVA`, `DANAMONVA`, `MUAMALATVA`, `OCBCVA`, `MYBVA` | nomor VA (`pay_code`) di halaman toko |
| `qris` | `QRIS` | QR dari `qr_string` di halaman toko (berlaku 1 jam) |
| `alfamart`, `indomaret`, `alfamidi` | `ALFAMART`, `INDOMARET`, `ALFAMIDI` | kode bayar di halaman toko |
| `ovo`, `dana`, `shopeepay` | `OVO`, `DANA`, `SHOPEEPAY` | tombol Bayar Sekarang ke `pay_url` / `checkout_url` Tripay |

Batas bayar mengikuti rentang tiap channel di tabel "Daftar Channel & Biaya" [dokumentasi Tripay](https://tripay.co.id/developer)
(`tripay.Expiry`), karena Tripay menolak `expired_time` di luar rentang itu: QRIS, DANA, ShopeePay dan QRIS ShopeePay paling lama
60 menit, VA BSI dan Muamalat 3 jam, VA lain, gerai dan OVO 24 jam. Channel yang tidak ada di tabel (mis. `BRIVA`, `MYBVA`) memakai
24 jam, batas bawaan Tripay. Bila Tripay tidak mengirim kode bayar atau QR untuk metode VA/gerai/QRIS, `payment_type`
pesanan dicatat `redirect` supaya halaman menampilkan tombol Bayar Sekarang ke halaman checkout Tripay.

## Keamanan

- Permintaan transaksi ditandatangani `signature` = HMAC-SHA256(kode merchant + order id + nominal, Private Key).
- Callback wajib header `X-Callback-Signature` = HMAC-SHA256(body mentah, Private Key); salah atau kosong = 401. Event selain
  `payment_status` (header `X-Callback-Event`) diabaikan.
- Reference di callback harus sama dengan reference yang dicatat saat pesanan dibuat; reference pesanan lain ditolak 400.
- Isi callback tidak pernah dipakai sebagai bukti lunas. Status selalu dicek ulang lewat `GET transaction/detail` dengan
  reference milik pesanan. Lunas hanya bila `PAID`, `merchant_ref` sama dengan order id dan nominal sama dengan `gross_amount`
  pesanan (atau sama setelah dikurangi `fee_customer`); selain itu 400. `UNPAID` tetap pending, `EXPIRED`/`FAILED` menutup
  pesanan yang masih pending, `REFUND` tidak mengubah status toko.
- Status lunas tidak turun karena callback terlambat; callback ganda tidak mengirim pesanan dua kali. Pesanan kedaluwarsa yang
  ternyata dibayar dibuka lagi dan dikirim (jalur yang sama dengan iPaymu, `toko.Settle`).
- Tripay tidak bisa dihubungi: dijawab 503 supaya callback dikirim ulang. Pesanan tidak dikenal atau pesanan gateway lain:
  dijawab `{"success": true}` dan diabaikan.
- Cadangan: jadwal `toko:cek-tripay` tiap 5 menit mengecek pesanan Tripay pending 2 hari terakhir. Job kedaluwarsa mengecek
  Tripay dulu sebelum menutup pesanan yang lewat batas bayar.
- `tripay_response` dan `tripay_reference` tidak dikirim ke pengunjung yang bukan pemilik pesanan.

## Data

Kolom baru di `transactions` (migrasi `2026_12_22_000001_kolom_tripay`, hanya menambah kolom dan index
`idx_transactions_tripay_reference`): `tripay_reference`, `tripay_method`, `tripay_payment_url`, `tripay_pay_code`,
`tripay_qr_string` (teks penuh), `tripay_expiry`, `tripay_response` (JSON teks: `create` = jawaban pembuatan, `detail` = hasil
cek terakhir).

## Daftar periksa sandbox

- [ ] Buat pesanan VA BCA, QRIS, Alfamart dan DANA; nomor VA, QR dan kode bayar tampil; DANA membuka halaman Tripay.
- [ ] Bayar di simulator sandbox Tripay; callback masuk (log `POST /api/webhook/tripay` 200) dan pesanan lunas lalu terkirim.
- [ ] Callback palsu (`curl` tanpa `X-Callback-Signature` yang benar) ditolak 401 dan status tetap pending.
- [ ] Biarkan satu pesanan kedaluwarsa; status menjadi kedaluwarsa.
