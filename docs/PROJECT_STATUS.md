# Status proyek

Terakhir diperbarui: 20 November 2026.

## Keputusan tetap

- Proyek diarahkan menjadi Sistem Operasional Distributor internal.
- FRD v1.0 di `docs/FRD-sistem-operasional-distributor.md` sudah ditinjau dan disetujui pengguna.
- Lanjutkan repository yang sama secara bertahap. Belum ada instruksi untuk commit, membuat branch, atau mengubah implementasi seluruh FRD.
- Aturan kerja ada di `AGENTS.md`; kebutuhan rinci tetap berada di FRD.

## Kondisi terverifikasi

- API Go/Gin/SQLite dengan CRUD master data, CRUD data utama pesanan, pembacaan detail item, dan berbagai laporan.
- Pembuatan pesanan saat inspeksi hanya menyimpan `Orders`, belum item, reservasi, atau mutasi stok.
- Swagger UI menambahkan prefix `Bearer ` otomatis ketika pengguna menempel access token pada Authorize; prefix yang sudah ada tidak digandakan. Middleware API tetap mewajibkan header Bearer standar.
- Endpoint auth sesi sudah terpasang: `POST /api/v1/auth/login`, `POST /api/v1/auth/refresh`, `POST /api/v1/auth/logout`, dan `GET /api/v1/auth/me`.
- Middleware autentikasi berlaku pada seluruh endpoint bisnis di semua environment; memeriksa HS256, exp, subject, akun aktif, dan role terkini dari DB. `/auth/me` memakai identitas middleware yang sama.
- Manajemen akun `GET/POST /users`, `PATCH /users/:id` khusus admin sudah tersedia. Validasi input, username unik, perlindungan admin aktif terakhir, pencabutan refresh session saat nonaktif/reset password, serta audit profil sebelum/sesudah dilakukan atomik.
- Rotasi refresh memeriksa ulang akun aktif, expiry, dan revocation pada update atomik. Pembuatan sesi juga memeriksa ulang akun aktif.
- Tes auth/manajemen akun menggunakan DB sementara, migrasi akun/audit asli, foreign key aktif, dan beberapa koneksi SQLite; mencakup penolakan akses, rollback audit, rotasi bersamaan, pembuatan username bersamaan, serta perlindungan admin terakhir. Kontrak: `docs/AUTH_API.md`.
- Laporan status saat ini diturunkan dari tanggal kirim; belum state machine FRD. Laporan laba memakai harga katalog sebagai perkiraan modal.
- Runner migrasi SQLite sudah ditambahkan (`cmd/migrate`, `internal/migrations`) dengan tabel `SchemaMigrations` dibuat oleh runner, bukan oleh file migrasi bernomor.
- Aturan runner: baca file migrasi berdasarkan versi, transaksi per migrasi + pencatatan versi, skip migrasi yang sudah ada, dan tolak perubahan checksum migrasi lama.
- Runner migrasi memiliki tes apply/skip dan penolakan perubahan checksum (`internal/migrations/runner_test.go`).
- Dokumen rancangan database MVP sudah ditambahkan di `docs/DB_DESIGN_MVP.md` mencakup tabel, relasi, constraint, validasi, dan strategi data legacy Northwind.
- Migrasi SQL bernomor `002` sampai `007` sudah ditambahkan untuk akun/sesi, pesanan baru, inventory, penerimaan/penyesuaian stok, audit/idempotensi, dan seed saldo awal stok dari `Products.UnitsInStock`.

## Langkah berikutnya

1. Terapkan role dan ownership khusus setiap endpoint bisnis sesuai tabel FRD; autentikasi akun aktif dan izin khusus admin pada manajemen akun sudah tersedia.
2. Validasi constraint penting skema pesanan/inventory (transisi status, lock item non-draft, dan batas stok fisik/reservasi).
3. Lanjut service transaksi pesanan/stok atomik (confirm, ship, cancel, complete) berbasis tabel baru.

## Catatan working tree

- Working tree bersih saat memulai implementasi FR-01 ini. Perubahan log dan keluaran watcher yang muncul selama pengerjaan tidak menjadi bagian perubahan fitur. Tidak ada commit/push atau migrasi pada database proyek.
- Status commit dapat berubah; cek Git kembali pada setiap sesi. Dokumen ini tidak menggantikan pemeriksaan source dan diff.

## Verifikasi terakhir

- Tes paket terkait lulus: `go test ./internal/routes ./internal/handlers ./internal/repositories ./internal/middleware`.
- Regresi seluruh proyek `go test ./...` dan analisis statis `go vet ./...` lulus.
- Tes memakai path database sementara eksplisit; tidak menyentuh `northwind.db`.
- `swag init -g main.go -o ./docs` berhasil menulis ketiga output. Anotasi BearerAuth dilengkapi; endpoint akun, security definition, dan referensi schema diperiksa.
- Tidak ada migrasi skema baru; memakai tabel hasil migrasi 001, 002, dan 006.
