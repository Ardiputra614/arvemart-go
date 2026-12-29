# AidiPay: pembayaran dan PPOB

AidiPay (https://member.aidipay.com/docs) bisa dipakai untuk pembayaran dan untuk PPOB. Keduanya pilihan: Tripay, Midtrans, iPaymu dan VIP Reseller tetap jalan.

## Yang perlu disiapkan

1. Di dashboard AidiPay: buat project, aktifkan channel (QRIS, VA, e-wallet), buat API key.
2. Isi **Callback URL** project: `https://DOMAIN/api/webhook/aidipay`. Kosongkan "Callback URL PPOB". AidiPay sendiri menambahkan `/v1.0/...` untuk notifikasi pembayaran.
3. Salin **Webhook Secret** (tab Webhook).
4. Isi env di server, lalu deploy ulang (migrasi jalan otomatis):

```
AIDIPAY_API_KEY=
AIDIPAY_PROJECT_ID=
AIDIPAY_WEBHOOK_SECRET=
AIDIPAY_IS_PRODUCTION=false
```

Sandbox dipakai sampai `AIDIPAY_IS_PRODUCTION=true`. Production perlu persetujuan admin AidiPay per project, dan key sandbox tidak berlaku di production. Kalau AidiPay membatasi IP, daftarkan IPv4 server (aplikasi hanya memakai IPv4).

## Pembayaran

1. `PAYMENT_GATEWAY=aidipay`.
2. Admin > Payment Method > **Samakan dengan AidiPay**. Metode yang tidak aktif di project AidiPay dinonaktifkan, termasuk gerai (Alfamart, Indomaret) yang belum didukung.

VA dan QRIS tampil di halaman toko; e-wallet diarahkan ke halaman e-wallet. OVO butuh nomor WhatsApp pembeli. Status selalu dicek ulang ke AidiPay sebelum pesanan dianggap lunas.

Kembali ke Tripay: ganti `PAYMENT_GATEWAY`, lalu **Samakan dengan Tripay**. Pesanan lama tetap selesai lewat gateway yang membuatnya.

## PPOB (pulsa, paket data, token PLN)

1. Admin > Provider > tambah provider `aidipay`, aktifkan.
2. Admin > Product > **Sync PPOB AidiPay** (lalu otomatis tiap 10 menit). Kode produk diberi awalan `AP-`.
3. Hubungkan produknya ke layanan (Admin > Service > Produk) supaya tampil di toko.
4. Isi saldo merchant di dashboard AidiPay.

Harga jual memakai aturan margin provider `aidipay`; kalau belum ada, memakai margin VIP.

Saldo yang terpakai adalah saldo di AidiPay, jadi toko tidak bisa menolak pesanan sebelum dibayar kalau saldo itu habis: pesanan dicoba ulang, dan admin diberi tahu setelah batas retry.

## Belum didukung

- Top up game dan sosmed: AidiPay tidak punya katalognya, tetap lewat VIP Reseller.
- Tagihan pascabayar dan transfer e-wallet lewat PPOB AidiPay.
- Gerai retail dan kartu kredit lewat AidiPay (kartu internasional tetap lewat Midtrans).

## Belum diuji ke AidiPay asli

Integrasi ditulis dari dokumentasi dan diuji dengan server tiruan. Coba dulu di sandbox (simulator: https://member.aidipay.com/demo): bayar VA, QRIS dan e-wallet, lalu satu pulsa. Yang paling perlu dicek: jawaban cek status e-wallet dan kode statusnya, serta format kode VA.
