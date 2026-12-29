# AGENTS.md

Aturan untuk agen AI dan developer di proyek Arvemart Go (ARVES GO).

<!-- arves:start (bagian ini diperbarui oleh `arves agents:update`; tulis catatanmu di bawah) -->
## Perintah
- `arves serve` menjalankan app dan restart otomatis saat file berubah.
- Generator: `arves make:controller Nama`, `make:model Nama -m`, `make:migration nama`, `make:seeder`, `make:middleware`, `make:request`, `make:job`, `make:mail`, `make:notification`, `make:event`, `make:channel`, `make:view folder/nama`, `make:component`, `make:auth`.
- Database: `arves migrate`, `migrate:rollback`, `migrate:status`, `migrate:fresh --seed` (hanya lokal), `db:seed`, `model:prune`.
- Lainnya: `arves route:list`, `queue:work`, `queue:failed`, `queue:retry all`, `schedule:list`, `log:tail`, `explain ARV-...`, `context`, `check`.
- `arves test` (atau `go test ./...`) sebelum commit.
- File bawaan terhapus? `arves doctor --fix` atau `arves file:restore AGENTS.md`.

## Struktur
- `routes/` daftar rute; `Web(app)` atau `API(app)` menerima app supaya controller bisa memakai `app.DB`, `app.Mailer`, `app.Hub`. Beri nama dengan `.Name("products.show")` dan buat link dengan `route` di view.
- `app/controllers/` handler `func(c *web.Context) error`.
- `app/models/` model database (`database.Model`, tag `db` dan `rel`).
- `resources/views/` halaman, `layouts/`, `components/`.
- `public/` CSS, JS dan gambar di `/assets`.
- `resources/css/app.css` sumber Tailwind CSS (warna dan font merek di blok `@theme`); `arves serve` dan `arves build` menulis `public/app.css` darinya, jadi jangan ubah `public/app.css` langsung. Pakai kelas utilitas Tailwind di view.
- `database/migrations/` dan `database/seeders/`.

## Aturan kode
- Kode sederhana: nama jelas, fungsi pendek.
- Jangan menulis SQL dengan menggabung teks dari input pengguna; pakai `database.For[T](db).Where(...)`.
- Muat relasi dengan `.With(...)`, jangan query di dalam loop.
- Keamanan API: rute yang mengubah atau menampilkan data pribadi wajib pakai `auth.Required` (dan `RequireScopes` untuk token); cek dengan `arves route:list --open`. Token API selalu diberi `TTL`.
- Error yang dibalikkan handler otomatis tampil rapi (3 baris saat debug). Arti kode error: `arves explain ARV-DB-004`.

## Dokumen proyek
Baca dulu sebelum mengubah fitur atau tampilan:
- `docs/MIDTRANS.md`
- `docs/MIGRASI.md`
- `docs/PARITAS.md`
- `docs/PENULIS.md`
- `docs/PERFORMA.md`
- `docs/R2.md`
- `docs/RILIS.md`
- `docs/TRIPAY.md`
- `docs/ai/README.md`
<!-- arves:end -->

## Catatan proyek
- Halaman toko berpindah tanpa muat ulang (`{{arves_navigate}}`): di `public/js/toko.js` pasang per halaman lewat `pasang()` dan hentikan timer/SSE lewat `saatPergi()`; listener `document` cukup sekali. Jangan taruh `<script>` di body view toko (halaman itu jadi dimuat penuh).
- Ini ARVEMART versi ARVES GO, pengganti repo `arvemart-nextjs`. Peta fitur dan tahapan ada di docs/MIGRASI.md.
- Tabel dan kolom harus tetap sama dengan database lama. Jangan pakai `s.Create` untuk tabel lama; tambah kolom dengan pengecekan seperti `addColumns` di migrasi skema dasar.
- Pertahankan URL lama (halaman, `/api/...`, webhook). Halaman publik wajib punya `seo.Meta` lengkap; halaman akun dan admin `NoIndex`.
- Render halaman lewat `page()` di app/controllers/page.go supaya layout selalu mendapat `User`, `Profil` dan `SEO`.
- Tidak ada atribusi alat AI di commit, branch atau PR.
- Setiap perubahan ikut memperbarui README dan docs terkait.
- Logika toko (checkout, voucher, margin, sync produk/saldo, topup dan retry) ada di `app/services/toko`; admin memakai fungsi yang sama lewat `toko.Of(app)`, jangan menyalin rumusnya.
- Webhook melewati sesi/CSRF lewat `app.Stateless` di `routes/toko.go`; tambah path webhook baru di sana. POST API publik lain wajib cookie sesi dan token CSRF. Middleware untuk semua permintaan (gzip, garis miring akhir, subdomain blog) ada di `routes.Bungkus` lewat `app.Wrap`. Tes selalu memakai `app.Handler()`. Jadwal di proses web (`app.ScheduleInWeb`) dan `app.OnStop` diatur di `newApp`.
- Toko memakai WIB (`toko.Jakarta`) untuk cut off, kedaluwarsa iPaymu dan tampilan; database tetap UTC.
- Tes tidak boleh memanggil layanan asli: pakai server palsu di `toko_fake_test.go` (`setupToko`).
- Admin ada di `app/controllers/admin` (rute di `routes/admin.go`). Semua rute `/admin` dan `/api/admin` lewat `Guard` (hanya superadmin aktif); `TestAdminRoutesRejectGuestsAndUsers` menyapu semua rute terdaftar, jadi rute admin baru otomatis ikut diuji. Satu logika per aksi (`Op`) dipakai form dan API JSON.
- Notifikasi HP: `app/services/push` memakai paket `packages/fcm` dari ARVES GO. Berkas Firebase hanya lewat unggahan admin (terenkripsi), jangan pernah masuk repo atau log.
- API aplikasi Android (`/api/app`, `routes/aplikasi.go`, `app/controllers/admin/aplikasi.go`): hanya token Bearer (`TokenOnly` + `admin.Guard` + scope `admin`). Tambah rute di sana hanya untuk urusan harian. Kode yang mengganti password, peran atau status akun juga wajib `auth.RevokeTokens`. Bentuk jawaban dipakai repo arvemart-admin-app, jadi jangan diubah tanpa mengubah aplikasinya.
- Tabel admin baru yang sederhana dibuat sebagai `panel.Resource` di `app/controllers/admin/panel.go` (contoh: voucher), bukan halaman sendiri. Urutan dan isi menu ada di `navItems`; panel dan layout admin membacanya dari sana. Aturan isian harus sama dengan API JSON-nya.
- SQL mentah memakai `?` di semua database (tidak perlu Rebind); hitungan lewat `Sum`/`Avg`/`CountBy`, kolom dan index lewat `s.HasColumn`/`s.HasIndex`.
- HTML dari admin (artikel, cerita, kebijakan, FAQ) disimpan apa adanya dan hanya ditampilkan setelah lewat satu pembersih: `app/sanitasi` (`sanitasi.HTML`, di view `aman`; `konten.BersihkanHTML` memanggilnya). Jangan pakai `template.HTML`/`safeHTML` untuk teks lain.
- Database bisa jauh dari server: banyak baris disimpan lewat `UpdateMany`/`CreateMany`, jangan `Update`/`Create` di dalam loop (`lambat_test.go`, docs/PERFORMA.md).
- Tes bisa dijalankan di database asli: `TEST_DB_CONNECTION=postgres TEST_DB_DSN=... go test -p 1 .` (database kosong khusus tes).
- Data tampilan yang sering dibaca lewat `app/cachedata` (`cachedata.Remember`). Perubahan admin otomatis membuang cache (`admin.Guard`); kode lain yang mengubah kategori/layanan/produk/metode bayar/profil/banner di luar admin wajib memanggil `cachedata.Bust()`. Harga checkout selalu dari database, jangan dari cache.
- Gateway pembayaran dan wa-gateway memakai paket resmi ARVES GO `packages/payment` dan `packages/wagateway`. Kekurangan di sana diperbaiki di framework, bukan dengan klien baru di sini; terjemahan statusnya ada di `app/services/toko/gateway.go`. Tanda tangan di tes dihitung sendiri (`tanda_tangan_test.go`).
- Callback iPaymu: lunas hanya dari hasil `Status` di `app/services/payment` (`POST /transaction`), jangan dari isi callback. Midtrans (`PAYMENT_GATEWAY=midtrans`): lunas hanya dari `toko.MidtransVerify` (GET Status), notifikasi wajib `signature_key` cocok; kolom `midtrans_*` lama dipakai, pesanan Midtrans dikenali dari `midtrans_order_id`. Tripay (`PAYMENT_GATEWAY=tripay`): lunas hanya dari `toko.TripayVerify` (`transaction/detail` dengan reference yang dicatat saat checkout), callback wajib `X-Callback-Signature` cocok dan reference milik pesanan; kolom `tripay_*` (migrasi 2026_12_22_000001). Gateway pesanan baru dari `Service.ActiveGateway` (PAYMENT_GATEWAY kosong = Tripay bila kunci lengkap, lalu Midtrans, lalu iPaymu); metode berjenis `kartu_internasional` selalu lewat Midtrans (Snap kartu, Strict) dan disembunyikan lewat `toko.VisibleMethods` bila Midtrans tidak dikonfigurasi. Tampilan membaca lewat `toko.PayVA`, `toko.PayURL`, `toko.PayExpiry`, `toko.QRString`. Perubahan status pesanan yang bisa bersamaan dijaga di klausa WHERE (lihat `settle` di app/controllers/webhook.go).
- Pesanan VIP: `last_error_code` `VIP_CHECK` ditulis sebelum order dikirim dan hanya hilang bila jawabannya jelas. Jangan pernah mengirim ulang pesanan berkode itu tanpa tindakan admin (`toko.ConfirmProvider` atau `ForceRetry`); hanya galat yang pasti belum sampai (`vip.NotSent`) boleh dicoba lagi otomatis.
- Ubah data tujuan dan paksa proses ulang hanya lewat `toko.RetryWithNumber` dan `toko.ForceRetry` (`app/services/toko/edit.go`): keduanya memegang transaksi (`claim`) sebelum memeriksa, dan `toko.EditBlock` menentukan kapan boleh. Jangan menulis `customer_no` atau menghapus `last_error_code` di luar itu.
- Semua rute didaftarkan di dalam grup `routes.Web` yang memasang `auth.Track` dan `auth.Active`. Kode yang mengganti password, peran atau status akun wajib mengeluarkan sesi lama (`logoutOthers`, `endSessions`, `auth.LogoutEverywhere`). Password baru diperiksa `models.PasswordError`.
- 2FA admin memakai `auth.TwoFactorOn`/`CheckTwoFactor` ARVES GO (tabel `user_two_factors`): login di `AuthController.Login`/`Code`, pengaturan di `app/controllers/admin/keamanan.go`. Jalan masuk baru wajib lewat pemeriksaan yang sama, jangan langsung `auth.Login`.
- Setiap tempat yang memeriksa password wajib lewat `Guard` (`auth.Guard`, satu untuk seluruh app, dibuat di `routes/web.go`): `Allow`/`Passed` saat login dan reset, `AllowUser`/`PassedUser` saat pengguna yang sudah masuk mengetik password lagi. Pesannya `controllers.PesanTunggu`. Panggil `Allow` sebelum mencari akun supaya jawaban tidak membocorkan email yang terdaftar.
- Email dikirim lewat `app.MailLater`, bukan `app.Mailer.Send`.
- Tes serangan dan ketahanan ada di `audit_*_test.go`; perbaikan keamanan baru wajib menambah tes yang gagal di kode lama. `docs/PARITAS.md` dibuat ulang dengan `scripts/paritas.py`.
- Nomor tujuan dua input selalu lewat `toko.JoinCustomerNo` (form toko, topup admin, perbaiki nomor) dan dikirim ke VIP lewat `toko.SplitZone`: Game Feature "ID (Zone)" menjadi `data_no` + `data_zone`, prepaid digabung tanpa pemisah. Isian, keterangan dan kategori layanan otomatis ada di `app/services/toko/service_defaults.go` (tombol Buat otomatis dan Rapikan); TV, aplikasi premium dan voucher di `isian_khusus.go`. Produk yang boleh dijual disaring `toko.Sellable` dan `toko.DalamBatasModal` (batas harga modal). Transaksi baru disimpan lewat `simpanDenganTahanan` supaya saldo VIP tertahan (`tahan.go`); `debitSaldo` mengosongkan `saldo_hold_until`.
