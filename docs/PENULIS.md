# Akun penulis blog (untuk orang atau AI)

Akun penulis hanya bisa membuat dan mengubah **draf** artikelnya sendiri. Ia tidak bisa membuka transaksi, saldo, pengguna atau halaman admin, dan tidak bisa menerbitkan.

## Membuat dan mencabut

1. Masuk sebagai admin, buka **Blog > Akun penulis (AI)** (`/admin/blog/penulis`).
2. Isi nama penulis (tampil sebagai penulis artikel) dan password akun kamu, tekan **Buat token**.
3. Salin token yang tampil. Token hanya ditampilkan sekali; server hanya menyimpan hash-nya. Berlaku 1 tahun.
4. Untuk menghentikan akses, tekan **Cabut**. Token mati seketika; artikelnya tetap ada.

## Memakai

Semua permintaan membawa `Authorization: Bearer <token>` dan JSON.

| Permintaan | Guna |
| --- | --- |
| `GET /api/penulis/kategori` | Kategori yang bisa dipakai |
| `GET /api/penulis/artikel` | Daftar artikel milik penulis ini |
| `GET /api/penulis/artikel/{id}` | Isi satu artikel miliknya |
| `POST /api/penulis/artikel` | Draf baru |
| `PUT /api/penulis/artikel/{id}` | Ubah draf (ditolak bila sudah terbit) |

Isian: `title` (wajib), `content` (HTML, wajib), `category_id` (wajib), `excerpt`, `meta_title`, `meta_desc`, `cover_image` (URL `https://`). HTML dibersihkan dari skrip sebelum disimpan. Batas 60 permintaan per menit.

```bash
curl -X POST "$APP_URL/api/penulis/artikel" \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"title":"Cara top up","category_id":1,"content":"<p>Isi artikel</p>"}'
```

## Menerbitkan

Draf muncul di **Blog > Artikel** dengan status Draft. Baca dulu, lalu terbitkan dari sana.

## Menyetujui draf dari HP

Aplikasi admin ARVEMART (menu **Akun > Blog**) menampilkan draf, isinya, dan tombol **Terbitkan**. Di sana admin juga bisa menulis, mengubah, mengembalikan ke draf, dan menghapus artikel serta cerita. Token penulis tidak bisa dipakai di aplikasi admin, jadi draf tidak terbit tanpa admin.
