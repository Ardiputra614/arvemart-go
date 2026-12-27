# Paritas arvemart-nextjs dan arvemart-go

Dibuat oleh `python3 scripts/paritas.py <repo-next>` dari kode kedua repo; catatan tangan di `scripts/paritas-catatan.tsv`. Jangan ubah file ini langsung.

Arti status: **sama** = halaman/rute dengan method dan path yang sama ada di arvemart-go dan perilakunya disamakan (bentuk JSON, pesan, validasi); **sengaja berbeda** = ada padanannya tetapi berbeda demi keamanan atau karena teknologinya diganti (alasan di kolom catatan); **belum** = belum ada padanannya.

Perilaku yang dibandingkan dan diuji (selain keberadaan rute):

- Bentuk JSON (kunci dan tipe: angka DECIMAL sebagai angka, boolean, kolom JSON sebagai objek) untuk API katalog, transaksi, riwayat dan admin: `TestCatalogAPIShapes`, `TestCreateTransactionAPI`, `TestHistoryOnlyOwnAndPublicCheckHidesPrivateData`, tes admin `admin_*_test.go`, `konten_test.go`.
- Pesan galat yang dilihat pengguna (voucher, checkout, retry nomor, kedaluwarsa, validasi admin): `TestVoucherValidateAndUse`, `TestRetryWithNumberAndExpire`, `TestAdminCategoriesFaqVouchersCRUD`, `TestAdminProvidersAndPaymentMethods`.
- Rumus harga, biaya metode (flat/percentage/mixed), biaya aplikasi, margin dan voucher: `TestMarginRulesAndRecalc`, `TestVoucherValidateAndUse`, `TestBuyFromServicePage`.
- Status bawaan transaksi baru (`pending`/`pending`), aturan cut off, retry dan backoff: `TestCutoffRules`, `TestWebhookVIPErrorRetriesThenRefunds`.
- Isi pesan WA (pending, sukses, tujuan keliru, gagal ke admin) dan Telegram: `app/services/wa/wa_test.go`, `TestWebhookIpaymuToVIP`.
- Isi email verifikasi dan reset, hash bcrypt lama: `TestRegisterVerifyLogin`, `TestResetPassword`, `TestLegacyBcryptHash`, `TestOldBcryptHashesCanLogin`.

| Status | Jumlah |
|---|---|
| sama | 180 |
| sengaja berbeda | 34 |
| belum | 0 |
| **total** | 214 |

## Halaman (`app/**/page.*`)

| Next | File Next | Status | Go | Catatan |
|---|---|---|---|---|
| `/` | app/(user)/page.jsx | sama | GET / |  |
| `/admin/banners` | app/admin/banners/page.jsx | sama | GET /admin/banners |  |
| `/admin/blog` | app/admin/blog/page.jsx | sama | GET /admin/blog |  |
| `/admin/blog/articles` | app/admin/blog/articles/page.jsx | sama | GET /admin/blog/articles |  |
| `/admin/blog/categories` | app/admin/blog/categories/page.jsx | sengaja berbeda | GET /admin/blog/categories | Lewat ARVES Panel; tambah data di /create, isian salah dijawab 422. |
| `/admin/blog/comments` | app/admin/blog/comments/page.jsx | sama | GET /admin/blog/comments |  |
| `/admin/blog/stories` | app/admin/blog/stories/page.jsx | sama | GET /admin/blog/stories |  |
| `/admin/categories` | app/admin/categories/page.jsx | sengaja berbeda | GET /admin/categories | Lewat ARVES Panel; tambah data di /create, isian salah dijawab 422. |
| `/admin/dashboard` | app/admin/dashboard/page.jsx | sama | GET /admin/dashboard |  |
| `/admin/faq` | app/admin/faq/page.jsx | sengaja berbeda | GET /admin/faq | Lewat ARVES Panel; tambah data di /create, isian salah dijawab 422. |
| `/admin/margin` | app/admin/margin/page.jsx | sama | GET /admin/margin |  |
| `/admin/monitor` | app/admin/monitor/page.jsx | sama | GET /admin/monitor |  |
| `/admin/payment-method` | app/admin/payment-method/page.jsx | sama | GET /admin/payment-method |  |
| `/admin/products` | app/admin/products/page.jsx | sama | GET /admin/products |  |
| `/admin/profil-aplikasi` | app/admin/profil-aplikasi/page.jsx | sama | GET /admin/profil-aplikasi |  |
| `/admin/profile` | app/admin/profile/page.jsx | sama | GET /admin/profile |  |
| `/admin/providers` | app/admin/providers/page.jsx | sengaja berbeda | GET /admin/providers | Lewat ARVES Panel; tambah data di /create, isian salah dijawab 422. Provider tidak bisa dihapus, hanya dinonaktifkan. |
| `/admin/services` | app/admin/services/page.jsx | sama | GET /admin/services |  |
| `/admin/topup` | app/admin/topup/page.jsx | sama | GET /admin/topup |  |
| `/admin/topup/{slug}` | app/admin/topup/[slug]/page.jsx | sama | GET /admin/topup/{slug} |  |
| `/admin/transaction` | app/admin/transaction/page.jsx | sama | GET /admin/transaction |  |
| `/admin/users` | app/admin/users/page.jsx | sama | GET /admin/users |  |
| `/admin/vouchers` | app/admin/vouchers/page.jsx | sengaja berbeda | GET /admin/vouchers | Lewat ARVES Panel; tambah data di /create, isian salah dijawab 422. |
| `/admin/whatsapp` | app/admin/whatsapp/page.jsx | sengaja berbeda | GET /admin/whatsapp | wa-gateway satu nomor (status, QR, kode pairing, logout, kirim tes); tambah/hapus perangkat WA engine tidak ada. |
| `/blog` | app/blog/page.jsx | sama | GET /blog |  |
| `/blog/story` | app/blog/story/page.jsx | sama | GET /blog/story |  |
| `/blog/story/{slug}` | app/blog/story/[slug]/page.jsx | sama | GET /blog/story/{slug} | Navigasi halaman cerita lewat ?halaman=N (link biasa, terbaca mesin pencari). |
| `/blog/{slug}` | app/blog/[slug]/page.jsx | sama | GET /blog/{slug} |  |
| `/cek-transaksi` | app/(user)/cek-transaksi/page.jsx | sama | GET /cek-transaksi |  |
| `/contact` | app/(user)/contact/page.jsx | sama | GET /contact |  |
| `/faq` | app/(user)/faq/page.jsx | sama | GET /faq |  |
| `/forgot-password` | app/(user)/forgot-password/page.jsx | sama | GET /forgot-password |  |
| `/history` | app/(user)/history/page.jsx | sama | GET /history |  |
| `/history/{orderid}` | app/(user)/history/[orderid]/page.jsx | sama | GET /history/{orderid} | Invoice berupa halaman cetak (/history/{id}/invoice), QR dibuat di server. |
| `/login` | app/(user)/login/page.jsx | sama | GET /login |  |
| `/privacy-policy` | app/(user)/privacy-policy/page.jsx | sama | GET /privacy-policy |  |
| `/profile` | app/(user)/profile/page.jsx | sama | GET /profile |  |
| `/refund-policy` | app/(user)/refund-policy/page.jsx | sama | GET /refund-policy |  |
| `/register` | app/(user)/register/page.jsx | sama | GET /register |  |
| `/reset-password` | app/(user)/reset-password/page.jsx | sama | GET /reset-password |  |
| `/term-condition` | app/(user)/term-condition/page.jsx | sama | GET /term-condition |  |
| `/verify` | app/(user)/verify/page.jsx | sama | GET /verify |  |
| `/verify-email` | app/(user)/verify-email/page.jsx | sama | GET /verify-email |  |
| `/{slug}` | app/(user)/[slug]/page.jsx | sama | GET /{slug} |  |
| `/{slug}/pascabayar` | app/(user)/[slug]/pascabayar/page.jsx | sama | GET /{slug}/pascabayar |  |

## Rute API (`app/api/**/route.ts`, per method)

| Next | File Next | Status | Go | Catatan |
|---|---|---|---|---|
| `GET /api/admin/banners` | app/api/admin/banners/route.ts | sama | GET /api/admin/banners |  |
| `POST /api/admin/banners` | app/api/admin/banners/route.ts | sama | POST /api/admin/banners |  |
| `DELETE /api/admin/banners/{id}` | app/api/admin/banners/[id]/route.ts | sama | DELETE /api/admin/banners/{id} |  |
| `PUT /api/admin/banners/{id}` | app/api/admin/banners/[id]/route.ts | sama | PUT /api/admin/banners/{id} |  |
| `GET /api/admin/blog/articles` | app/api/admin/blog/articles/route.ts | sama | GET /api/admin/blog/articles |  |
| `POST /api/admin/blog/articles` | app/api/admin/blog/articles/route.ts | sama | POST /api/admin/blog/articles |  |
| `DELETE /api/admin/blog/articles/{id}` | app/api/admin/blog/articles/[id]/route.ts | sama | DELETE /api/admin/blog/articles/{id} |  |
| `PUT /api/admin/blog/articles/{id}` | app/api/admin/blog/articles/[id]/route.ts | sama | PUT /api/admin/blog/articles/{id} |  |
| `PATCH /api/admin/blog/articles/{id}/toggle` | app/api/admin/blog/articles/[id]/toggle/route.ts | sama | PATCH /api/admin/blog/articles/{id}/toggle |  |
| `GET /api/admin/blog/categories` | app/api/admin/blog/categories/route.ts | sama | GET /api/admin/blog/categories |  |
| `POST /api/admin/blog/categories` | app/api/admin/blog/categories/route.ts | sama | POST /api/admin/blog/categories |  |
| `DELETE /api/admin/blog/categories/{id}` | app/api/admin/blog/categories/[id]/route.ts | sama | DELETE /api/admin/blog/categories/{id} |  |
| `PUT /api/admin/blog/categories/{id}` | app/api/admin/blog/categories/[id]/route.ts | sama | PUT /api/admin/blog/categories/{id} |  |
| `GET /api/admin/blog/comments` | app/api/admin/blog/comments/route.ts | sama | GET /api/admin/blog/comments |  |
| `DELETE /api/admin/blog/comments/{id}` | app/api/admin/blog/comments/[id]/route.ts | sama | DELETE /api/admin/blog/comments/{id} |  |
| `PATCH /api/admin/blog/comments/{id}/toggle` | app/api/admin/blog/comments/[id]/toggle/route.ts | sama | PATCH /api/admin/blog/comments/{id}/toggle |  |
| `GET /api/admin/blog/stories` | app/api/admin/blog/stories/route.ts | sama | GET /api/admin/blog/stories |  |
| `POST /api/admin/blog/stories` | app/api/admin/blog/stories/route.ts | sama | POST /api/admin/blog/stories |  |
| `DELETE /api/admin/blog/stories/{id}` | app/api/admin/blog/stories/[id]/route.ts | sama | DELETE /api/admin/blog/stories/{id} |  |
| `GET /api/admin/blog/stories/{id}` | app/api/admin/blog/stories/[id]/route.ts | sama | GET /api/admin/blog/stories/{id} |  |
| `PUT /api/admin/blog/stories/{id}` | app/api/admin/blog/stories/[id]/route.ts | sama | PUT /api/admin/blog/stories/{id} |  |
| `GET /api/admin/blog/stories/{id}/pages` | app/api/admin/blog/stories/[id]/pages/route.ts | sama | GET /api/admin/blog/stories/{id}/pages |  |
| `POST /api/admin/blog/stories/{id}/pages` | app/api/admin/blog/stories/[id]/pages/route.ts | sama | POST /api/admin/blog/stories/{id}/pages |  |
| `DELETE /api/admin/blog/stories/{id}/pages/{pageId}` | app/api/admin/blog/stories/[id]/pages/[pageId]/route.ts | sama | DELETE /api/admin/blog/stories/{id}/pages/{pageId} |  |
| `PUT /api/admin/blog/stories/{id}/pages/{pageId}` | app/api/admin/blog/stories/[id]/pages/[pageId]/route.ts | sama | PUT /api/admin/blog/stories/{id}/pages/{pageId} |  |
| `PATCH /api/admin/blog/stories/{id}/toggle` | app/api/admin/blog/stories/[id]/toggle/route.ts | sama | PATCH /api/admin/blog/stories/{id}/toggle |  |
| `POST /api/admin/blog/upload` | app/api/admin/blog/upload/route.ts | sama | POST /api/admin/blog/upload |  |
| `GET /api/admin/categories` | app/api/admin/categories/route.ts | sama | GET /api/admin/categories |  |
| `POST /api/admin/categories` | app/api/admin/categories/route.ts | sama | POST /api/admin/categories |  |
| `DELETE /api/admin/categories/{id}` | app/api/admin/categories/[id]/route.ts | sama | DELETE /api/admin/categories/{id} |  |
| `PUT /api/admin/categories/{id}` | app/api/admin/categories/[id]/route.ts | sama | PUT /api/admin/categories/{id} |  |
| `GET /api/admin/dashboard/recent-transactions` | app/api/admin/dashboard/recent-transactions/route.ts | sama | GET /api/admin/dashboard/recent-transactions |  |
| `GET /api/admin/dashboard/stats` | app/api/admin/dashboard/stats/route.ts | sengaja berbeda | GET /api/admin/dashboard/stats | Omzet menghitung status settlement dan success (Next hanya success sehingga selalu 0). |
| `GET /api/admin/faq` | app/api/admin/faq/route.ts | sama | GET /api/admin/faq |  |
| `POST /api/admin/faq` | app/api/admin/faq/route.ts | sama | POST /api/admin/faq |  |
| `DELETE /api/admin/faq/{id}` | app/api/admin/faq/[id]/route.ts | sama | DELETE /api/admin/faq/{id} |  |
| `PUT /api/admin/faq/{id}` | app/api/admin/faq/[id]/route.ts | sama | PUT /api/admin/faq/{id} |  |
| `GET /api/admin/margins` | app/api/admin/margins/route.ts | sama | GET /api/admin/margins |  |
| `POST /api/admin/margins` | app/api/admin/margins/route.ts | sama | POST /api/admin/margins |  |
| `PUT /api/admin/margins` | app/api/admin/margins/route.ts | sama | PUT /api/admin/margins |  |
| `POST /api/admin/margins/recalc` | app/api/admin/margins/recalc/route.ts | sama | POST /api/admin/margins/recalc |  |
| `DELETE /api/admin/margins/{id}` | app/api/admin/margins/[id]/route.ts | sama | DELETE /api/admin/margins/{id} |  |
| `PUT /api/admin/margins/{id}` | app/api/admin/margins/[id]/route.ts | sama | PUT /api/admin/margins/{id} |  |
| `GET /api/admin/monitor/pending-jobs` | app/api/admin/monitor/pending-jobs/route.ts | sama | GET /api/admin/monitor/pending-jobs |  |
| `GET /api/admin/monitor/retry-jobs` | app/api/admin/monitor/retry-jobs/route.ts | sama | GET /api/admin/monitor/retry-jobs |  |
| `GET /api/admin/monitor/retry-jobs/summary` | app/api/admin/monitor/retry-jobs/summary/route.ts | sama | GET /api/admin/monitor/retry-jobs/summary |  |
| `GET /api/admin/monitor/retry-jobs/{orderId}` | app/api/admin/monitor/retry-jobs/[orderId]/route.ts | sama | GET /api/admin/monitor/retry-jobs/{orderId} |  |
| `POST /api/admin/monitor/retry-jobs/{orderId}/force` | app/api/admin/monitor/retry-jobs/[orderId]/force/route.ts | sama | POST /api/admin/monitor/retry-jobs/{orderId}/force |  |
| `GET /api/admin/payment-method` | app/api/admin/payment-method/route.ts | sama | GET /api/admin/payment-method |  |
| `POST /api/admin/payment-method` | app/api/admin/payment-method/route.ts | sama | POST /api/admin/payment-method |  |
| `DELETE /api/admin/payment-method/{id}` | app/api/admin/payment-method/[id]/route.ts | sama | DELETE /api/admin/payment-method/{id} |  |
| `PUT /api/admin/payment-method/{id}` | app/api/admin/payment-method/[id]/route.ts | sama | PUT /api/admin/payment-method/{id} |  |
| `GET /api/admin/products` | app/api/admin/products/route.ts | sama | GET /api/admin/products |  |
| `POST /api/admin/products` | app/api/admin/products/route.ts | sama | POST /api/admin/products |  |
| `POST /api/admin/products/sync` | app/api/admin/products/sync/route.ts | sama | POST /api/admin/products/sync |  |
| `DELETE /api/admin/products/{id}` | app/api/admin/products/[id]/route.ts | sama | DELETE /api/admin/products/{id} |  |
| `PUT /api/admin/products/{id}` | app/api/admin/products/[id]/route.ts | sama | PUT /api/admin/products/{id} |  |
| `PATCH /api/admin/products/{id}/priority` | app/api/admin/products/[id]/priority/route.ts | sama | PATCH /api/admin/products/{id}/priority |  |
| `GET /api/admin/profil-aplikasi` | app/api/admin/profil-aplikasi/route.ts | sama | GET /api/admin/profil-aplikasi |  |
| `POST /api/admin/profil-aplikasi` | app/api/admin/profil-aplikasi/route.ts | sama | POST /api/admin/profil-aplikasi |  |
| `PUT /api/admin/profil-aplikasi/{id}` | app/api/admin/profil-aplikasi/[id]/route.ts | sama | PUT /api/admin/profil-aplikasi/{id} |  |
| `DELETE /api/admin/provider-categories` | app/api/admin/provider-categories/route.ts | sama | DELETE /api/admin/provider-categories |  |
| `GET /api/admin/provider-categories` | app/api/admin/provider-categories/route.ts | sama | GET /api/admin/provider-categories |  |
| `PATCH /api/admin/provider-categories` | app/api/admin/provider-categories/route.ts | sama | PATCH /api/admin/provider-categories |  |
| `POST /api/admin/provider-categories` | app/api/admin/provider-categories/route.ts | sama | POST /api/admin/provider-categories |  |
| `PUT /api/admin/provider-categories` | app/api/admin/provider-categories/route.ts | sama | PUT /api/admin/provider-categories |  |
| `GET /api/admin/providers` | app/api/admin/providers/route.ts | sama | GET /api/admin/providers |  |
| `POST /api/admin/providers` | app/api/admin/providers/route.ts | sama | POST /api/admin/providers |  |
| `DELETE /api/admin/providers/{id}` | app/api/admin/providers/[id]/route.ts | sama | DELETE /api/admin/providers/{id} |  |
| `PUT /api/admin/providers/{id}` | app/api/admin/providers/[id]/route.ts | sama | PUT /api/admin/providers/{id} |  |
| `PATCH /api/admin/providers/{id}/toggle` | app/api/admin/providers/[id]/toggle/route.ts | sama | PATCH /api/admin/providers/{id}/toggle |  |
| `POST /api/admin/saldo/sync` | app/api/admin/saldo/sync/route.ts | sama | POST /api/admin/saldo/sync |  |
| `POST /api/admin/saldo/sync-vip` | app/api/admin/saldo/sync-vip/route.ts | sama | POST /api/admin/saldo/sync-vip |  |
| `GET /api/admin/services` | app/api/admin/services/route.ts | sama | GET /api/admin/services |  |
| `POST /api/admin/services` | app/api/admin/services/route.ts | sama | POST /api/admin/services |  |
| `DELETE /api/admin/services/{id}` | app/api/admin/services/[id]/route.ts | sama | DELETE /api/admin/services/{id} |  |
| `PATCH /api/admin/services/{id}` | app/api/admin/services/[id]/route.ts | sama | PATCH /api/admin/services/{id} |  |
| `PUT /api/admin/services/{id}` | app/api/admin/services/[id]/route.ts | sama | PUT /api/admin/services/{id} |  |
| `GET /api/admin/transactions` | app/api/admin/transactions/route.ts | sama | GET /api/admin/transactions |  |
| `GET /api/admin/transactions/{id}` | app/api/admin/transactions/[id]/route.ts | sama | GET /api/admin/transactions/{id} |  |
| `POST /api/admin/upload` | app/api/admin/upload/route.ts | sama | POST /api/admin/upload |  |
| `GET /api/admin/users` | app/api/admin/users/route.ts | sama | GET /api/admin/users |  |
| `POST /api/admin/users` | app/api/admin/users/route.ts | sama | POST /api/admin/users |  |
| `DELETE /api/admin/users/{id}` | app/api/admin/users/[id]/route.ts | sama | DELETE /api/admin/users/{id} |  |
| `PUT /api/admin/users/{id}` | app/api/admin/users/[id]/route.ts | sama | PUT /api/admin/users/{id} |  |
| `GET /api/admin/vouchers` | app/api/admin/vouchers/route.ts | sama | GET /api/admin/vouchers |  |
| `POST /api/admin/vouchers` | app/api/admin/vouchers/route.ts | sama | POST /api/admin/vouchers |  |
| `DELETE /api/admin/vouchers/{id}` | app/api/admin/vouchers/[id]/route.ts | sama | DELETE /api/admin/vouchers/{id} |  |
| `PUT /api/admin/vouchers/{id}` | app/api/admin/vouchers/[id]/route.ts | sama | PUT /api/admin/vouchers/{id} |  |
| `GET /api/auth/check-verification` | app/api/auth/check-verification/route.ts | sengaja berbeda | GET /verify-email | Diganti form dan sesi cookie ARVES (POST /login, /register, /forgot-password, /reset-password, /verify-email, /logout); halaman Next yang memanggil API ini sudah diganti halaman server. Link verifikasi/reset lama (/verify?token=, /reset-password?token=) tetap berlaku. JWT lama tidak dipakai: pengguna masuk ulang sekali. |
| `POST /api/auth/forgot-password` | app/api/auth/forgot-password/route.ts | sengaja berbeda | POST /forgot-password | Diganti form dan sesi cookie ARVES (POST /login, /register, /forgot-password, /reset-password, /verify-email, /logout); halaman Next yang memanggil API ini sudah diganti halaman server. Link verifikasi/reset lama (/verify?token=, /reset-password?token=) tetap berlaku. JWT lama tidak dipakai: pengguna masuk ulang sekali. |
| `POST /api/auth/login` | app/api/auth/login/route.ts | sengaja berbeda | POST /login | Diganti form dan sesi cookie ARVES (POST /login, /register, /forgot-password, /reset-password, /verify-email, /logout); halaman Next yang memanggil API ini sudah diganti halaman server. Link verifikasi/reset lama (/verify?token=, /reset-password?token=) tetap berlaku. JWT lama tidak dipakai: pengguna masuk ulang sekali. |
| `POST /api/auth/logout` | app/api/auth/logout/route.ts | sengaja berbeda | POST /logout | Diganti form dan sesi cookie ARVES (POST /login, /register, /forgot-password, /reset-password, /verify-email, /logout); halaman Next yang memanggil API ini sudah diganti halaman server. Link verifikasi/reset lama (/verify?token=, /reset-password?token=) tetap berlaku. JWT lama tidak dipakai: pengguna masuk ulang sekali. |
| `POST /api/auth/refresh` | app/api/auth/refresh/route.ts | sengaja berbeda | - (sesi diperpanjang otomatis) | Diganti form dan sesi cookie ARVES (POST /login, /register, /forgot-password, /reset-password, /verify-email, /logout); halaman Next yang memanggil API ini sudah diganti halaman server. Link verifikasi/reset lama (/verify?token=, /reset-password?token=) tetap berlaku. JWT lama tidak dipakai: pengguna masuk ulang sekali. |
| `POST /api/auth/register` | app/api/auth/register/route.ts | sengaja berbeda | POST /register | Diganti form dan sesi cookie ARVES (POST /login, /register, /forgot-password, /reset-password, /verify-email, /logout); halaman Next yang memanggil API ini sudah diganti halaman server. Link verifikasi/reset lama (/verify?token=, /reset-password?token=) tetap berlaku. JWT lama tidak dipakai: pengguna masuk ulang sekali. |
| `POST /api/auth/resend-verification` | app/api/auth/resend-verification/route.ts | sengaja berbeda | POST /verify-email | Diganti form dan sesi cookie ARVES (POST /login, /register, /forgot-password, /reset-password, /verify-email, /logout); halaman Next yang memanggil API ini sudah diganti halaman server. Link verifikasi/reset lama (/verify?token=, /reset-password?token=) tetap berlaku. JWT lama tidak dipakai: pengguna masuk ulang sekali. |
| `POST /api/auth/reset-password` | app/api/auth/reset-password/route.ts | sengaja berbeda | POST /reset-password | Diganti form dan sesi cookie ARVES (POST /login, /register, /forgot-password, /reset-password, /verify-email, /logout); halaman Next yang memanggil API ini sudah diganti halaman server. Link verifikasi/reset lama (/verify?token=, /reset-password?token=) tetap berlaku. JWT lama tidak dipakai: pengguna masuk ulang sekali. |
| `GET /api/auth/verify` | app/api/auth/verify/route.ts | sengaja berbeda | GET /verify | Diganti form dan sesi cookie ARVES (POST /login, /register, /forgot-password, /reset-password, /verify-email, /logout); halaman Next yang memanggil API ini sudah diganti halaman server. Link verifikasi/reset lama (/verify?token=, /reset-password?token=) tetap berlaku. JWT lama tidak dipakai: pengguna masuk ulang sekali. |
| `POST /api/auth/verify` | app/api/auth/verify/route.ts | sengaja berbeda | GET /verify | Diganti form dan sesi cookie ARVES (POST /login, /register, /forgot-password, /reset-password, /verify-email, /logout); halaman Next yang memanggil API ini sudah diganti halaman server. Link verifikasi/reset lama (/verify?token=, /reset-password?token=) tetap berlaku. JWT lama tidak dipakai: pengguna masuk ulang sekali. |
| `GET /api/banners` | app/api/banners/route.ts | sengaja berbeda | GET /api/banners | Banner yang sudah dihapus tidak dikirim. |
| `GET /api/blog/articles` | app/api/blog/articles/route.ts | sama | GET /api/blog/articles |  |
| `GET /api/blog/articles/{slug}` | app/api/blog/articles/[slug]/route.ts | sama | GET /api/blog/articles/{slug} |  |
| `GET /api/blog/categories` | app/api/blog/categories/route.ts | sama | GET /api/blog/categories |  |
| `GET /api/blog/comments` | app/api/blog/comments/route.ts | sama | GET /api/blog/comments |  |
| `POST /api/blog/comments` | app/api/blog/comments/route.ts | sengaja berbeda | POST /api/blog/comments | Butuh token CSRF dari browser; anti spam; email komentator tidak dikirim balik. |
| `GET /api/blog/ratings` | app/api/blog/ratings/route.ts | sama | GET /api/blog/ratings |  |
| `POST /api/blog/ratings` | app/api/blog/ratings/route.ts | sengaja berbeda | POST /api/blog/ratings | Butuh token CSRF dari browser. |
| `GET /api/blog/stories` | app/api/blog/stories/route.ts | sama | GET /api/blog/stories |  |
| `GET /api/blog/stories/{slug}` | app/api/blog/stories/[slug]/route.ts | sama | GET /api/blog/stories/{slug} |  |
| `POST /api/blog/views` | app/api/blog/views/route.ts | sengaja berbeda | POST /api/blog/views | View dihitung sekali per IP per 24 jam, crawler tidak dihitung. |
| `GET /api/categories` | app/api/categories/route.ts | sama | GET /api/categories |  |
| `POST /api/create-transaction` | app/api/create-transaction/route.ts | sengaja berbeda | POST /api/create-transaction | Harga, biaya dan voucher dihitung ulang di server; user_id dari sesi; transaksi cash hanya superadmin (403); galat database/jaringan tidak dikirim ke pembeli. Bentuk JSON sama. |
| `GET /api/faq` | app/api/faq/route.ts | sama | GET /api/faq |  |
| `GET /api/history` | app/api/history/route.ts | sengaja berbeda | GET /api/history | Hanya riwayat pengguna yang login (401 tanpa login). Bentuk JSON sama. |
| `GET /api/history/{order_id}` | app/api/history/[order_id]/route.ts | sengaja berbeda | GET /api/history/{order_id} | Data lengkap hanya untuk pemilik/admin/browser pembuat pesanan tamu; orang lain melihat versi tanpa data pribadi. |
| `POST /api/inquiry` | app/api/inquiry/route.ts | sama | POST /api/inquiry |  |
| `POST /api/inquiry-pln` | app/api/inquiry-pln/route.ts | sama | POST /api/inquiry-pln |  |
| `GET /api/me` | app/api/me/route.ts | sama | GET /api/me |  |
| `PUT /api/me` | app/api/me/route.ts | sama | PUT /api/me |  |
| `GET /api/pasca/{slug}` | app/api/pasca/[slug]/route.ts | sama | GET /api/pasca/{slug} |  |
| `GET /api/payment-method` | app/api/payment-method/route.ts | sama | GET /api/payment-method |  |
| `POST /api/payment-status/update` | app/api/payment-status/update/route.ts | sengaja berbeda | - | Ditutup: status tidak bisa diketik. Admin memakai Cek ulang pembayaran dan Ubah status di detail transaksi. |
| `GET /api/payment-status/{order_id}` | app/api/payment-status/[order_id]/route.ts | sama | GET /api/payment-status/{order_id} |  |
| `GET /api/products/{slug}` | app/api/products/[slug]/route.ts | sama | GET /api/products/{slug} |  |
| `GET /api/profil-aplikasi` | app/api/profil-aplikasi/route.ts | sengaja berbeda | GET /api/profil-aplikasi | Tidak mengirim saldo dan saldo_vip (data internal). |
| `GET /api/service/{slug}` | app/api/service/[slug]/route.ts | sama | GET /api/service/{slug} |  |
| `GET /api/services` | app/api/services/route.ts | sama | GET /api/services |  |
| `GET /api/services/popular` | app/api/services/popular/route.ts | sama | GET /api/services/popular |  |
| `GET /api/services/search` | app/api/services/search/route.ts | sama | GET /api/services/search |  |
| `POST /api/transaction/{order_id}/retry-with-number` | app/api/transaction/[order_id]/retry-with-number/route.ts | sama | POST /api/transaction/{order_id}/retry-with-number |  |
| `GET /api/transactions/recent` | app/api/transactions/recent/route.ts | sama | GET /api/transactions/recent |  |
| `POST /api/vouchers/validate` | app/api/vouchers/validate/route.ts | sama | POST /api/vouchers/validate |  |
| `POST /api/webhook/ipaymu` | app/api/webhook/ipaymu/route.ts | sengaja berbeda | POST /api/webhook/ipaymu | Status dicek ke endpoint cek transaksi iPaymu (/transaction), lunas hanya dari hasil cek; kepemilikan trx_id dan nominal dicek; lunas tidak turun lagi; pesanan kedaluwarsa yang dibayar dibuka lagi. |
| `POST /api/webhook/vipreseller` | app/api/webhook/vipreseller/route.ts | sama | POST /api/webhook/vipreseller | IP allow-list di production dan X-Client-Signature seperti Next; APP_ENV=PRODUCTION juga dikenali. |
| `POST /transaction/{orderid}/expire` | app/transaction/[orderid]/expire/route.ts | sama | POST /transaction/{orderid}/expire |  |

## Fitur (`lib/*`, job, websocket, middleware, WA engine)

| Next | File Next | Status | Go | Catatan |
|---|---|---|---|---|
| `lib/admin-blog-categories.ts` | lib/admin-blog-categories.ts | sama | app/controllers/admin/blog.go | Validasi dan payload kategori blog. |
| `lib/admin-blog.ts` | lib/admin-blog.ts | sama | app/controllers/admin/blog.go, app/konten | Status, slug, published_at, cover, hitung ulang halaman cerita. |
| `lib/admin-products.ts` | lib/admin-products.ts | sama | app/controllers/admin/products.go | Field produk; buyer_sku_code wajib dan unik (lebih ketat). |
| `lib/admin-profile.ts` | lib/admin-profile.ts | sama | app/controllers/admin/profil.go |  |
| `lib/admin-providers.ts` | lib/admin-providers.ts | sama | app/controllers/admin/providers.go |  |
| `lib/admin-vouchers.ts` | lib/admin-vouchers.ts | sama | app/controllers/admin/vouchers.go, app/services/toko/voucher.go | Tanggal voucher dibaca WIB. |
| `lib/api-response.ts` | lib/api-response.ts | sama | app/controllers/toko_json.go, admin/base.go | Bentuk {success, message, data} sama; kode status HTTP bermakna. |
| `lib/api.jsx` | lib/api.jsx | sengaja berbeda | - | Klien axios untuk halaman React; halaman kini dirender server. |
| `lib/audit.ts` | lib/audit.ts | sama | app/controllers/admin (audit_logs) | Ditambah audit untuk aksi margin, saldo, WA, top up cash. |
| `lib/auth.ts` | lib/auth.ts | sengaja berbeda | ARVES auth + app/controllers/auth.go | Sesi cookie terenkripsi menggantikan JWT; hash bcrypt lama tetap diterima (diuji). |
| `lib/cloudinary.ts` | lib/cloudinary.ts | sama | app/services/cloudinary |  |
| `lib/db.ts` | lib/db.ts | sama | ARVES database (MySQL/MariaDB/PostgreSQL/SQLite) | Angka DECIMAL dan JSON dikirim sebagai angka/objek seperti typeCast Next. |
| `lib/ipaymu.ts` | lib/ipaymu.ts | sengaja berbeda | app/services/toko/gateway.go | Tanda tangan dan payload sama; cek status lewat /transaction dengan kode status v2 (Next memakai /payment/). |
| `lib/jobs.ts` | lib/jobs.ts | sama | app/services/toko/topup.go, service.go | Backoff 1/3/5/10/15 menit, 5x; jadwal retry tiap menit, sync tiap 10 menit; ditambah lease antar-proses, cek status VIP 5 menit, kedaluwarsa otomatis, Drain saat berhenti. |
| `lib/mail.ts` | lib/mail.ts | sama | app/controllers/auth.go (ARVES mail) | Isi email verifikasi dan reset; env SMTP_* Next menjadi MAIL_* (lihat docs/RILIS.md). |
| `lib/margin.ts` | lib/margin.ts | sama | app/services/toko/margin.go |  |
| `lib/migrate.ts` | lib/migrate.ts | sama | database/migrations | Kolom/tabel tambahan dicek sebelum dibuat; diuji di skema lama Next (scripts/uji-skema-lama.py). |
| `lib/product-sync.ts` | lib/product-sync.ts | sama | app/services/toko/sync.go | Slug produk yang sudah ada tidak ditimpa; produk tanpa jadwal maintenance tidak dianggap cut off. |
| `lib/rate-limit.ts` | lib/rate-limit.ts | sama | ARVES middleware.RateLimit | Batas per IP: auth 10/menit, API 120/menit, checkout/inquiry/voucher 20/menit. Ditambah batas password salah per akun (auth.Guard). |
| `lib/redis.ts` | lib/redis.ts | sengaja berbeda | - | Tidak perlu Redis: batas laju dan cache di memori proses, kunci jadwal di database. |
| `lib/route-helpers.ts` | lib/route-helpers.ts | sama | app/controllers/toko_json.go |  |
| `lib/schema-pg.ts` | lib/schema-pg.ts | sama | database/migrations/sql/postgres.sql | Skema sama persis. |
| `lib/schema.ts` | lib/schema.ts | sama | database/migrations/sql/mysql.sql | Skema sama persis. |
| `lib/upload-cloudinary.ts` | lib/upload-cloudinary.ts | sama | app/controllers/admin/upload.go | SVG ditolak (bisa berisi script). |
| `lib/upload.ts` | lib/upload.ts | sama | app/controllers/admin/upload.go (UPLOAD_DIR, /uploads) |  |
| `lib/utils.ts` | lib/utils.ts | sama | app/services/toko/util.go | Masking, cut off, RC, potong kode error. |
| `lib/validations.ts` | lib/validations.ts | sama | validasi di controller (ARVES validate) | Pesan error per kolom (422 errors). |
| `lib/vipreseller.ts` | lib/vipreseller.ts | sama | app/services/vip |  |
| `lib/voucher.ts` | lib/voucher.ts | sama | app/services/toko/voucher.go | Kuota dinaikkan/dikembalikan atomik di database. |
| `lib/wa.ts` | lib/wa.ts | sengaja berbeda | app/services/wa | Isi pesan WA dan Telegram sama; dikirim lewat wa-gateway (WA_GATEWAY_URL), bukan WA engine. |
| `lib/ws.ts` | lib/ws.ts | sengaja berbeda | /realtime (SSE, ARVES realtime) | Server-Sent Events menggantikan WebSocket; isi hanya status, data disamarkan. |
| `instrumentation.ts` | instrumentation.ts | sama | main.go newApp() + app/services/toko/service.go | Migrasi lewat arves migrate; backfill kategori provider dan jadwal berjalan di proses web (SCHEDULE_IN_WEB). |
| `middleware.ts` | middleware.ts | sama | routes/toko.go blogHost | Subdomain blog.* menampilkan /blog. |
| `storage/app/wa-engine/server.js` | storage/app/wa-engine/server.js | sengaja berbeda | wa-gateway (repo terpisah) | WA engine Node diganti wa-gateway sendiri (wa.arvepos.com). |

