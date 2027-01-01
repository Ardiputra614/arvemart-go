# ARVEMART (ARVES GO)

Produk ARVESTAR: footer toko menulis "by ARVESTAR" di belakang nama aplikasi (Admin > Profil Aplikasi).

ARVEMART dibangun ulang dengan [ARVES GO](https://github.com/Ardiputra614/arves-go): satu aplikasi Go yang merender HTML di server, menggantikan aplikasi Next.js `arvemart-nextjs`. Tujuannya situs lebih cepat dan ringan dengan SEO yang tetap bagus.

- **Database sama:** tabel dan kolom sama dengan `arvemart-nextjs`, jadi database lama (MySQL, MariaDB atau PostgreSQL) langsung terbaca tanpa pindah data. Akun dan password lama tetap bisa dipakai.
- **URL sama:** halaman memakai alamat yang sama (`/login`, `/register`, `/verify?token=`, `/reset-password?token=`, `/profile`, dan seterusnya).
- **Terasa seperti aplikasi:** pindah halaman toko tanpa muat ulang, dengan garis loading (`{{arves_navigate}}` ARVES GO, di `resources/views/layouts/app.html`). Server tetap mengirim HTML lengkap. Checkout, login dan form `POST` lain, blog serta admin tetap dimuat penuh.
- **SEO:** setiap halaman dirender di server dengan title, description, canonical dan Open Graph; ada `/sitemap.xml` dan `/robots.txt`. Halaman akun diberi `noindex`.

Status: **tahap 1–5 selesai (akun, toko, admin, blog dan konten, laporan ARVE Agent, audit sampai rilis)**. Lihat [docs/MIGRASI.md](docs/MIGRASI.md) untuk peta fitur dan tahapan, [docs/PARITAS.md](docs/PARITAS.md) untuk peta setiap halaman/API/fitur Next, [docs/RILIS.md](docs/RILIS.md) untuk langkah deploy dan daftar periksa go-live, [docs/PERFORMA.md](docs/PERFORMA.md) untuk hasil ukur.

## Tampilan toko

- Warna mengikuti logo (biru tua, cyan, kuning): token `--color-*` di `resources/css/app.css`. Admin dan blog memakai tema terang sendiri.
- Beranda: banner tampil utuh (tidak dipotong), kartu Populer ringkas, tab kategori, dan kartu layanan 3 kolom di HP. "Tampilkan lainnya" menambah kartu di bawah tanpa memuat ulang halaman, jadi layar tidak bergerak. HP punya menu bawah (Topup, Cari, Cek Transaksi, Akun), jadi ikon Cari dan menu di kanan atas disembunyikan (kecuali di halaman pesan, yang tidak punya menu bawah); History dan Logout ada di halaman Profil.
- Ulasan per layanan: pembeli dengan pesanan berhasil bisa memberi bintang 1-5 dan ulasan (maks. 500 huruf) dari halaman detail pesanan, sekali per pesanan, dengan nama disamarkan. Tampil di halaman layanan (desktop di bawah Keterangan, HP paling bawah). Admin → Ulasan hanya bisa menyembunyikan. Tabel baru `service_reviews` dibuat oleh migrasi.
- Banner (Admin → Banner) tampil di beranda; tanpa banner dipakai `public/banner-bawaan.jpg`. Halaman layanan menampilkan banner milik layanan itu (diupload di Admin → Service) utuh dan tajam; tanpa banner, latarnya polos.
- Pilih Nominal memakai tab per nama game dari provider. Bila satu layanan berisi wilayah yang tertulis di nama itu, misalnya "(Indonesia)" dan "(Global)", nominal tampil berurutan dengan judul wilayah dan tombol loncat ke tiap wilayah; kelompok tanpa wilayah tetap memakai namanya sendiri (wilayah tidak ditebak). Pass dan keanggotaan (dikenali dari nama produk) dipisah dengan judul "Item Spesial". Kartu nominal berisi nama, harga, tanda "Otomatis", dan ikon item (diamond, UC, dan sejenisnya) bila admin mengunggahnya di kolom Ikon pada service; tanpa ikon tidak ada gambar, dan logo game tidak dipakai di kartu. Setelah nominal dipilih, bilah bawah dan Konfirmasi Pembayaran menampilkan keterangan produk dari katalog provider, dipotong 2 baris dengan tombol "Selengkapnya" (kolom Description, bisa diubah di admin; isi "-" untuk menyembunyikannya). Sinkronisasi mengisi keterangan yang masih kosong dan tidak menimpa yang sudah ada.
- Nomor WhatsApp pembeli dipilih dengan kode negara (bawaan Indonesia +62, bisa dicari). Angka 0 di depan dan kode negara yang diketik ulang dibuang, diperiksa lagi di server; nomor Indonesia tersimpan 62812..., nomor luar negeri +60....
- Di HP, deskripsi layanan ada di tab Keterangan, dan catatan layanan (misalnya "pastikan nomor benar") tampil di bawah isian akun.
- Layanan tanpa logo tampil sebagai kotak berwarna berisi inisial (unggah logo di Admin → Services). Kartu "Populer" hanya muncul bila ada layanan yang ditandai populer.
- Link CSS/JS berisi versi isi file (`?v=…`, dari ARVES GO), jadi tampilan baru langsung terpakai setelah deploy. Di HP, bilah "Pesan Sekarang" muncul setelah nominal dipilih.
- Nama produk yang panjang dipotong tiga baris di daftar, dan tampil utuh begitu dipilih.
- Bila satu layanan berisi beberapa jenis produk dari provider (misalnya pulsa dan paket data), nominalnya dikelompokkan dengan judul per jenis. Kategori VIP dan AidiPay untuk barang sejenis disamakan dulu (misalnya "Umum" dan "E-Money"), jadi tidak ada tab per provider.

## Menjalankan

Butuh Go 1.26 atau lebih baru dan CLI `arves`:

```bash
go install github.com/Ardiputra614/arves-go/cmd/arves@main
cp .env.example .env          # isi DB_CONNECTION dan DB_DSN
arves key:generate
arves migrate                 # aman di database lama: hanya membuat yang belum ada (serve juga menjalankannya)
arves serve                   # http://localhost:8080
```

`arves build` membuat satu file binary (tampilan dan CSS ikut di dalamnya, sekitar 21 MB) untuk server.

## Tes

```bash
go test ./...                 # memakai SQLite di memori, tidak menyentuh database di .env
```

Tes yang sama bisa dijalankan di database asli yang **kosong dan khusus tes** (semua tabel dihapus dan dibuat ulang per tes):

```bash
TEST_DB_CONNECTION=postgres TEST_DB_DSN="postgres://user:pass@localhost:5432/arvemart_test?sslmode=disable" go test -p 1 .
TEST_DB_CONNECTION=mysql TEST_DB_DSN="user:pass@tcp(127.0.0.1:3306)/arvemart_test?parseTime=true" go test -p 1 .
```

CI menjalankan `go vet`, `gofmt`, `govulncheck`, semua tes dengan `-race`, lalu migrasi dan tes paket utama di PostgreSQL 16 asli, termasuk skenario database lama yang tabelnya sudah ada. MySQL/MariaDB tetap didukung aplikasi tetapi tidak lagi diuji di CI; kalau mau memakainya, jalankan dulu perintah `TEST_DB_CONNECTION=mysql` di atas.

Tes `-race` dibagi ke 5 job yang jalan bersamaan lewat `scripts/tes-bagian.sh`; tes baru otomatis masuk ke salah satu bagian. Untuk mengulang satu bagian yang gagal di komputer sendiri: `bash scripts/tes-bagian.sh 2 5`.

Alat audit:

```bash
go test -run XXX -bench Page -benchmem .                       # benchmark beranda dan halaman layanan (docs/PERFORMA.md)
python3 scripts/paritas.py ../arvemart-nextjs                  # buat ulang docs/PARITAS.md
python3 scripts/uji-skema-lama.py ../arvemart-nextjs mysql "<dsn>" "<perintah sql>"   # migrasi di skema lama Next (lihat isi skrip)
```

## Struktur

| Folder | Isi |
|---|---|
| `routes/web.go` | URL akun dan beranda |
| `routes/admin.go` | URL admin: halaman `/admin/...`, API `/api/admin/...` (hanya superadmin) dan `/uploads/...` |
| `app/controllers/admin/` | admin: tabel sederhana lewat ARVES Panel (`panel.go`); halaman lain satu logika per aksi untuk form HTML dan API JSON, upload gambar, audit log |
| `app/sanitasi/` | satu-satunya jalan menampilkan HTML (lewat `htmlclean` ARVES GO, ditambah kelas CSS TipTap) untuk artikel, cerita, kebijakan dan FAQ yang ditulis admin |
| `app/services/cloudinary/` | klien upload/hapus Cloudinary (signed upload, tanpa SDK) |
| `app/services/gambar/` | simpan gambar di Cloudflare R2 dan perintah `gambar:r2` (docs/R2.md) |
| `public/js/admin.js` | JavaScript admin: konfirmasi hapus, filter otomatis, editor artikel |
| `routes/aplikasi.go` | API aplikasi Android admin `/api/app` |
| `app/services/push` | notifikasi HP lewat Firebase |
| `routes/toko.go` | URL toko: halaman layanan, riwayat, cek transaksi, API publik `/api/...`, webhook, `/realtime`; webhook tanpa sesi/CSRF lewat `app.Stateless`; POST API publik (cek tagihan, cek PLN, buat pesanan, cek voucher) wajib token CSRF dari halaman toko; gzip, garis miring akhir dan subdomain blog di `Bungkus` |
| `app/controllers/` | halaman: beranda, daftar/masuk/verifikasi/reset password, profil, toko (`toko_*.go`, `webhook.go`) |
| `app/services/toko/` | logika toko yang juga dipakai admin: checkout, voucher, margin, sync produk, sync saldo, proses topup dan retry, realtime |
| `app/services/payment/` | gateway pembayaran Tripay, Midtrans, iPaymu dan AidiPay, semuanya di belakang satu `payment.Gateway` (dulu paket `payment` ARVES GO, sekarang milik aplikasi ini) |
| `app/services/toko/gateway.go` | penghubung antara toko dan `app/services/payment` |
| `app/services/vip/`, `wa/` | klien VIP Reseller, isi pesan WhatsApp (dikirim lewat paket `wagateway` ARVES GO) dan Telegram |
| `public/js/toko.js` | JavaScript kecil tanpa framework (pencarian, form pesanan, status realtime, salin, hitung mundur); dipasang ulang setiap pindah halaman |
| `app/models/` | model tabel lama (`users`, `email_verifieds`, `password_resets`, `profil_aplikasis`) |
| `database/migrations/sql/` | skema dasar MySQL dan PostgreSQL, disalin dari `arvemart-nextjs` |
| `resources/views/` | tampilan HTML |
| `resources/css/app.css` | sumber Tailwind CSS (dibangun tanpa Node oleh `arves`) |
| `app/cachedata/` | cache tampilan di memori (profil, kategori, layanan, metode bayar, banner, produk per layanan), dibuang saat admin mengubah data dan setelah sync |
| `audit_*_test.go` | tes serangan, ketahanan, SEO dan performa dari tahap audit |
| `lambat_test.go`, [docs/PERFORMA.md](docs/PERFORMA.md) | jumlah perintah database pada simpan massal, dan cara mengatasi database yang jauh |

## Logo dan ikon

- Ikon (favicon, apple-touch, PWA di `public/manifest.json`, sidebar admin) memakai tanda "A" ARVEMART di `public/favicon.ico` dan `public/icons/`.
- Logo lengkap (tanda + tulisan) ada di halaman login (`public/icons/logo.png`) dan gambar pratinjau saat beranda dibagikan (`public/icons/og.jpg`).
- Logo di header toko (juga dipakai aplikasi admin) diatur di **Admin → Profil Aplikasi → Upload logo baru**. Tulisannya putih, jadi unggah versi berlatar gelap.

## Akun

- Daftar: nama, email, nomor HP, password (8 sampai 72 karakter). Link verifikasi dikirim lewat email dan berlaku 1 jam.
- Masuk hanya setelah email terverifikasi dan akun aktif. Peran `user` atau `superadmin` sama seperti sebelumnya.
- Lupa password: link reset berlaku 1 jam dan hanya sekali pakai.
- Email reset dan verifikasi dikirim paling cepat satu per akun per 2 menit, dari alamat IP mana pun.
- Mengganti email atau password (di `/admin/profile` dan `PUT /api/me`) wajib mengisi password saat ini.
- Tebakan password dibatasi per akun (`auth.NewGuard` ARVES GO), selain 10 percobaan per menit per alamat IP. Dalam 15 menit satu akun menerima paling banyak 5 password salah dari satu jaringan dan 50 dari semua jaringan. Pemilik akun tidak terkunci: browser yang pernah berhasil masuk punya hitungan sendiri (cookie `arves_known`, 180 hari), dan reset password lewat email langsung membuka jalan masuk. Halaman yang meminta password lagi (ganti password, 2FA) menerima 5 kali salah per pengguna. Hitungan disimpan di memori, jadi mulai dari nol saat aplikasi restart.
- Sesi memakai cookie terenkripsi ARVES GO. Cookie login lama (JWT) tidak terbaca, jadi pengguna perlu masuk sekali lagi setelah pindah.
- **Verifikasi dua langkah (2FA) admin:** nyalakan di `/admin/keamanan` (pindai QR dengan aplikasi authenticator, simpan 8 kode cadangan). Setelah itu login meminta kode setelah password. Dashboard mengingatkan admin yang belum menyalakannya. Lima kode salah berturut-turut membuat kode akun itu ditolak 15 menit. HP dan kode cadangan hilang? Jalankan `./arvemart admin:2fa-mati --email EMAIL` di server.
- Perangkat yang masuk dicatat di tabel `user_sessions`: logout berlaku di server, ganti password mengeluarkan perangkat lain, reset password mengeluarkan semuanya, dan akun yang dinonaktifkan atau dihapus langsung keluar.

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
- **Isi dari editor aman:** HTML artikel, halaman cerita dan kebijakan disaring (`app/sanitasi`): hanya tag teks, link, gambar dan tabel yang lolos; `script`, `iframe`, `on...=`, `style` dan URL `javascript:` dibuang. Perataan teks dan ukuran gambar dari TipTap diubah menjadi kelas CSS (`resources/css/konten.css`).
- **Komentar:** hanya yang disetujui (`is_approved`) yang tampil. Seperti Next, komentar biasa langsung tampil; komentar dengan lebih dari 2 link menunggu moderasi admin. Anti spam: field jebakan (honeypot), isi sama ditolak 1 jam, maksimal 5 kiriman per 10 menit per IP. Email komentator tidak pernah ditampilkan.
- **Rating:** satu IP satu rating per artikel/cerita; rating berikutnya mengganti yang lama. `avg_rating` dan `rating_count` cerita ikut diperbarui.
- **Pembaca:** `blog_views` dan `view_count` bertambah sekali per IP per 24 jam (halaman, `GET /api/blog/articles/{slug}` dan `POST /api/blog/views` memakai aturan yang sama). Crawler tidak dihitung.
- **SEO:** title dari `meta_title` dan description dari `meta_desc` bila ada, canonical, `og:image` sampul, `og:type=article`, JSON-LD `BlogPosting`/`Article` dan `BreadcrumbList`; FAQ dengan JSON-LD `FAQPage`; kontak dengan `Organization`. Hasil pencarian diberi `noindex`. Untuk sitemap: `konten.BlogSitemapURLs(ctx, app.DB, app.Config.URL)` dan `konten.HalamanSitemapURLs(app.Config.URL)`.
- **Gambar:** halaman konten mengizinkan gambar dari `https:` di CSP (sampul dan gambar artikel ada di Cloudinary).
- **AdSense:** halaman blog publik (daftar, artikel, cerita) memuat skrip AdSense dengan ID di `public/ads.txt`; halaman pesan, pembayaran, akun dan admin tidak. CSP halaman blog dilonggarkan untuk itu (skrip dan gaya inline, sumber `https:`). Ganti dengan `ADSENSE_CLIENT`, atau `off` untuk mematikan. Iklan tampil setelah situs disetujui AdSense dan Iklan otomatis dinyalakan di akun AdSense.
- **Iklan lain (opsional):** isi `BLOG_ADS_SCRIPT` dengan alamat `invoke.js` Adsterra (`https://<host>/<kode>/invoke.js`) untuk menampilkan slot iklan seperti di Next. Saat diisi, CSP halaman blog dilonggarkan untuk skrip dan iframe `https:`; kosong berarti tanpa iklan dan CSP ketat.

API JSON (path dan bentuk sama dengan Next): `GET /api/blog/categories`, `/api/blog/articles`, `/api/blog/articles/{slug}`, `/api/blog/stories`, `/api/blog/stories/{slug}`, `GET|POST /api/blog/comments`, `GET|POST /api/blog/ratings`, `POST /api/blog/views`, `GET /api/faq`, `/api/banners`, `/api/profil-aplikasi` (tanpa `saldo`, `saldo_vip` dan `batas_harga_modal`). POST dari browser wajib membawa header `X-CSRF-Token` dari `<meta name="csrf-token">`.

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
## Toko

- **Halaman:** beranda (banner, populer, kategori, pencarian `?q=`), `/{slug}` (pilih produk, isi nomor tujuan satu/dua input, jumlah Sosmed, cek tagihan tanpa kartu produk untuk layanan yang isinya hanya tagihan ([docs/AIDIPAY.md](docs/AIDIPAY.md)), cek nickname game (Mobile Legends, Free Fire, PUBG Mobile, Valorant, Point Blank, Genshin Impact, Honkai Star Rail lewat VIP Reseller; yang juga ada di GoPay Games (Mobile Legends, Magic Chess, Genshin Impact, Free Fire, PUBG Mobile, Valorant) dicek ke GoPay dulu dengan VIP sebagai cadangan, dan Arena of Valor, Call of Duty Mobile, Honor of Kings serta FC Mobile hanya lewat GoPay; game lain tidak dicek dan tetap bisa dipesan; bila cek gagal pembeli melihat "Nama akun belum bisa dicek, pastikan ID benar" dan jawaban VIP hanya dicatat di log; GoPay Games bukan API resmi untuk toko lain, jadi hasilnya disimpan sehari, paling banyak 30 cek per menit, berhenti 10 menit bila ditolak (429/403) dan 5 menit sesudah tiga kali gagal, tanpa proxy; matikan dengan `GOPAY_GAMES=off`), cek nama PLN (token prabayar lewat Digiflazz, isi `DIGIFLAZZ_USERNAME` dan `DIGIFLAZZ_API_KEY`; tagihan pascabayar lewat VIP), metode bayar dengan biaya, voucher), `/{slug}/pascabayar`, `/cek-transaksi`, `/history` (login), `/history/{orderid}` (detail, QR/VA/kode bayar, status diperbarui sendiri tanpa lencana, perbaiki nomor tujuan, invoice cetak). Halaman layanan masuk sitemap dan punya data terstruktur Product.
- **Pemesanan berurutan:** data tujuan, lalu nominal, metode bayar, data pembeli. Langkah berikutnya redup dan tidak bisa diklik sampai yang sebelumnya terisi benar (pulsa dan paket data operator Indonesia: nomor HP 08, 10 sampai 13 angka; operator luar negeri: angka saja, 7 sampai 15; PLN: nomor sudah dicek). Server tetap memeriksa semuanya.
- **Layanan tanpa produk aktif tidak tampil** di beranda, kategori, pencarian, Populer, daftar harga, sitemap dan `/api/services`. Yang dihitung: produk yang aktif di admin dan di penyedia, tidak gangguan, di bawah batas harga modal, dan penyedianya (atau cadangannya) aktif; tagihan pascabayar lama (`product_pascas`) juga dihitung. `services.is_active` tidak diubah, jadi layanan muncul lagi sendiri (paling lama 1 menit). Halamannya tetap bisa dibuka dan menulis "sedang tidak tersedia", dan di Admin > Services layanan itu diberi tanda "Tidak tampil" (`app/services/toko/tampil.go`).
- **Game berzona dari AidiPay ditahan** sampai satu pesanan uji lewat menu Topup berhasil, lalu dinyalakan per layanan di Admin > Services (lihat `docs/AIDIPAY.md`).
- **Daftar harga** (`/daftar-harga`, tanpa menu; buka lewat alamatnya, juga masuk sitemap): harga jual produk yang bisa dibeli saja, satu kartu lipat per layanan, sama persis dengan yang tampil di halaman pesan. Barang yang sama tampil sekali, yang termurah; kalau habis, berikutnya yang tampil. Barang percobaan dari katalog (nama memuat "test"/"tested" atau "jangan order") tidak dijual. Satu layanan hanya berisi satu jenis: produk sosmed tidak tampil di layanan saldo atau isi ulang bermerek sama, dan "Buat otomatis dari produk" tidak menggabungkannya lagi. Disamakan hanya bila jelas sama ("60 UC", "60 UC (60 + 0)", "60 UC (60 + 0) Instant"; "4680 Coins" dan "4.680 Coin"); voucher, PROMO, membership, wilayah dan bonus lain tetap terpisah. Halaman awal hanya memuat nama layanan; produk satu layanan dimuat saat kartunya dibuka (`/daftar-harga/layanan/{slug}`). Saat mengetik, server memberi paling banyak 8 saran layanan atau produk (`/daftar-harga/saran?q=`), dan memilih saran hanya menampilkan layanan itu. Tanpa JavaScript, `?layanan=slug` membuka satu layanan dan `?q=` mencari. Harga belum termasuk biaya pembayaran. Harga modal dan nama provider tidak ditampilkan. Produk yang dinonaktifkan admin atau di atas batas harga modal tidak ikut. Datanya di-cache paling lama 1 menit; saat habis disusun ulang sekali (permintaan lain menunggu hasil itu) dengan jumlah kueri yang tetap, tidak bertambah dengan jumlah layanan atau produk (`app/controllers/toko_harga.go`, `app/services/toko/memo.go`).
- **Harga dihitung di server** dari produk, metode bayar, biaya layanan dan voucher; harga yang dikirim browser diabaikan.
- **Kuota voucher** dipakai sejak pesanan dibuat dan kembali sendiri bila pesanan tidak dibayar: satu jam sesudah batas bayar lewat (48 jam bila gateway tidak memberi batas), dicek tiap 5 menit. Pesanan yang ditutup lebih awal tetap menahan kuota sampai waktu itu, supaya satu kuota tidak bisa dipakai banyak tagihan. Bila pembayarannya ternyata masuk terlambat, pesanan tetap diproses dengan potongan dan dihitung lagi, tanpa melewati kuota. Pesanan yang sudah dibayar tetapi gagal di provider tetap dihitung terpakai. Pesanan yang dibuat sebelum fitur ini tidak dihitung ulang (`app/services/toko/kuota_voucher.go`).
- **AidiPay (pilihan):** pembayaran VA/QRIS/e-wallet (`PAYMENT_GATEWAY=aidipay`) dan PPOB pulsa, paket data, token PLN, e-wallet, tagihan (PDAM, BPJS, PLN pascabayar, Telkom, lainnya), game (provider `aidipay`, saldo di AidiPay). Sosmed tetap lewat VIP Reseller. Provider diatur per kategori di Admin > Provider per kategori (bawaan: game, sosmed dan aplikasi premium lewat VIP; pulsa, data, token PLN dan e-wallet lewat AidiPay dengan cadangan VIP); pulsa, token PLN dan e-wallet yang sama dipasangkan otomatis. Produk provider yang dimatikan disembunyikan dari toko kecuali punya pasangan di provider yang aktif. Pesanan gagal bisa dipindah provider secara manual dari detail transaksi. Saldo VIP serta AidiPay tampil terpisah. Lihat [docs/AIDIPAY.md](docs/AIDIPAY.md).
- **Pembayaran:** Tripay (bawaan), Midtrans atau iPaymu, dipilih lewat `PAYMENT_GATEWAY` untuk pesanan baru (kosong = Tripay bila kuncinya lengkap, lalu Midtrans, lalu iPaymu). Pembeli luar negeri memilih metode Kartu Kredit/Debit Internasional, yang selalu lewat Midtrans (Snap khusus kartu, 3D Secure, harga rupiah); pesanan lama tetap selesai lewat gateway yang membuatnya (pesanan Tripay dikenali dari `tripay_reference`, Midtrans dari `midtrans_order_id`). Tripay: closed payment sesuai metode pilihan pembeli (VA, QRIS, gerai tampil di halaman toko, e-wallet ke halaman Tripay); callback `POST /api/webhook/tripay` wajib `X-Callback-Signature` yang cocok dan reference milik pesanan, lalu status selalu dicek ulang lewat `transaction/detail`. Lihat docs/TRIPAY.md. iPaymu: VA, QRIS, minimarket, e-wallet lewat redirect; callback `POST /api/webhook/ipaymu` dicek tanda tangannya (jika ada) lalu statusnya selalu ditanyakan ulang ke iPaymu. Midtrans: Core API untuk VA BCA/BNI/BRI/CIMB/Permata, QRIS dan Alfamart/Indomaret (nomor/QR tampil di halaman toko), Snap untuk metode lain; notifikasi `POST /api/webhook/midtrans` wajib bertanda tangan `signature_key` yang cocok, lalu status selalu dicek ulang lewat GET Status Midtrans. Lunas hanya bila `settlement` (atau `capture` + `fraud_status=accept`), order id sama dan nominal sama persis. Lihat docs/MIDTRANS.md.
- **Saldo ditahan saat pesan:** pesanan baru menahan harga modalnya dari saldo VIP (`saldo_vip` dikurangi yang sudah ditahan). Kalau tidak cukup, pembeli ditolak dengan "Stok nominal ini sedang habis" dan alasannya tercatat di log `[CHECKOUT]`. Tahanan lepas sendiri saat pembayaran kedaluwarsa (batas bayar + 15 menit), batal atau gagal, dan menjadi potongan saat diproses. Pesanan lunas yang belum terkirim menahan paling lama 72 jam. `saldo_vip` disamakan otomatis dengan saldo di VIP Reseller tiap 10 menit (tombol sinkron tetap ada, misalnya setelah isi saldo). Potongan pesanan yang belum diterima VIP tetap dipertahankan, sinkron dilewati bila ada pesanan sedang dikirim, dan bila VIP tidak bisa dihubungi angka lama dipakai. Yang sedang ditahan tampil di Admin > Profil Aplikasi (`app/services/toko/tahan.go`).
- **Cut off:** pesanan yang lunas di jam cut off produk ditahan dan dikirim 5 menit setelah selesai. Halaman pesan memperingatkan sebelum bayar (juga 30 menit sebelum mulai). Jamnya ikut katalog VIP; kalau diganti di Admin > Produk, jam itu menjadi manual dan tidak tertimpa sinkron (hapus centang **Jam cut off manual** untuk ikut VIP lagi).
- **Pengiriman:** setelah lunas, job `toko:topup` memotong `saldo_vip`, memesan ke VIP Reseller dan menunggu `POST /api/webhook/vipreseller`. Semua panggilan ke API VIP keluar hanya lewat IPv4, jadi yang didaftarkan di whitelist VIP Reseller adalah IPv4 publik server (cek di server: `curl -4 https://ifconfig.me`). Bila VIP menolak pesanan atau menjawab `error`, pesanan **tidak diulang**: saldo dikembalikan sekali, admin langsung diberi tahu lewat WA/Telegram, lalu admin yang memilih perbaiki nomor dan kirim ulang, Force Retry, atau tandai Gagal lalu refund. Ulang otomatis (60 detik sampai 15 menit, maksimal 5 kali) hanya bila pesanan pasti belum sampai ke VIP. SN/token pesanan sukses diambil dari `data` bila isinya bukan nomor tujuan, selain itu dari `note` (contoh di dokumentasi VIP); bila callback sukses tidak membawanya, status ditanyakan sekali. Order Sosmed mengirim nomor tujuan sebagai `data` (sesuai dokumentasi) dan `data_no`. Perjalanan tiap pesanan tercatat di log tanpa data pembeli: `[BAYAR] pesanan lunas`, `[JOB] pesanan diterima VIP`, `[JOB] pengiriman ke VIP diulang` atau `ditunda` (dengan kode dan alasan), serta `VIP-Reseller webhook masuk` dan `diproses`. Di ARVEDEPLOY, biarkan `LOG_CHANNEL` kosong: dengan `daily`, log ditulis ke `storage/logs/` dan tidak tampil di panel.
- **Jadwal** (berjalan di proses web, atau terpisah dengan `SCHEDULE_IN_WEB=false` + `arves schedule:work`): retry tiap menit, kedaluwarsa pembayaran tiap menit, cek status VIP tiap 5 menit, sinkron saldo VIP tiap 10 menit, cek ulang pembayaran Tripay, Midtrans dan AidiPay yang masih pending tiap 5 menit, sync produk tiap 10 menit. Kunci jadwal di tabel `schedule_locks` membuat tiap jadwal hanya jalan di satu server.
- **WhatsApp:** lewat wa-gateway (`WA_GATEWAY_URL`, `WA_GATEWAY_KEY`), isi pesan sama dengan aplikasi lama. Jika env kosong, pesan dilewati dan dicatat di log.
- **Waktu toko WIB:** database menyimpan UTC; jam cut off, waktu kedaluwarsa iPaymu dan tampilan memakai Asia/Jakarta.

Env baru ada di `.env.example` (bagian gateway pembayaran, Tripay, Midtrans, iPaymu, VIP Reseller, wa-gateway, Telegram, antrean dan jadwal).

## Admin

Masuk dengan akun `superadmin` lalu buka `/admin` (pengguna lain dan tamu ditolak: halaman dialihkan, API menjawab 401/403). Semua halaman admin `noindex` dan tidak di-cache.

- **Kategori:** nama hanya ditolak bila dipakai kategori lain yang belum dihapus; nama yang tidak diubah selalu bisa disimpan (misalnya saat menonaktifkan).
- **Menu** sama dengan Next: Dashboard (statistik, transaksi terbaru, laporan CSV per tanggal), Profil Aplikasi (logo, kebijakan, saldo VIP), Produk (filter, edit, prioritas, sync dari VIP), Margin (per kategori toko, aturan lanjutan per kategori VIP, hapus aturan kosong, hitung ulang harga), Layanan, Kategori, Provider, Metode Pembayaran, Pengguna, Transaksi (filter, detail, perbaiki data tujuan), Monitor Provider (job tertunda, retry, force retry), Top Up (transaksi cash admin), Voucher, Banner, FAQ, WhatsApp, Blog (artikel, kategori, komentar, story dan halamannya), Edit Profil.
- **Margin:** di **Margin → Margin per Kategori**, pilih kategori toko (Pulsa, Games, Umum, PLN, E-Money, Sosial Media, dst.), jenis Rupiah atau Persen, isi nilainya, lalu **Simpan**. Harga langsung dihitung ulang. Pilihan **Default** mengatur margin `*`. Produk ikut kategori toko layanannya (`products.slug` = `services.slug` → `services.category_id`); produk baru hasil sync dan produk yang baru dipindah layanan ikut aturan yang sama. Urutan yang dipakai:
  1. margin kategori toko produk itu;
  2. kalau tidak ada: margin kategori VIP (**Aturan Lanjutan**, misalnya "Free Fire");
  3. kalau tidak ada: margin default `*`;
  4. kalau tidak ada juga: harga jual = modal (halaman Margin menampilkan jumlahnya di **Produk Seharga Modal**).

  Aturan bernilai 0 dianggap belum diisi dan dilewati, jadi tidak menutupi aturan di bawahnya; tombol **Hapus aturan kosong** membuang semuanya sekaligus. Aturan kategori toko disimpan di `product_margins` dengan category `toko:<id kategori>` (tanpa migrasi), jadi tetap berlaku saat kategori diganti nama. Produk yang belum masuk layanan memakai langkah 2 sampai 4.
- **Produk per layanan:** halaman toko `/{slug}` menampilkan produk yang slug-nya sama dengan slug layanan, sedangkan produk hasil sync memakai slug nama produknya, jadi layanan baru masih kosong. Alurnya: buat layanan di **Service**, lalu (otomatis terbuka, atau tombol **Produk**) centang produk yang cocok dan **Masukkan terpilih**. **Keluarkan** mengembalikan slug ke nama produk. Sync berikutnya memasukkan nominal baru ke layanan yang sama bila produk sejenis (tipe, kategori, brand, jenis) semuanya ada di satu layanan.
- **Layanan otomatis:** di **Service**, tombol **Buat otomatis dari produk** membuat satu layanan per brand (sosmed tanpa brand: per platform) beserta kategorinya, lalu memasukkan produknya. Varian katalog game seperti "Mobile Legends A" disatukan ke layanan "Mobile Legends". Isian nomor tujuan diisi menurut jenisnya: game yang dikenal dapat satu input (Free Fire: Player ID) atau dua input (Mobile Legends: User ID + Zone ID, Genshin Impact/Honkai Star Rail/Zenless Zone Zero: UID + Server, Ragnarok, LifeAfter, Tower of Fantasy: User ID + Server), game lain dua input bila keterangan produk katalog menyebut zone/server. Deskripsi, cara top up dan catatan dasar juga diisi. Kategori ditebak dari jenis produk, termasuk brand operator (Telkomsel, Indosat, XL, Axis, Tri, Smartfren, by.U) walau kategori katalognya "Umum": Pulsa, Paket Data, E-Money, Games, PLN, Sosial Media; kategori admin yang namanya mirip (misalnya "Pulsa & Data", "E-Wallet") dipakai lebih dulu. Layanan baru langsung aktif; logo, deskripsi dan isian lain bisa diubah lewat **Edit**. Aman diulang: layanan yang ada tidak diubah, produk yang sudah di layanan atau slug-nya diatur admin tidak dipindah, layanan yang sudah dihapus tidak dibuat lagi. Ejaan brand antar provider disamakan ("Shopee Pay" dan "SHOPEEPAY" satu layanan).
- **Gabungkan layanan sejenis:** tombol di **Service** muncul bila ada layanan yang terpisah per wilayah (misalnya "PUBG Mobile (ID)" dan "PUBG Mobile (GLOBAL)") atau hanya beda ejaan (misalnya "Shopee Pay" dan "ShopeePay"; cukup jumlah isiannya sama, kategori dan label isian ikut layanan tujuan). Semuanya menjadi satu layanan; pembeli memilih wilayah dari judul di halaman pesan. Yang berpindah hanya layanan milik produk: kode produk, harga, pesanan lama dan ulasan tetap, dan link lama diarahkan ke layanan barunya. Layanan yang isian akunnya atau kategori tokonya berbeda, atau kategori produknya tidak menyebut wilayahnya, dilewati dan disebut alasannya. Tombol **Pisahkan lagi** mengembalikan seperti semula.
- **Rapikan layanan otomatis:** tombol di **Service** untuk layanan yang sudah ada. Hanya mengisi bagian yang belum diatur admin: format nomor tujuan bila masih satu input dengan label dan placeholder bawaan, deskripsi/cara top up/catatan yang masih kosong, dan kategori bila layanan ada di kategori umum ("Umum", "Lainnya") atau kategorinya terhapus. Isian yang sudah diubah admin tidak disentuh. Pesan hasilnya menyebut layanan yang diubah.
- **Isian khusus:** TV (K-Vision, Orange TV, Nex Parabola) memakai "ID Pelanggan"; aplikasi premium (Netflix, iQIYI, Canva, dan sejenisnya) "Email atau Nomor WhatsApp"; voucher (Google Play, Razer Gold, Alfamart) "Nomor HP Penerima" (`app/services/toko/isian_khusus.go`). Tekan **Rapikan layanan otomatis** sekali supaya layanan lama ikut berubah.
- **Nomor tujuan:** spasi dibuang, kecuali di Riot ID (berisi `#`); nomor HP pulsa, paket data dan e-money berawalan `+62`/`62` disimpan sebagai `08`. Pulsa operator luar negeri (tipe `pulsa-internasional`, misalnya XOX, StarHub, Sun Telecom) menerima nomor negara tujuan.
- **Batas harga modal:** Admin > Profil Aplikasi > **Harga modal maksimal produk**. Produk dengan harga modal (`products.price`) di atas angka itu tidak tampil dan tidak bisa dipesan, juga lewat API. 0 berarti tanpa batas. Tagihan pascabayar tidak kena; produk sosmed dibandingkan per satuan.
- **Prioritas tampil layanan:** kolom **Prioritas tampil** di form Service (`services.display_priority`, 0 sampai 9999). Angka lebih besar tampil lebih dulu di daftar kategori beranda, daftar populer dan `/api/services`; 0 memakai urutan lama (terbaru dulu, populer menurut jumlah dilihat). Contoh: supaya Mobile Legends tampil pertama di Games, isi prioritasnya 10 dan biarkan yang lain 0.
- **WA ke pembeli hanya tiga jenis:** menunggu pembayaran, topup berhasil, dan gagal karena nomor/isian tujuan keliru. Yang ketiga hanya kalau provider menolak (`VIP_FAILED`, `VIP_ERR`, `AP_FAILED`, juga bila alasannya menyusul lewat callback AidiPay) dengan alasan yang menyebut tujuan keliru (aturan `AsksBuyer` di `app/services/wa/wa.go`), sekali per pesanan, tanpa pesan asli provider. Kalimatnya mengikuti jenis produk (game: ID dan server; pulsa, data, e-wallet: nomor HP; PLN: nomor meter/ID pelanggan; lainnya: data tujuan) dan memuat isian pembeli. Sebab internal, "hubungi admin", transaksi duplikat, tanpa alasan, atau tidak jelas hanya ke admin. Sosmed yang terisi sebagian dicatat tanpa WA. Untuk pesanan lain yang ditolak provider, admin bisa menekan **WA pembeli: cek nomor** di detail transaksi (web atau aplikasi admin, `POST /api/app/transaksi/{id}/wa-cek-nomor`): pesan netral yang sama, sekali per pesanan, tanpa menyebut refund, tercatat di riwayat.
- **Perbaiki data lalu proses ulang:** di detail transaksi (web `/admin/transaction/{order}` dan aplikasi admin), User ID, Server/Zone ID atau nomor HP yang salah bisa diganti lalu dikirim lagi. Hanya untuk pesanan lunas yang pasti tidak diterima atau tidak diselesaikan provider (`VIP_FAILED`, `VIP_ERR`, `AP_FAILED`, `VIP_ERROR`, `INSUFF`, `NOPROF`, `CUTOFF`, kode lama 54/02). Ditolak untuk pesanan sukses, sedang dikirim, sudah diterima VIP (`VIP_PENDIN`), belum diketahui (`VIP_CHECK`), terisi sebagian, dan pascabayar. Saldo yang sudah dikembalikan dipotong lagi. **Force Retry** pada pesanan yang sudah diterima VIP hanya mengecek statusnya, tidak mengirim ulang. Aturannya ada di `app/services/toko/edit.go`.
- **Ganti provider:** pesanan gagal bisa dikirim lewat provider lain (VIP Reseller ↔ AidiPay) dari detail transaksi web atau aplikasi admin. Lihat [docs/AIDIPAY.md](docs/AIDIPAY.md#ganti-provider-manual).
- **Ubah status manual:** di detail transaksi (web dan aplikasi admin). Status pembayaran tidak bisa diketik; **Cek ulang pembayaran** menanyakan gateway (Tripay, Midtrans, atau iPaymu dengan nomor transaksinya) dan pesanan yang lunas langsung diproses. Status pesanan lunas yang masih tertahan bisa ditetapkan **Berhasil** (boleh isi serial number, pembeli dikabari lewat WA) atau **Gagal** (uang pembeli tidak dikembalikan otomatis), wajib alasan dan password akun admin (tebakan dibatasi). Siapa, kapan dan alasannya tercatat di audit log dan tampil di detail transaksi (`app/services/toko/manual.go`).
- **Pesan WhatsApp menunggu pembayaran:** tautannya ke halaman pesanan `APP_URL/history/{order_id}` (tanpa login), bukan langsung ke gateway. Di sana ada QR, nomor VA, kode bayar, atau tombol **Bayar Sekarang**.
- **Pesan WhatsApp sukses:** nama toko (Profil Aplikasi) di atas judul, lalu tautan riwayat pembelian `APP_URL/history/{order_id}`. Tautannya terbuka tanpa login; dari perangkat lain nomor tujuan disamarkan dan SN tidak ditampilkan.
- **Akun penulis blog:** token yang bisa dicabut untuk orang atau AI yang menulis blog. Hanya membuat draf, tanpa akses transaksi, saldo atau pengguna. Cara pakai di [docs/PENULIS.md](docs/PENULIS.md). Draf disetujui, diubah atau dihapus di web admin atau di aplikasi admin (API `/api/app/blog/...`).
- **Harga jual wajib diisi:** produk berharga jual 0 tidak bisa dipesan pembeli (tagihan pascabayar dikecualikan karena harganya dari cek tagihan).
- **Sudah direfund:** pesanan lunas yang berstatus Gagal bisa ditandai uangnya sudah dikembalikan (web dan aplikasi admin), wajib keterangan dan password. Tombol ini hanya menandai, tidak mengirim uang. Pesanannya keluar dari Perlu aksi, tidak bisa diproses ulang, dan tercatat di audit log (kolom `transactions.refunded_at`).
- **Nomor tujuan dua input:** form toko, topup admin dan perbaiki nomor memakai `toko.JoinCustomerNo`. Produk Game Feature disimpan "User ID (Zone)" lalu dikirim ke VIP sebagai `data_no` dan `data_zone` terpisah (`toko.SplitZone`, juga membaca format lama topup admin "ID|Zone"); produk prepaid tetap digabung tanpa pemisah.
- **Metode bayar Tripay:** di **Payment Method**, tombol **Samakan dengan Tripay** mengambil channel dan biaya dari akun Tripay (lihat [docs/TRIPAY.md](docs/TRIPAY.md)).
- **ARVES Panel** dipakai untuk Kategori, FAQ, Provider, Voucher, Ulasan dan Kategori blog (`app/controllers/admin/panel.go`): cari, urutkan, ekspor CSV, dan pulihkan data terhapus. Menu dan kepala halamannya sama dengan halaman admin lain (`resources/views/panel/app.html`, `public/panel-admin.css`, potongan `components/admin-side.html` dan `admin-head.html`).
- **API JSON** di `/api/admin/...` memakai path, method dan bentuk JSON yang sama dengan `arvemart-nextjs`. Dari browser yang sudah login, kirim header `X-CSRF-Token`.
- **Sync produk dan hitung ulang margin** memanggil logika toko yang sama dengan jadwal (`app/services/toko`).
- **Upload gambar** (JPG, PNG, WebP, GIF, maksimal 5 MB; SVG ditolak) ke Cloudflare R2 bila `R2_*` diisi ([docs/R2.md](docs/R2.md)); kalau tidak, ke Cloudinary bila `CLOUDINARY_*` diisi, gambar lama dihapus lewat `public_id`. Semua unggahan masuk ke folder `arvemart/...` (mis. `arvemart/services/2026/12`), supaya tidak tercampur web lain di akun yang sama; ganti lewat `CLOUDINARY_FOLDER`. Gambar lama tidak dipindah otomatis (pakai `gambar:r2` untuk memindahkan ke R2). Tanpa R2 dan Cloudinary, gambar disimpan di `UPLOAD_DIR` (bawaan `storage/uploads`) dan dilayani di `/uploads/...`; di Docker pakai Cloudinary atau pasang volume yang bisa ditulis di `/app/storage`.
- **Gambar ringan:** setiap JPG, PNG atau WebP yang diupload diperkecil jadi WebP (sekitar 2x ukuran di layar, kualitas 82, transparansi tetap; lewat paket `picture` ARVES GO). Untuk gambar yang sudah terlanjur diupload: Admin > Profil Aplikasi > **Ringankan gambar lama** (berjalan satu per satu di belakang layar; muat ulang halaman untuk melihat kemajuan). Tombol ini **menimpa file aslinya**: nama dan folder tetap sama (file `.png` atau `.jpg` jadi berisi WebP, dan disajikan dengan Content-Type menurut isinya), di R2 atau di `UPLOAD_DIR`, dan aslinya tidak bisa dikembalikan. Karena itu tekan **Unduh salinan semua file** dulu: satu zip berisi semua file di bucket R2 dan di `UPLOAD_DIR` (termasuk yang diunggah langsung ke R2 dan belum dipakai di web), dengan nama yang sama. Bila satu nama ada di dua tempat dengan isi beda, versi server masuk folder `versi-server/`. Yang gagal disalin ditulis di `GAGAL.txt` di dalam zip. Gambar yang masih di Cloudinary tidak ikut. File hanya ditimpa bila hasilnya utuh dan lebih kecil; WebP yang sudah seukuran kotaknya hanya ditimpa bila hemat minimal 20%, jadi menekan lagi tidak menurunkan mutu. Gambar yang dulu diperkecil ke folder `ringan/` ikut dipindahkan ke alamat aslinya (file di `ringan/` setelah itu tidak dipakai lagi, boleh dihapus). Browser yang pernah membuka gambar bisa masih memakai versi lama sampai 30 hari. Gambar yang hanya ada di dalam isi artikel tidak disentuh.
- **Banner halaman pesan:** Admin > Service > Edit, kolom "Banner halaman pesan" (disarankan 1600 x 500). Tanpa banner, halaman pesan memakai latar polos.
- **Ukuran gambar di toko:** logo dan banner Cloudinary diminta dengan transformasi di path URL (`f_auto,q_auto` dan lebar sesuai tempatnya, lihat `app/controllers/gambar.go`; di view: `{{gambar .Logo 400}}`), sehingga HP tidak mengunduh file asli. Gambar lokal, SVG dan URL lain dipakai apa adanya. Bila akun Cloudinary menyalakan *Strict transformations*, izinkan transformasi itu.
- **Harga custom top up admin:** di **Top Up** (web dan aplikasi admin) ada isian opsional **Harga custom**. Kosong berarti harga produk. Kalau diisi, angka itu menjadi harga jual seluruh pesanan (belum termasuk biaya aplikasi), dan total, voucher serta untung dihitung darinya; boleh ditulis `15000` atau `15.000`. Harga di bawah modal boleh (untung menjadi minus, dan provider cadangan yang modalnya lebih mahal dari harga itu tidak dipakai), kecuali bayar tagihan: minimal sebesar biaya tagihannya. Toko tidak pernah menerima harga dari pembeli. Audit log mencatat harga jualnya.
- **Audit log:** aksi penting (pengguna, sync produk, margin, profil aplikasi, force retry, top up cash, dll.) dicatat di tabel `audit_logs` beserta IP dan user agent.
- **Artikel dan kebijakan:** HTML disimpan apa adanya, ditampilkan setelah dibersihkan (`app/sanitasi`: tanpa script, iframe, event handler, style inline, link `javascript:` atau `//host`; link ke situs lain diberi `nofollow`).
- **WhatsApp:** memakai wa-gateway (`WA_GATEWAY_URL`, `WA_GATEWAY_KEY`): status, QR, kode pairing, logout, kirim pesan tes dan daftar pesan terakhir. Satu gateway = satu nomor.

## Aplikasi Android admin

APK-nya ada di repo terpisah [arvemart-admin-app](https://github.com/Ardiputra614/arvemart-admin-app). Aplikasi itu memakai API `/api/app`: beranda (pesanan, omzet, grafik 7 hari, saldo VIP dan AidiPay), laporan per periode dan unduh CSV, harga (nilai margin per kategori; aturan kategori toko tampil sebagai "Toko: …"), transaksi dan aksinya (proses ulang, perbaiki data tujuan, ganti provider, konfirmasi nomor transaksi provider, cek ulang pembayaran, ubah status), produk (aktif/nonaktif, sinkron), top up tunai dan notifikasi.

- `POST /api/app/login` `{email, password, kode, perangkat}`: hanya superadmin aktif; dibatasi per IP dan per akun seperti login web; akun ber-2FA wajib mengirim kode. Jawabannya token ARVES GO berscope `admin`, berlaku 90 hari.
- Rute lain hanya menerima `Authorization: Bearer <token>` (cookie sesi ditolak) dan sengaja sempit: tidak ada pengguna, metode bayar atau profil.
- `GET /api/app/laporan?dari=YYYY-MM-DD&sampai=YYYY-MM-DD` (maksimal 1 tahun) berisi total dan rincian per hari; `/api/app/laporan/csv` dengan parameter sama mengunduh CSV yang sama dengan dasbor web.
- `GET /api/app/margin` dan `POST /api/app/margin/{id}` `{margin_type, nominal_margin, percentage_margin}`: hanya nilai margin yang bisa diubah, harga jual langsung dihitung ulang.
- Token dicabut saat logout, ganti atau reset password, 2FA dinyalakan atau dimatikan, peran/status akun diubah, atau lewat `/admin/keamanan` → **Cabut**.
- `GET /api/app/topup/{slug}` menyertakan `check` (`nickname`, `pln` atau kosong) dan `check_zone`. `POST /api/app/topup/{slug}/cek` `{field1, field2}` menjawab `{success, name, region}` (nickname game lewat VIP, nama PLN lewat Digiflazz bila diatur; untuk PLN `region` berisi golongan daya).
- `POST /api/app/transaksi/{id}/status` `{status: success|failed, alasan, password, serial_number}` dan `POST /api/app/transaksi/{id}/cek-bayar` `{ipaymu_trx}`; `GET /api/app/transaksi/{id}` menyertakan `manual` (yang boleh dilakukan).
- `POST /api/app/topup/{slug}` memakai `request_id`, jadi kirim ulang tidak membuat order kedua. `custom_price` (opsional) adalah harga jual pilihan admin; `GET /api/app/topup/{slug}` menyertakan `custom_price: true` sebagai tanda server mendukungnya.

### Notifikasi HP (Firebase)

Di `/admin/notifikasi-hp` unggah `google-services.json` (aplikasi Android dengan nama paket `id.arve.arvemart_admin`) dan berkas service account dari Firebase console, lalu isi batas saldo. Kredensial disimpan terenkripsi dengan `APP_KEY` dan tidak bisa diunduh lagi; APK tidak perlu dibangun ulang. Server memeriksa kejadian tiap menit (jadwal `push:kirim`): pesanan baru dibayar, pesanan gagal/perlu dicek, saldo VIP atau AidiPay menipis dan bertambah. Tiap jenis bisa dimatikan di aplikasi, dan HP yang keluar atau dicabut tidak dikirimi lagi.

Migrasi yang belum jalan (misalnya tabel `api_tokens` dan `push_*`) dijalankan otomatis saat server start, karena `DB_MIGRATE_ON_START` bawaannya `true`. Isi `DB_MIGRATE_ON_START=false` bila migrasi dijalankan sendiri dengan `./arvemart migrate`.

Env baru tahap 3 (opsional): `CLOUDINARY_CLOUD_NAME`, `CLOUDINARY_API_KEY`, `CLOUDINARY_API_SECRET` (nama sama dengan Next), `CLOUDINARY_FOLDER` (bawaan `arvemart`) dan `UPLOAD_DIR`.
