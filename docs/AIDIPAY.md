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

## PPOB (pulsa, paket data, token PLN, PDAM, BPJS, game)

1. Admin > Provider > tambah provider `aidipay`, aktifkan.
2. Admin > Product > **Sync PPOB AidiPay** (lalu otomatis tiap 10 menit). Kode produk diberi awalan `AP-`.
3. Hubungkan produknya ke layanan (Admin > Service > Produk) supaya tampil di toko.
4. Isi saldo merchant di dashboard AidiPay.

Harga jual memakai aturan margin provider `aidipay`; kalau belum ada, memakai margin VIP.

### Tagihan PDAM dan BPJS

Ikut tersinkron dengan kategori `PDAM` dan `BPJS`, tanpa harga tetap. Setelah dihubungkan ke layanan, pembeli memilih produk, mengisi nomor pelanggan, menekan **Cek Tagihan**, lalu membayar. Harga yang dibayar adalah tagihan + admin dari AidiPay; keuntungan toko adalah bagian merchant dari AidiPay (margin tidak ditambahkan, voucher tidak berlaku).

Saat pesanan lunas, tagihan dicek ulang (`inquiry_ref` hanya berlaku sebentar). Kalau nominalnya sudah berubah atau sudah dibayar orang lain, pesanan **tidak** dikirim dan berstatus `AP_FAILED`: admin memeriksa lalu mengembalikan uang pembeli atau memproses ulang.

### Game

Produk kategori `GAME` tersinkron sebagai **nonaktif**. Dokumentasi AidiPay menyebutnya voucher game dengan format `user_id / kode game` tanpa menjelaskan server/zona, jadi belum pasti produk mana yang top up langsung. Untuk produk berzona, ID dan zona dikirim disambung (mis. `123456782685`). Coba satu produk dulu di sandbox atau dengan nominal kecil, baru aktifkan di Admin > Product. Game VIP Reseller tetap jalan.

Cek nickname sebelum bayar tetap lewat VIP Reseller, juga untuk game yang dikirim lewat AidiPay: pengecekannya mengikuti nama layanan (Mobile Legends, Free Fire, PUBG Mobile, Valorant, Point Blank, Genshin Impact, Honkai Star Rail), jadi kunci VIP harus tetap terisi. Layanan berzona harus memakai dua isian.

Saldo yang terpakai adalah saldo di AidiPay, jadi toko tidak bisa menolak pesanan sebelum dibayar kalau saldo itu habis: pesanan dicoba ulang, dan admin diberi tahu setelah batas retry.

## Provider utama dan cadangan

Berlaku untuk pulsa, data, token PLN dan game (bukan tagihan dan sosmed).

1. Admin > Provider: isi **Urutan** pada `vipreseller` dan `aidipay` (1 = utama, 2 = cadangan). Selama 0, AidiPay dulu lalu VIP.
2. Admin > Product: pada produk yang dijual, isi **Provider cadangan** dan **SKU cadangan** (kode produk yang sama di provider lain, lihat daftar produk; AidiPay diawali `AP-`). Cukup di salah satu dari dua produk, yaitu yang tampil di toko; hubungkan hanya satu ke layanan.
3. **Prioritas provider** di produk mengalahkan urutan menu; kosong = ikut menu.

Pesanan dialihkan paling banyak sekali, dan hanya bila provider pertama pasti menolak (saldo kurang, produk ditolak, status gagal). Kalau hasilnya belum jelas (pending, timeout, error server), pesanan ditunggu dan **tidak pernah** dikirim ke provider lain, supaya pembeli tidak terisi dua kali. Cadangan dilewati bila produknya tidak aktif, provider-nya dimatikan, atau modalnya lebih mahal dari harga jual. Kalau saldo VIP tidak cukup saat memesan dan cadangannya AidiPay, pesanan langsung lewat AidiPay. Produk utama yang sudah ditandai gangguan tetap tampil tidak tersedia di toko.

## Saldo

Admin > Profil Aplikasi menampilkan **Saldo VIP-Reseller** dan **Saldo AidiPay** terpisah, masing-masing dengan tombol sinkron, dan disamakan otomatis tiap 10 menit. API aplikasi admin mengirim `saldo_aidipay`. Notifikasi HP "saldo menipis" masih untuk saldo VIP saja. Bentuk jawaban cek saldo AidiPay tidak ada di dokumentasinya, jadi perlu dicek di sandbox.

## Belum didukung

- Sosmed: tetap lewat VIP Reseller.
- Cek nickname game lewat AidiPay (cek nickname toko tetap seperti biasa).
- Tagihan PLN pascabayar, Telkom, dan tagihan lain selain PDAM dan BPJS; transfer e-wallet lewat PPOB AidiPay.
- Gerai retail dan kartu kredit lewat AidiPay (kartu internasional tetap lewat Midtrans).

## Belum diuji ke AidiPay asli

Integrasi ditulis dari dokumentasi dan diuji dengan server tiruan. Coba dulu di sandbox (simulator: https://member.aidipay.com/demo): bayar VA, QRIS dan e-wallet, satu pulsa, satu cek tagihan PDAM/BPJS, dan satu game. Yang paling perlu dicek:

- bentuk callback (dokumentasi menulis dua bentuk, keduanya diterima) dan tanda tangan callback PPOB (dua cara diterima);
- cek status QRIS dan e-wallet;
- format nomor tujuan game.
