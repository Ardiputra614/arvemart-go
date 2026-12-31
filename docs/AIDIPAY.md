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

E-wallet yang didukung: DANA, OVO, ShopeePay dan LinkAja. Metode di luar daftar AidiPay (misalnya GoPay) disembunyikan dari pembeli selama `PAYMENT_GATEWAY=aidipay`. VA dan QRIS tampil di halaman toko; e-wallet diarahkan ke halaman e-wallet. OVO butuh nomor WhatsApp pembeli. Status dicek ulang ke AidiPay sebelum pesanan dianggap lunas. Pengecualian: callback `PAID` bertanda tangan benar (format AidiPay) yang nomor referensi/VA dan nominalnya persis milik pesanan tetap melunasi walau cek status belum membenarkan. Karena itu jaga `AIDIPAY_WEBHOOK_SECRET`; kalau bocor, ganti di dashboard AidiPay. Untuk VA, toko mengirim `customerNo` 11 angka acak per tagihan: dokumentasi AidiPay menyebutnya opsional, tetapi API-nya menolak tanpa itu.

Kembali ke Tripay: ganti `PAYMENT_GATEWAY`, lalu **Samakan dengan Tripay**. Pesanan lama tetap selesai lewat gateway yang membuatnya, jadi jangan hapus kunci gateway lama selama masih ada pesanannya.

**Sebelum pindah dari sandbox ke produksi**, selesaikan atau gagalkan semua pesanan uji di sandbox. Pesanan uji yang masih tertunda akan dikirim sungguhan memakai kunci produksi.

## PPOB (pulsa, paket data, token PLN, PDAM, BPJS, game)

1. Admin > Provider > tambah provider `aidipay`, aktifkan.
2. Admin > Product > **Sync PPOB AidiPay** (lalu otomatis tiap 10 menit). Kode produk diberi awalan `AP-`.
3. Hubungkan produknya ke layanan (Admin > Service > Produk) supaya tampil di toko.
4. Isi saldo merchant di dashboard AidiPay.

Harga jual memakai aturan margin provider `aidipay`; kalau belum ada, memakai margin VIP.

Selain itu ikut tersinkron: e-wallet (kategori `E-Money`, hanya produk berharga tetap), PLN pascabayar, Telkom dan tagihan lain.

### Tagihan (PDAM, BPJS, PLN pascabayar, Telkom, lainnya)

Ikut tersinkron dengan kategori `PDAM`, `BPJS`, `PLN Pascabayar`, `Telkom` dan `Tagihan`, tanpa harga tetap. Setelah dihubungkan ke layanan, pembeli memilih kabupaten/kota atau layanan, mengisi nomor pelanggan, menekan **Cek Tagihan**, lalu membayar.

Halaman layanan yang isinya **hanya tagihan** tidak memakai kartu produk:

- Ada kolom cari **Kabupaten/Kota** (PDAM) atau **Layanan** (tagihan lain). Kalau pilihannya cuma satu (misalnya BPJS), langsung terpilih dan kolomnya disembunyikan.
- Hasil cek menampilkan nama pelanggan yang disamarkan (`Bu** Sa*****`), periode, tagihan, admin dan total.
- Layanan yang mencampur tagihan dengan produk isi ulang tetap memakai kartu produk.

**Selama kunci masih sandbox** (`AIDIPAY_IS_PRODUCTION` belum `true`) pembeli bisa mengecek tagihan tetapi tidak bisa membayarnya, juga lewat `/api/create-transaction`. Untuk uji bayar di sandbox, buat transaksi cash di Admin > Top Up. Harga yang dibayar adalah tagihan + admin dari AidiPay; keuntungan toko adalah bagian merchant dari AidiPay (margin tidak ditambahkan, voucher tidak berlaku).

Saat pesanan lunas, tagihan dicek ulang (`inquiry_ref` hanya berlaku sebentar). Kalau nominalnya sudah berubah atau sudah dibayar orang lain, pesanan **tidak** dikirim dan berstatus `AP_FAILED`: admin memeriksa lalu mengembalikan uang pembeli atau memproses ulang.

### Operator pulsa dan paket data

AidiPay menggabungkan beberapa operator (Axis di bawah XL, by.U di bawah Telkomsel), jadi operator dibaca dari **nama produk** (AXIS dan Aigo menjadi Axis). Nama yang tidak jelas tetap di operatornya dan jumlahnya disebut di pesan sync. Sync memindahkan produk yang salah tempat ke layanan operatornya, kecuali yang kamu masukkan sendiri lewat tombol **Produk**. Kalau layanan operatornya belum ada, tekan **Buat otomatis dari produk** di Admin > Services.

Urutan nominal: pulsa reguler, pulsa transfer, lalu paket data, masing-masing dari yang termurah.

### Kiriman ulang dan nomor salah

- Checkout, Topup admin dan perbaiki data menolak nomor HP pulsa/data yang tidak diawali 08 atau panjangnya di luar 10 sampai 13 angka.
- Alasan gagal dari AidiPay (dari callback) tampil di detail transaksi.
- Ref kiriman pertama adalah nomor pesanan. Tiap kiriman ulang sesudah pasti gagal mendapat ref acak baru (`AR` + ID baris transaksi 8 angka + 8 angka acak), disimpan di baris transaksi yang sama (**Request provider**: `external_id`, riwayatnya `refs`); nomor pesanan tidak berubah. Kiriman yang hasilnya belum diketahui memakai ref yang sama supaya tidak memesan dua kali.
- Sebelumnya ref kiriman ulang berakhiran `-1` dan ditolak "Duplikat transaksi". Penyebab pastinya belum diketahui (dokumentasi AidiPay tidak menyebut aturan duplikat), jadi perlu diuji.
- Callback gagal dari ref lama tidak mengubah kiriman baru. Sukses dari ref lama tetap dicatat; kalau sudah ada kiriman lain, admin diberi tahu (`RC GANDA`).
- Ditolak "Duplikat transaksi" tidak dialihkan otomatis ke VIP. Cek dashboard AidiPay dulu, karena kiriman sebelumnya mungkin sukses.
- Saldo untuk transaksi FAILED dikembalikan otomatis oleh AidiPay (menurut dokumentasinya).

### Game

Produk kategori `GAME` tersinkron **aktif**, sama seperti produk AidiPay lain: dijual atau tidak mengikuti status di AidiPay (`is_active` dan `status`). Saklar **Is Active** di Admin > Product tetap milikmu dan tidak ditimpa sync. Game yang dulu masuk nonaktif diaktifkan sekali oleh migrasi, kecuali yang saklarnya pernah diubah lewat aplikasi admin (yang dimatikan lewat web tidak tercatat, jadi ikut aktif: matikan lagi bila perlu). Produk baru tampil di toko bila slug-nya punya layanan.

**Game dan layanan.** AidiPay memberi operator `GAME` untuk banyak produk, jadi sync membaca gamenya dari awal nama produk (`MLBB`, `MOBILE LEGEND`, `FF`, `PUBG MOBILE`, `VALORANT`, dan lainnya) dan menyimpannya sebagai brand. Produk game yang belum punya layanan dimasukkan ke layanan yang sudah ada untuk game itu; layanan tidak dibuat atau diubah, dan slug yang kamu atur tidak dipindah. Nama yang tidak dikenali (termasuk voucher, gift, dan server negara tertentu) tetap berbrand `GAME`: jumlahnya disebut di pesan sync, masukkan lewat tombol **Produk** di halaman layanan. Kalau gamenya belum punya layanan, tekan **Buat otomatis dari produk**.

Nominal game AidiPay dipasangkan otomatis dengan VIP hanya bila layanan, satuan dan jumlahnya sama persis (lihat **Pasangan otomatis**). Bawaannya game lewat VIP tanpa cadangan: agar pasangan AidiPay dipakai sebagai cadangan, pilih **AidiPay** sebagai cadangan Game di **Provider per kategori**.

**Yang ditahan.** Nama tanpa nama game (`100000 Diamonds`, `Monthly Card`, `Kado ...`, `gold100`) dan game yang versinya tidak jelas (`Ragnarok`) tidak ditebak: tidak masuk layanan, jadi tidak tampil di toko.

**Saldo dan voucher di kategori GAME.** `SALDO GOJEK`, `SALDO DRIVER GOJEK`, `SALDO GRAB DRIVER`, `Saldo Maxim Customer`, `SALDO MAXIM DRIVER` dan `SALDO ETOLL BRIZZI` disimpan sebagai `E-Money` dengan brand masing-masing (driver dan customer terpisah, tanpa pasangan VIP). `VOUCHER GOOGLE PLAY` dan `Voucher Roblox` diberi brand voucher tanpa menebak region. Pembelian saldo dan voucher ini belum dicoba.

**Format nomor tujuan game belum pasti.** Dokumentasi AidiPay tidak menjelaskan server/zona; untuk produk berzona, ID dan zona dikirim disambung (mis. `123456782685`). Karena itu nominal AidiPay untuk game berzona (Mobile Legends, Magic Chess, Genshin, dan layanan lain yang punya dua isian) **tidak dijual ke pembeli** dan tidak dipakai sebagai cadangan sampai kamu menyalakannya:
1. Beli satu nominal kecil lewat menu **Topup** di admin (menu ini tetap menampilkan produk yang ditahan).
2. Pastikan barangnya masuk ke akun dan server yang benar.
3. Di Admin > Services, tekan **Nyalakan AidiPay** pada layanan itu. **Tahan AidiPay** membatalkannya.

Cek satu kali per game; produk VIP tidak terpengaruh.

**Saldo dompet di kategori GAME.** AidiPay menaruh sebagian isi saldo e-wallet di kategori `GAME` (misalnya `SALDO SHOPEE PAY 20K`). Sync mengenalinya dari nama (kata "saldo", nama dompet dan nominal saja) dan menyimpannya sebagai `E-Money`: margin E-Money, nomor tujuan nomor HP, dan dipasangkan dengan VIP. Baris yang dulu tersimpan sebagai game dibetulkan pada sync berikutnya; saklar Is Active-nya tidak diubah. Arti akhiran `H` pada kodenya (`SHOP20H`) tidak ada di dokumentasi, jadi coba satu transaksi kecil dulu.

Cek nickname sebelum bayar tetap lewat VIP Reseller, juga untuk game yang dikirim lewat AidiPay: pengecekannya mengikuti nama layanan (Mobile Legends, Free Fire, PUBG Mobile, Valorant, Point Blank, Genshin Impact, Honkai Star Rail), jadi kunci VIP harus tetap terisi. Layanan berzona harus memakai dua isian.

Saldo yang terpakai adalah saldo di AidiPay, jadi toko tidak bisa menolak pesanan sebelum dibayar kalau saldo itu habis: pesanan dicoba ulang, dan admin diberi tahu setelah batas retry.

## Provider per kategori

Diatur di Admin > **Provider per kategori** (`/admin/provider-kategori`): tiap kategori punya provider utama dan cadangan (atau tanpa cadangan).

| Kategori | Utama | Cadangan |
|---|---|---|
| Game dan voucher, sosmed, aplikasi premium dan lainnya | VIP Reseller | tidak ada |
| Pulsa, paket data, token PLN, e-wallet | AidiPay | VIP Reseller |
| Tagihan (tidak bisa diatur) | AidiPay | tidak ada |

- Toko menampilkan produk provider utama. Produk cadangan hanya tampil bila utamanya tidak punya produk yang bisa dibeli untuk kategori itu di layanan tersebut, atau sebagai pengganti produk yang sama persis yang sedang tutup.
- Cadangan pesanan hanya pasangan barang yang sama, dan tidak pernah beda operator.
- Provider di luar utama dan cadangan tidak dijual dan tidak dipakai.
- Provider utama yang dimatikan atau belum diatur digantikan cadangannya. Dashboard admin memberi peringatan, juga bila saldo provider utama di bawah Rp50.000.
- Pesanan yang sudah dikirim diselesaikan provider asalnya. Harga mengikuti produk yang dipakai, aturan margin tidak berubah.

**Pasangan otomatis.** Setiap sync PPOB AidiPay memasangkan produk VIP dengan produk AidiPay yang sama: hanya pulsa, token PLN dan e-wallet dengan operator dan nominal yang sama persis. Cara menulisnya boleh beda: `SALDO SHOPEE PAY 100K` dan `SHOPEE PAY 100.000` adalah barang yang sama. Ejaan merek disamakan dulu (`Shopee Pay`, `SHOPEEPAY` dan `shopee-pay` sama). Pasangan yang sudah kamu isi tidak diubah. Paket data, game dan pulsa transfer tidak dipasangkan otomatis. Pemasangan hanya berjalan dengan kunci AidiPay produksi (bukan sandbox) dan selama provider `aidipay` aktif.

**Pasangan game.** Game dipasangkan bila kedua produk ada di layanan game yang sama, brand-nya sama dengan layanan itu (bukan varian wilayah), dan namanya hanya memuat nama game, satu jumlah dan satu satuan ("4.680 Coins", "4680 Coin", "ZEPETO 4680 Coins (4680 + 0)"). Bonus, wilayah, voucher, PROMO dan nama lain tidak dipasangkan. Game berzona dari AidiPay tetap ditahan sampai dinyalakan per layanan.

**Provider dimatikan.** Produk provider yang dimatikan di Admin > Provider disembunyikan dari toko (halaman, API, daftar harga, tagihan), kecuali punya pasangan di provider yang aktif. Pesanan tidak pernah dikirim ke provider yang dimatikan: pesanan lunas yang belum terkirim dipindah ke pasangannya, atau diulang beberapa kali lalu ditandai gagal. Kiriman yang hasilnya belum diketahui tetap ditanyakan ke provider yang sama.

**Satu barang tampil sekali.** Produk AidiPay dengan operator dan nominal yang sama dengan produk VIP di layanan itu tidak ditampilkan terpisah, juga sebelum dipasangkan.

**Layanan beda ejaan.** "Buat otomatis dari produk" memakai layanan yang sudah ada walau ejaannya lain. Yang terlanjur dobel (misalnya "Shopee Pay" dan "ShopeePay") digabung lewat Admin > Service > **Gabungkan layanan sejenis**; layanan yang lebih sering dilihat atau lebih dulu dibuat yang dipertahankan, dan bisa dibatalkan dengan **Pisahkan lagi**.

**Pasang manual.** Admin > Product: pada produk yang dijual, isi **Provider cadangan** dan **SKU cadangan** (kode produk yang sama di provider lain; AidiPay diawali `AP-`). Cukup di salah satu dari dua produk, yaitu yang tampil di toko; hubungkan hanya satu ke layanan.

**Urutan.** Ditentukan oleh **Provider per kategori**. **Prioritas provider** di produk mengalahkannya; angka Urutan di menu Provider tidak dipakai lagi.

**Pengalihan otomatis** terjadi paling banyak sekali per pesanan, dan hanya bila provider pertama pasti menolak (saldo kurang, produk ditolak, status gagal). Kalau hasilnya belum jelas (pending, timeout, error server), pesanan ditunggu dan **tidak pernah** dikirim otomatis ke provider lain, supaya pembeli tidak terisi dua kali. Cadangan dilewati bila produknya tidak aktif, provider-nya dimatikan, modalnya lebih mahal dari harga jual, atau AidiPay masih sandbox. Kalau saldo VIP tidak cukup saat memesan dan cadangannya AidiPay, pesanan langsung lewat AidiPay.

**Kabar terlambat.** Callback atau cek status dari provider yang sudah ditinggalkan tidak mengubah pesanan. Kalau AidiPay melaporkan sukses untuk pesanan yang sudah dipindah, admin diberi tahu (`RC GANDA`) supaya riwayat kedua provider dicek.

### Ganti provider manual

Di detail transaksi (web `/admin/transaction/{order}` dan aplikasi admin), pesanan yang gagal punya tombol **Ganti provider**: pesanan dikirim lewat pasangannya di provider lain dengan nomor tujuan yang sama. Bisa dipakai bolak-balik.

- Langsung bisa bila provider lama pasti menolak atau pesanan belum terkirim.
- Butuh centang penegasan dan password akun bila jawaban provider lama belum diketahui (`VIP_CHECK`, pernah tak terjawab) atau pesanan ditandai gagal manual. Cek riwayat provider lama dulu.
- Tidak bisa untuk pesanan yang sedang dikirim atau sudah diterima provider (ubah statusnya jadi Gagal dulu kalau memang gagal), sukses, sudah direfund, terisi sebagian, tagihan pascabayar, sosmed, atau tanpa pasangan.

Tercatat di audit log dan riwayat transaksi (`app/services/toko/alihkan.go`).

## Saldo

Admin > Profil Aplikasi dan aplikasi admin menampilkan **Saldo VIP-Reseller** dan **Saldo AidiPay** terpisah, disamakan otomatis tiap 10 menit. Notifikasi HP "saldo menipis" dan "saldo bertambah" berlaku untuk keduanya (batas yang sama, di `/admin/notifikasi-hp`); untuk AidiPay hanya selama provider-nya aktif. Bentuk jawaban cek saldo AidiPay tidak ada di dokumentasinya, jadi perlu dicek di sandbox.

## Belum didukung

- Sosmed: tetap lewat VIP Reseller.
- Cek nickname game lewat AidiPay (cek nickname toko tetap lewat VIP, dan GoPay Games dipakai lebih dulu untuk game yang ada di sana).
- Transfer e-wallet nominal bebas lewat PPOB AidiPay (dokumentasinya tidak menjelaskan cara mengirim nominalnya).
- Gerai retail dan kartu kredit lewat AidiPay (kartu internasional tetap lewat Midtrans).

## Kalau callback tidak masuk

Di dashboard AidiPay, buka detail transaksinya dan lihat riwayat callback:

- **Tidak ada percobaan:** Callback URL project belum diisi atau salah project/mode.
- **401:** `AIDIPAY_WEBHOOK_SECRET` kosong atau tidak sama dengan Webhook Secret project itu. Di log server: `AidiPay callback: tanda tangan salah`.
- **404 atau 419:** Callback URL salah. Isinya harus `https://DOMAIN/api/webhook/aidipay`.

**Dijawab 200 tapi pesanan tetap pending:** cari `AidiPay callback` di log server.

- `pesanan AidiPay tidak ditemukan`: referensi callback tidak cocok dengan pesanan mana pun.
- `cek status AidiPay belum membenarkan`: callback PAID, tetapi API cek status menjawab lain; `dilunasi` menunjukkan apakah pesanan tetap dilunasi.

**Bayar selain QRIS gagal dengan HTTP 502:** AidiPay yang gagal menjawab. Di log cari `AidiPay menolak pembayaran` (kode HTTP dan isi jawabannya). Pastikan channel-nya aktif di project AidiPay lalu tekan sync metode bayar. GoPay tidak ada di daftar channel e-wallet dokumentasi AidiPay.

Untuk menyelamatkan pesanan yang sudah dibayar, tekan **Resend Callback** di detail transaksi AidiPay (pesanan yang sudah kedaluwarsa ikut dibuka lagi).

Callback bertanda tangan benar selalu dijawab 200, termasuk yang bukan pesanan toko (misalnya isi saldo). Setelah dibetulkan, kirim ulang callback dari dashboard AidiPay.

## Belum diuji ke AidiPay asli

Integrasi ditulis dari dokumentasi dan diuji dengan server tiruan. Coba dulu di sandbox (simulator: https://member.aidipay.com/demo): bayar VA, QRIS dan e-wallet, satu pulsa, satu cek tagihan PDAM/BPJS, dan satu game. Yang paling perlu dicek:

- bentuk callback (dokumentasi menulis dua bentuk, keduanya diterima) dan tanda tangan callback PPOB (dua cara diterima);
- cek status QRIS dan e-wallet;
- format nomor tujuan game.
