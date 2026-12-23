# Performa

Semua angka di sini hasil ukur nyata dengan benchmark Go terpisah (bukan tes biasa), di mesin audit: 4 vCPU Intel Xeon 2.1 GHz, Go 1.27.5, Linux. Database SQLite di memori, `APP_ENV=production` (template di-cache seperti di server). Di MySQL/PostgreSQL lewat jaringan waktu kueri lebih besar, sehingga cache di bawah justru lebih berpengaruh.

Data uji (`seedRealistic` di `audit_perf_test.go`): 6 kategori, 50 layanan, 2000 produk (40 per layanan), 10 metode bayar, 3 banner.

```bash
go test -run XXX -bench 'Page' -benchmem -benchtime 3s .
```

## Waktu render per permintaan

| Halaman | Sebelum audit | Sesudah audit | Ukuran HTML | Gzip |
|---|---|---|---|---|
| Beranda `/` | 1,58 ms, 365 KB alokasi, 4.727 alokasi | 0,62–0,68 ms, 243–277 KB, 2.895 alokasi | 25 KB | 4,5 KB |
| Halaman layanan `/layanan-01` (40 produk) | 3,15 ms, 733 KB, 12.385 alokasi | 1,33–1,53 ms, 510 KB, 7.028 alokasi | 54 KB | 8,3 KB |
| Halaman layanan dengan gzip | – | 1,61–1,82 ms | – | – |

Yang menurunkan waktu: cache tampilan (`app/cachedata`) untuk profil toko, kategori, layanan populer, daftar layanan beranda, banner, metode bayar dan daftar produk per layanan. Sisa waktu hampir seluruhnya render template.

## Jumlah kueri per halaman (setelah cache terisi)

Diuji `TestNoNPlusOneOnMainPages`: tidak ada kueri yang berulang di satu halaman (N+1).

| Halaman | Kueri tanpa cache (diukur) | Batas di tes |
|---|---|---|
| `/` | 9 | 8 (dengan cache: 0–1) |
| `/{slug}` layanan | 6 | 8 (dengan cache: 0) |
| `/api/services` | 3 | 4 |
| `/blog` | 5 | 10 |
| `/cek-transaksi` | 2 | 6 |
| `/sitemap.xml` | 6 | 8 |
| `/api/products/{slug}` | 1 | 2 |

## Index baru

Migrasi `2026_12_21_000001_index_kueri_utama` (hanya menambah index, dilewati bila sudah ada):

| Index | Untuk |
|---|---|
| `idx_products_slug` | daftar produk di setiap halaman layanan (sebelumnya membaca seluruh tabel produk) |
| `idx_transactions_provider_trx_id` | setiap callback VIP Reseller |
| `idx_transactions_next_retry_at` | jadwal retry tiap menit |
| `idx_transactions_created_at` | transaksi terbaru di `/cek-transaksi` |

## Ukuran aset

| Aset | Mentah | Gzip level 1 (`gzip -1`, sama dengan server) |
|---|---|---|
| `app.css` (Tailwind, sudah diperkecil) | 110 KB | 20 KB |
| `toko.js` | 24 KB | 8 KB |
| `arves.js` | 4 KB | 1,8 KB |
| `admin.js` (hanya admin) | 5 KB | 2,3 KB |

Kompresi gzip aktif untuk HTML, CSS, JS, JSON, XML dan SVG di atas 1 KB (`routes/kompres.go`); matikan dengan `COMPRESS=false` bila reverse proxy sudah mengompres. Gambar katalog memakai `loading="lazy"` dan ukuran tetap (atau wadah berukuran tetap) supaya tata letak tidak bergeser.

Gambar Cloudinary diminta sesuai ukuran tampil (`app/controllers/gambar.go`: kartu layanan 400 px, logo populer 112 px, banner 1280x720). Sebelumnya file asli yang dikirim, karena parameter `?f_auto,...` di akhir URL tidak dikenali Cloudinary.

## Cache tampilan

- Disimpan di memori proses selama paling lama 1 menit (`cachedata.TTL`).
- Dibuang seluruhnya setiap kali admin mengubah data (semua permintaan non-GET di `/admin` dan `/api/admin` lewat `admin.Guard`) dan setelah sync produk. Diuji `TestAdminChangeBustsPageCache`.
- Bila ada beberapa proses web, proses lain melihat perubahan paling lambat 1 menit.
- Harga saat checkout, saldo dan biaya aplikasi untuk checkout selalu dibaca langsung dari database.
