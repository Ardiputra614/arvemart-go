# Rilis: pindah dari arvemart-nextjs ke arvemart-go

Panduan ini untuk memindahkan situs ARVEMART yang sedang berjalan (Next.js) ke versi ARVES GO **di database yang sama**. Tabel dan kolom tidak berubah; migrasi hanya menambah yang belum ada (tabel `migrations`, `schedule_locks`, `arves_flags`, `user_sessions`, kolom dari `lib/migrate.ts` yang belum ada, dan empat index). Jadi versi Next tetap bisa dijalankan lagi di database itu (lihat [Kembali ke Next](#kembali-ke-versi-next)).

## 1. Build

```bash
go install github.com/Ardiputra614/arves-go/cmd/arves@main
arves build ./arvemart          # satu binary ~22 MB; tampilan, CSS, JS, favicon dan ads.txt ikut di dalamnya
```

Atau dengan Docker: `docker build -t arvemart .` (lihat `Dockerfile`). Semua perintah di bawah bisa dijalankan dengan binary (`./arvemart migrate`) atau dari kode (`go run . migrate`).

## 2. Env wajib

Salin `.env.example` menjadi `.env`, lalu isi:

| Env | Isi | Dari .env Next |
|---|---|---|
| `APP_ENV` | `production` (`PRODUCTION` juga diterima) | `APP_ENV` |
| `APP_DEBUG` | `false` (wajib; aplikasi menolak menyala di production bila `true`) | – |
| `APP_KEY` | `arves key:generate` (wajib; mengenkripsi sesi; kunci lemah ditolak di production). Simpan, jangan diganti tanpa `APP_PREVIOUS_KEYS` | – (pengganti `SECRET_JWT`) |
| `APP_URL` | `https://arvemart.com` tanpa garis miring di akhir (canonical, sitemap, link email, `notifyUrl` iPaymu) | `APP_URL` / `NEXTAUTH_URL` |
| `APP_PORT` | port lokal di belakang reverse proxy, misalnya `8080` | – |
| `TRUSTED_PROXIES` | IP reverse proxy (bawaan `127.0.0.1/8,::1/128`); wajib benar supaya batas laju dan cek IP webhook VIP memakai IP asli. Prefix di bawah `/8` ditolak di production | – |
| `AUTOBLOCK_LIMIT` | opsional: IP yang terus-menerus ditolak diblokir sementara (misalnya `100`); kosong = mati. Isi hanya setelah `TRUSTED_PROXIES` benar | – |
| `DB_CONNECTION` | `mysql`, `mariadb` atau `postgres` | `DB_DRIVER` |
| `DB_DSN` | MySQL/MariaDB: `user:pass@tcp(host:3306)/arvemart?parseTime=true`; PostgreSQL: `postgres://user:pass@host:5432/arvemart?sslmode=disable`. Zona waktu sesi otomatis UTC. Bila kosong, `DATABASE_URL` dari ARVEDEPLOY dibaca otomatis | `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASS`, `DB_NAME` |
| `PAYMENT_GATEWAY` | kosong = Tripay bila kuncinya lengkap, lalu Midtrans, lalu iPaymu; atau isi `tripay`, `midtrans`, `ipaymu`. Kartu internasional selalu lewat Midtrans | – |
| `TRIPAY_API_KEY`, `TRIPAY_PRIVATE_KEY`, `TRIPAY_MERCHANT_CODE`, `TRIPAY_IS_PRODUCTION` | dari dashboard Tripay; lihat docs/TRIPAY.md. Jalankan `migrate` (kolom `tripay_*`) | – |
| `MIDTRANS_SERVER_KEY`, `MIDTRANS_IS_PRODUCTION` | Server Key dari dashboard Midtrans; lihat docs/MIDTRANS.md | – |
| `IPAYMU_VA`, `IPAYMU_API_KEY` | sama dengan Next. `IPAYMU_SANDBOX` kosong = production saat `APP_ENV=production` | sama |
| `VIP_RESELLER_API_ID`, `VIP_RESELLER_API_KEY`, `VIP_RESELLER_SIGN` (opsional), `VIP_RESELLER_WEBHOOK_IPS`, `VIP_RESELLER_POSTPAID_ENABLED` | sama dengan Next | sama |
| `WA_GATEWAY_URL`, `WA_GATEWAY_KEY`, `WA_ADMIN` | wa-gateway (`https://wa.arvepos.com`) dan kuncinya | `WA_ENGINE_URL` (diganti) |
| `MAIL_DRIVER=smtp`, `MAIL_HOST`, `MAIL_PORT`, `MAIL_USERNAME`, `MAIL_PASSWORD`, `MAIL_FROM` | SMTP email verifikasi dan reset | `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS`/`APP_PASSWORD_GMAIL`, `SYSTEM_EMAIL` |
| `CLOUDINARY_CLOUD_NAME`, `CLOUDINARY_API_KEY`, `CLOUDINARY_API_SECRET` | sama dengan Next | sama |
| `CLOUDINARY_FOLDER` | tidak ada | opsional, bawaan `arvemart` |
| `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_BUCKET` | tidak ada | opsional; gambar di Cloudflare R2, lihat [R2.md](R2.md) |
| `TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_GAGAL`, `TELEGRAM_CHAT_GANGGUAN` | opsional | sama |

Tidak dipakai lagi: `SECRET_KEY`, `SECRET_JWT`, `REDIS_URL`, `COOKIE_DOMAIN`, `NEXT_PUBLIC_*`, `FRONTEND_URL`, `WA_ENGINE_URL`.

Opsional: `DB_MIGRATE_ON_START=false` bila migrasi dijalankan sendiri (bawaan `true`: server menjalankan migrasi yang belum jalan saat start); `COMPRESS=false` bila reverse proxy sudah mengompres; `SCHEDULE_IN_WEB=false` bila jadwal dijalankan sebagai proses terpisah; `LOG_CHANNEL=daily` (log pindah ke `storage/logs/`, jadi jangan dipakai bila log dibaca dari panel ARVEDEPLOY); `BLOG_ADS_SCRIPT`; `ARVE_AGENT_*`.

## 3. Migrasi dan data lama

1. **Backup database** (`mysqldump --single-transaction` atau `pg_dump`).
2. Hentikan aplikasi Next (supaya tidak ada dua aplikasi yang memproses pesanan yang sama).
3. `./arvemart migrate` (atau biarkan server menjalankannya saat start: `DB_MIGRATE_ON_START` bawaan `true`) — aman di database lama: hanya membuat yang belum ada. Diuji di skema buatan `lib/schema.ts`/`lib/schema-pg.ts` dengan `scripts/uji-skema-lama.py`. Index baru dibuat dengan `CREATE INDEX` biasa (InnoDB dan PostgreSQL tetap melayani baca selama pembuatan; untuk tabel `transactions` yang sangat besar jalankan di jam sepi).
4. **Sekali saja, hanya bila data lama ditulis dalam WIB** (Next di MySQL memakai `timezone: "+07:00"`, jadi data MySQL dari Next hampir pasti WIB). Lihat dulu contohnya dengan `./arvemart time:utc --from=+07:00` (tidak mengubah apa pun), lalu jalankan `./arvemart time:utc --from=+07:00 --yes`. Semua tabel digeser ke UTC dalam satu transaksi, jadi kalau gagal di tengah tidak ada yang berubah, dan perintahnya menolak dijalankan dua kali (tabel `arves_flags`). Untuk PostgreSQL periksa dulu satu transaksi yang jamnya diketahui; jalankan hanya bila tersimpan sebagai WIB. Perintah lama `waktu:utc` sudah dihapus; bila pernah dijalankan, `migrate` memindahkan tandanya sehingga `time:utc` menolak menggeser dua kali.
5. Setelah masuk, setiap admin menyalakan verifikasi dua langkah di `/admin/keamanan` dan menyimpan kode cadangannya.
6. Pengguna perlu masuk ulang sekali (cookie JWT lama tidak dipakai). Password lama tetap berlaku.

### Database di Supabase

ARVEMART membuka database langsung lewat `DB_DSN` dan tidak memakai API publik Supabase. Tutup API itu supaya tabel (akun, transaksi) tidak bisa dibaca dengan kunci `anon`:

1. Matikan **Data API**: di dashboard Supabase buka `Integrations` > `Data API` > matikan **Enable Data API**.
2. Sebagai lapis kedua, jalankan di **SQL Editor** (ulangi setelah memindahkan atau memulihkan data):

```sql
do $$
declare t record;
begin
  for t in select tablename from pg_tables where schemaname = 'public' loop
    execute format('alter table public.%I enable row level security', t.tablename);
  end loop;
end $$;
revoke all on all tables in schema public from anon, authenticated;
revoke all on all sequences in schema public from anon, authenticated;
revoke all on all functions in schema public from anon, authenticated;
alter default privileges in schema public revoke all on tables from anon, authenticated;
alter default privileges in schema public revoke all on sequences from anon, authenticated;
alter default privileges in schema public revoke all on functions from anon, authenticated;
```

RLS tanpa aturan tidak mengganggu aplikasi, karena aplikasi masuk sebagai pemilik tabel (user `postgres`). Jangan jalankan ini bila ada aplikasi lain di projek Supabase yang sama yang memakai kunci `anon` atau `authenticated`.

Cek hasilnya (harus 0 dan 0):

```sql
select
  (select count(*) from pg_tables where schemaname = 'public' and not rowsecurity) as tabel_tanpa_rls,
  (select count(*) from information_schema.role_table_grants
    where table_schema = 'public' and grantee in ('anon', 'authenticated')) as hak_anon;
```

## 4. Jadwal dan antrean

- Bawaan: jadwal (retry tiap menit, kedaluwarsa tiap menit, cek status VIP tiap 5 menit, sync produk tiap 10 menit, laporan ARVE Agent) dan antrean topup berjalan **di proses web**. Kunci jadwal di tabel `schedule_locks` membuat tiap jadwal hanya jalan di satu proses.
- Saat berhenti (SIGTERM), aplikasi menunggu order yang sedang dikirim ke VIP sampai tersimpan (paling lama 30 detik) sebelum menutup database. Beri systemd/Docker waktu berhenti minimal 45 detik (`TimeoutStopSec=45`, `stop_grace_period: 45s`).
- Antrean `QUEUE_DRIVER=memory` (bawaan): job yang tertunda hilang saat restart, tetapi setiap transaksi lunas punya `next_retry_at` sehingga jadwal retry tetap memprosesnya. Untuk antrean yang bertahan restart: `QUEUE_DRIVER=database` dan jalankan `./arvemart queue:work` sebagai proses kedua (tanpa itu topup dan email verifikasi/reset tidak terkirim).
- Bila memakai beberapa proses web, cache tampilan per proses bisa telat paling lama 1 menit setelah admin mengubah data.

## 5. Reverse proxy

Contoh Nginx (Caddy serupa):

```nginx
server {
    server_name arvemart.com www.arvemart.com blog.arvemart.com;
    client_max_body_size 6m;            # upload gambar admin maksimal 5 MB
    location /realtime {                # status transaksi (SSE)
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_buffering off;
        proxy_read_timeout 1h;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Host $host;
    }
    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

- `Host` wajib diteruskan: subdomain `blog.*` menampilkan `/blog` seperti `middleware.ts` Next.
- Webhook `POST /api/webhook/ipaymu`, `/api/webhook/tripay`, `/api/webhook/midtrans` dan `/api/webhook/vipreseller` harus sampai tanpa diubah; IP VIP Reseller (178.248.73.218) harus terlihat sebagai IP klien (atur `TRUSTED_PROXIES`).
- HTTPS di proxy. Cookie sesi otomatis `Secure` saat `APP_ENV=production`.

## 6. Health check

- `GET /health` (sama dengan `/healthz`) — proses hidup (tanpa database).
- `GET /readyz` — 200 bila database bisa dihubungi dan semua migrasi sudah jalan, 503 bila tidak (bawaan ARVES GO; juga `/livez`). Pakai ini untuk load balancer/pemantau.

### ARVEDEPLOY

ARVEDEPLOY tidak punya langkah migrate, jadi migrasi jalan saat release baru start, sebelum server menyala, sementara release lama tetap melayani. Pengaturan project:

| Kolom | Isi |
|---|---|
| Health check | `/readyz` (bukan `/healthz`, yang lolos walaupun migrasi belum jalan) |
| Environment | `PORT` dari ARVEDEPLOY otomatis dipakai (lebih dulu daripada `APP_PORT`, jadi baris `APP_PORT=${PORT}` boleh dihapus); `DB_MIGRATE_ON_START` tidak perlu diisi (bawaan `true`) |

Kalau migrasi gagal, proses berhenti dengan galat, health check gagal, dan traffic tetap di release lama; pesan galatnya ada di log aplikasi. Migrasi ARVEMART hanya menambah tabel, kolom dan index, jadi release lama tetap jalan di skema baru. Untuk index baru di tabel `transactions` yang sangat besar, jalankan `./arvemart migrate` dulu di jam sepi, karena health check hanya menunggu sekitar 30 detik.
- Saat dihentikan (SIGTERM dari ARVEDEPLOY atau systemd), server berhenti menerima koneksi baru, menunggu request berjalan paling lama 10 detik, menunggu order yang sedang dikirim paling lama 30 detik, lalu proses keluar. Proses yang masih hidup setelah itu berarti ada yang macet; lihat log aplikasi.

## 7. Daftar periksa sebelum go-live

Kerjakan di server staging dengan database salinan, lalu sekali lagi di production.

- [ ] `./arvemart migrate` dan (bila perlu) `time:utc` sukses; `/readyz` 200.
- [ ] **iPaymu sandbox** (`IPAYMU_SANDBOX=true`): buat pesanan dengan VA, QRIS, minimarket dan e-wallet; bayar di simulator sandbox; pastikan callback masuk dan status menjadi lunas. **Wajib**: cek status sekarang memakai endpoint cek transaksi iPaymu v2 (`POST /transaction`, kode 1/6 = lunas); lihat log `iPaymu callback` bila status tetap pending. Uji juga callback palsu (`curl` dengan `status=berhasil` tanpa membayar) harus tetap pending.
- [ ] Pesanan yang dibiarkan kedaluwarsa lalu dibayar (VA sandbox) dibuka lagi dan dikirim.
- [ ] **Tripay sandbox** (bila `PAYMENT_GATEWAY=tripay`, API key `DEV-...`): ikuti daftar periksa di docs/TRIPAY.md (VA, QRIS, gerai, e-wallet, callback palsu ditolak, kedaluwarsa).
- [ ] **Midtrans sandbox** (bila `PAYMENT_GATEWAY=midtrans`, server key `SB-Mid-server-...`): Notification URL di dashboard sudah `https://DOMAIN/api/webhook/midtrans`; buat pesanan VA BCA, QRIS, Alfamart dan DANA (Snap); bayar lewat simulator sandbox Midtrans; status menjadi lunas dan pesanan terkirim. Notifikasi palsu (`curl` tanpa `signature_key` yang benar) ditolak 401.
- [ ] **VIP Reseller**: IPv4 publik server (`curl -4 https://ifconfig.me`) terdaftar di whitelist VIP (aplikasi memanggil VIP hanya lewat IPv4) dan saldo bisa disinkronkan; satu pesanan nominal kecil sungguhan; callback dari 178.248.73.218 diterima (cek log `VIP-Reseller webhook`), status sukses dan SN tampil; `saldo_vip` berkurang sekali. Sync produk dari admin berhasil; harga jual sesuai margin.
- [ ] **wa-gateway**: admin > WhatsApp terhubung; pesan "pembayaran pending", "topup berhasil" dan notifikasi admin (`WA_ADMIN`) terkirim.
- [ ] **Cloudinary**: upload dan ganti logo/banner di admin; gambar lama terhapus; gambar tampil di halaman publik.
- [ ] **SMTP**: daftar akun baru, email verifikasi masuk dan linknya berlaku; lupa password dan reset berhasil. Link verifikasi yang dikirim aplikasi lama masih berlaku sampai kedaluwarsa.
- [ ] Telegram (bila dipakai): pesan gagal topup masuk.
- [ ] Login dengan akun lama (user dan superadmin), buka `/admin`.
- [ ] Batas tebakan password: salah ketik 5 kali untuk satu akun di jendela penyamaran, percobaan berikutnya menampilkan "Terlalu banyak percobaan", sedangkan dari jaringan lain (misalnya data seluler) akun itu masih bisa masuk. Bila jaringan lain ikut ditolak setelah 5 kali, `TRUSTED_PROXIES` salah dan semua pengunjung terbaca sebagai satu alamat.
- [ ] SEO: `https://arvemart.com/robots.txt` **tidak** berisi `Disallow: /` (hanya terjadi bila `APP_ENV` bukan production), `/sitemap.xml` berisi layanan, blog dan halaman kebijakan; kirim ulang sitemap di Google Search Console. `/ads.txt` dan `/favicon.ico` tersedia.
- [ ] Laporan ARVE Agent (bila dipakai): `./arvemart arve:laporan --tanggal=<kemarin>`.

## 8. Kembali ke versi Next

Database tidak diubah bentuknya, jadi rollback cukup mengganti aplikasi:

1. Hentikan arvemart-go (tunggu sampai berhenti sendiri supaya order yang sedang dikirim tersimpan).
2. **Bila `time:utc` sudah dijalankan**, geser waktu kembali ke WIB sebelum Next jalan: hapus penandanya (`DELETE FROM arves_flags WHERE name = 'utc_times'`), lalu `./arvemart time:utc --from=-07:00 --yes`. Data yang ditulis arvemart-go (UTC) ikut digeser ke WIB, sesuai cara Next membaca MySQL.
3. Jalankan lagi aplikasi Next dengan `.env` lamanya. Tabel tambahan (`migrations`, `schedule_locks`, `arves_flags`, `user_sessions`, `jobs`) dan index baru tidak mengganggu Next dan boleh dibiarkan.
4. Pengguna masuk ulang di Next (cookie sesi ARVES tidak dibaca Next). Gambar yang sudah disimpan di R2 (alamat `/uploads/...`) tidak bisa dibuka Next; unggah ulang atau kembalikan alamat lamanya dari keluaran `gambar:r2`.
5. Pesanan yang dibuat selama arvemart-go berjalan tetap ada di tabel `transactions` yang sama; yang masih `pending`/`processing` diproses job Next seperti biasa.

Selama masa uji coba, simpan backup dari langkah 3 sampai yakin tidak perlu kembali.

## Risiko yang diketahui

- VIP Reseller tidak punya kunci idempotensi. Bila jawaban order tidak diterima (batas waktu, koneksi putus, aplikasi mati di tengah jalan), pesanan ditandai `VIP_CHECK` dan **tidak dikirim ulang otomatis**. Admin mendapat WhatsApp dan Telegram, mengecek riwayat di VIP, lalu di halaman transaksi mengisi nomor transaksi VIP (sudah masuk) atau menekan Force Retry (belum masuk).
- Kode status cek transaksi iPaymu diambil dari dokumentasi API v2; hanya bisa dipastikan dengan sandbox/kunci asli (lihat daftar periksa).
