# Kontrak akun dan sesi (FR-01)

Seluruh endpoint bisnis memerlukan `Authorization: Bearer <access_token>` pada semua environment. Middleware memverifikasi HS256, waktu kedaluwarsa, subject numerik, keberadaan akun, dan status aktif di database. Role dibaca ulang setiap request. Identitas token lama yang hanya memuat username tidak diterima.

Di Swagger UI (`/swagger/index.html`, khusus non-production), cukup tempel nilai `access_token` pada Authorize → BearerAuth. UI menambahkan prefix `Bearer ` otomatis saat mengirim request. Nilai yang sudah memiliki prefix Bearer juga diterima tanpa menggandakan prefix. Client di luar Swagger tetap mengirim header lengkap seperti di atas.

## Sesi

- `POST /api/v1/auth/login` menerima JSON `username` dan `password`. Respons berisi `access_token`, `token_type`, dan `expires_in` (900 detik), serta mengirim cookie refresh yang berlaku 7 hari.
- `POST /api/v1/auth/refresh` membaca cookie tanpa body, mengembalikan access token baru, dan merotasi cookie untuk 7 hari berikutnya. Update atomik hanya menerima token lama sekali dan memeriksa kembali akun aktif serta sesi yang masih valid. Cookie yang tidak valid menghasilkan HTTP 401.
- `POST /api/v1/auth/logout` membaca cookie tanpa body, mencabut sesi refresh, dan menghapus cookie. Respons 200 juga berlaku jika cookie kosong atau sesi sudah tidak valid. Access token tetap berlaku hingga kedaluwarsa selama akun aktif, sesuai cakupan logout FRD.
- `GET /api/v1/auth/me`: profil akun aktif (`user_id`, `username`, `role`).

Cookie `alur_refresh` memakai `HttpOnly`, `SameSite=Strict`, dan path `/api/<versi>/auth`. Atribut `Secure` aktif di luar development, termasuk saat TLS diterminasi reverse proxy. Jalankan frontend dan API dari origin yang sama dan gunakan HTTPS di produksi.

Kirim header `X-Session-Request: 1` untuk login dari browser serta semua request refresh dan logout. Browser harus mengirim request sesi dari origin aplikasi. Klien CLI dapat memakai cookie jar untuk menyimpan cookie. Respons auth tidak boleh disimpan cache.

Deploy frontend dan API versi ini bersamaan. Klien yang menyimpan refresh token dari respons JSON perlu login ulang dan memakai kontrak cookie.

Login gagal tidak membedakan akun tidak ada, nonaktif, dan password salah. Refresh token disimpan sebagai SHA-256, password sebagai bcrypt; keduanya tidak dikembalikan dalam profil atau audit.

## Manajemen akun (khusus admin)

Sales dan pemilik menerima 403. Akses tanpa token atau dengan akun nonaktif menerima 401. Tidak ada registrasi publik atau penghapusan akun permanen.

| Endpoint | Kontrak |
| --- | --- |
| `GET /api/v1/users?limit=50&offset=0` | Array profil (`user_id`, `username`, `role`, `is_active`), urut ID. Limit 1–100, offset minimal 0. |
| `POST /api/v1/users` | Wajib `username`, `password`, `role`; `is_active` opsional, default true. Respons 201 berisi profil. |
| `PATCH /api/v1/users/:id` | Minimal satu field dari `username`, `password`, `role`, `is_active`. Field yang tidak dikirim dipertahankan. Respons 200 berisi profil. |

Username dibuang spasi awal/akhirnya, minimal 3 karakter dan maksimal 100 byte; unik menurut aturan SQLite NOCASE yang sudah ada. Password 12–72 byte mengikuti kebijakan bootstrap. Role tepat salah satu `admin`, `sales`, `owner`. Nilai null diperlakukan sebagai field tidak dikirim. Relasi EmployeeID belum diekspos melalui endpoint akun ini.

Error: 400 input/pagination tidak valid; 404 ID akun tidak ditemukan; 409 username sudah digunakan atau perubahan akan menghilangkan admin aktif terakhir; 500 kegagalan internal tanpa detail SQL.

Pembuatan/perubahan akun ditulis bersama `AuditLogs` dalam transaksi tulis SQLite (`BEGIN IMMEDIATE`). Identitas admin diperiksa kembali di dalam transaksi. Audit menyimpan pelaku, waktu, ID akun, profil sebelum/sesudah, dan penanda perubahan password; tidak menyimpan password/hash/token. Jika audit gagal, seluruh perubahan dibatalkan.

Penonaktifan mengisi DisabledAt dan mencabut seluruh refresh session akun dalam transaksi yang sama. Pengaktifan kembali mengosongkan DisabledAt tetapi tidak memulihkan refresh session lama. Perubahan password juga mencabut refresh session. Access token akun aktif tetap berlaku hingga kedaluwarsa; role terkini selalu dibaca dari database. Request yang telah lolos autentikasi sebelum penonaktifan dapat menyelesaikan prosesnya.

## Skema dan batas cakupan

Menggunakan tabel Users, UserSessions, dan AuditLogs dari migrasi 001, 002, dan 006 yang sudah ada; tidak memerlukan perubahan skema atau perubahan checksum migrasi lama. Database tujuan harus sudah dimigrasi melalui runner sebelum API digunakan.

Jika login mencatat `no such table: Users`, periksa DB_PATH: API dan runner migrasi harus memakai file yang sama. Konfigurasi development memakai `tmp/dev-migrations.db`; jangan membiarkan API memakai default `northwind.db` yang belum dimigrasi. Server kini memeriksa tabel/kolom yang dibutuhkan saat startup, menampilkan path database, dan berhenti sebelum menerima request jika skema belum siap. Setelah mengubah `.env`, jalankan ulang proses API. Nilai DB_PATH yang sudah diatur pada environment terminal lebih diprioritaskan daripada `.env`.

Role dan kepemilikan endpoint bisnis kini dijelaskan di [BUSINESS_ACCESS.md](BUSINESS_ACCESS.md): katalog aktif untuk sales, kepemilikan pelanggan/pesanan, dan ringkasan Completed sesuai scope akun. Endpoint pesanan legacy masih membatasi penulisan ke admin sampai Draft MVP lengkap tersedia. Irisan bisnis tersebut memerlukan migrasi 008 di samping tabel akun/sesi di atas.
