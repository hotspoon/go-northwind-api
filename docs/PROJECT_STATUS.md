# Status proyek

Terakhir diperbarui: 24 November 2026.

## Keputusan tetap

- Proyek diarahkan menjadi Sistem Operasional Distributor internal.
- FRD v1.0 di `docs/FRD-sistem-operasional-distributor.md` sudah ditinjau dan disetujui pengguna.
- Lanjutkan repository yang sama secara bertahap. Belum ada instruksi untuk commit, membuat branch, atau mengubah implementasi seluruh FRD.
- Aturan kerja ada di `AGENTS.md`; kebutuhan rinci tetap berada di FRD.

## Kondisi terverifikasi

- API Go/Gin/SQLite dengan CRUD master data, CRUD data utama pesanan, pembacaan detail item, dan berbagai laporan.
- Pembuatan pesanan saat inspeksi hanya menyimpan `Orders`, belum item, reservasi, atau mutasi stok.
- Swagger UI menambahkan prefix `Bearer ` otomatis ketika pengguna menempel access token pada Authorize; prefix yang sudah ada tidak digandakan. Middleware API tetap mewajibkan header Bearer standar.
- Penyebab login gagal no such table Users diperbaiki: DB_PATH lokal kini menunjuk database development yang dimigrasi; .env.example dan README menyamakan path API/runner. Startup memvalidasi skema tanpa migrasi otomatis dan menampilkan path database sebelum menerima request.
- Endpoint auth sesi sudah terpasang: `POST /api/v1/auth/login`, `POST /api/v1/auth/refresh`, `POST /api/v1/auth/logout`, dan `GET /api/v1/auth/me`.
- Middleware autentikasi berlaku pada seluruh endpoint bisnis di semua environment; memeriksa HS256, exp, subject, akun aktif, dan role terkini dari DB. `/auth/me` memakai identitas middleware yang sama.
- Manajemen akun `GET/POST /users`, `PATCH /users/:id` khusus admin sudah tersedia. Validasi input, username unik, perlindungan admin aktif terakhir, pencabutan refresh session saat nonaktif/reset password, serta audit profil sebelum/sesudah dilakukan atomik.
- Rotasi refresh memeriksa ulang akun aktif, expiry, dan revocation pada update atomik. Pembuatan sesi juga memeriksa ulang akun aktif.
- Tes auth/manajemen akun menggunakan DB sementara, migrasi akun/audit asli, foreign key aktif, dan beberapa koneksi SQLite; mencakup penolakan akses, rollback audit, rotasi bersamaan, pembuatan username bersamaan, serta perlindungan admin terakhir. Kontrak: `docs/AUTH_API.md`.
- Kontrol akses bisnis aktif: pemilik hanya baca, sales hanya katalog/pelanggan aktif dan pesanan sendiri; filter kepemilikan mencakup ID/detail dan total pagination. Sales dapat membuat pelanggan atas nama sendiri dan mengubah pelanggan tanggung jawabnya.
- Migrasi 008 menambah SalesUserID nullable pada Customers/Orders legacy, IsActive pada pelanggan/kategori/supplier/kurir, dan index ownership. Pemilik data historis tidak ditebak dari EmployeeID. Migrasi 008 sudah diterapkan pada database development tmp/dev-migrations.db; northwind.db asli tidak dimigrasi.
- Admin dapat menetapkan pemilik pesanan legacy melalui PATCH /orders/:id/owner. Perubahan pelanggan/header/pemilik pesanan dan penonaktifan master ditransaksikan bersama audit. DELETE master utama menonaktifkan; penghapusan permanen pesanan ditolak.
- Ringkasan /reports/sales-summary memakai SalesOrders Completed, waktu CompletedAt, nilai item neto integer rupiah tanpa ongkir; sales dibatasi ke akun sendiri. Kontrak lama ringkasan berubah. Laporan lain masih legacy dan hanya admin/pemilik. Laporan laba legacy masih memakai harga katalog sebagai perkiraan modal.
- /orders tetap header/detail Northwind lama, belum Draft beritem/state machine MVP; operasi tulis legacy khusus admin. Sales belum dapat membuat/mengubah Draft MVP. Kontrak dan batasan rinci: docs/BUSINESS_ACCESS.md.
- Runner migrasi SQLite sudah ditambahkan (`cmd/migrate`, `internal/migrations`) dengan tabel `SchemaMigrations` dibuat oleh runner, bukan oleh file migrasi bernomor.
- Aturan runner: baca file migrasi berdasarkan versi, transaksi per migrasi + pencatatan versi, skip migrasi yang sudah ada, dan tolak perubahan checksum migrasi lama.
- Runner migrasi memiliki tes apply/skip dan penolakan perubahan checksum (`internal/migrations/runner_test.go`).
- Dokumen rancangan database MVP sudah ditambahkan di `docs/DB_DESIGN_MVP.md` mencakup tabel, relasi, constraint, validasi, dan strategi data legacy Northwind.
- Migrasi SQL bernomor `002` sampai `007` sudah ditambahkan untuk akun/sesi, pesanan baru, inventory, penerimaan/penyesuaian stok, audit/idempotensi, dan seed saldo awal stok dari `Products.UnitsInStock`.

- Master produk MVP selesai. Migrasi 009 menambah satuan dan harga rupiah integer. Admin menetapkan harga produk lama secara manual. API memvalidasi relasi aktif, menolak input stok, dan mengaudit perubahan secara atomik. Kontrak dan panduan uji ada di docs/PRODUCT_MASTER_PLAN.md.

## Langkah berikutnya

Pemulihan lokal password akun admin pada database development sudah dilakukan secara atomik bersama pencabutan refresh session dan audit `user.password_reset`. Hash password diverifikasi; password/token tidak disimpan dalam dokumentasi atau audit. Ini tindakan pemulihan satu kali, bukan endpoint lupa password baru.

1. Jalankan API dengan DB_PATH yang sama dengan runner migrasi: tmp/dev-migrations.db untuk development. Database development ini sudah dimigrasi sampai 008 dan diperiksa siap secara baca-saja; terdapat admin aktif.
2. Terapkan migrasi 009 pada database development sebelum mencoba API produk. Lanjutkan kelengkapan status dan audit master lainnya.
3. Lanjut stok awal/penerimaan/penyesuaian, lalu Draft beritem/snapshot/total dan service transisi pesanan/stok atomik pada tabel MVP.
4. Selaraskan laporan legacy lain ke Completed dan sumber modal yang benar.

## Catatan working tree

- Perubahan kontrol akses yang belum di-commit dipertahankan selama perbaikan login. Tidak ada commit/push. Migrasi hanya dijalankan pada tmp/dev-migrations.db dengan path eksplisit; northwind.db asli tidak diubah.
- Status commit dapat berubah; cek Git kembali pada setiap sesi. Dokumen ini tidak menggantikan pemeriksaan source dan diff.

## Verifikasi terakhir

- Tes schema startup pada internal/config lulus (database kosong ditolak tanpa perubahan, hasil migrasi diterima, kolom ownership yang hilang terdeteksi). Regresi akhir go test ./... dan go vet ./... setelah perbaikan startup lulus.
- Tes menggunakan SQLite temporary path, foreign key aktif, file migrasi asli, dan beberapa koneksi; mencakup akses lintas role/ID, pagination, pemalsuan pemilik, rollback audit, serta reassignment bersamaan. Tidak menyentuh northwind.db atau database development proyek.
- Swagger berhasil digenerate dengan `swag init -g main.go -o ./docs`; endpoint owner, penolakan DELETE, validasi pelanggan, dan kontrak ringkasan integer diperiksa pada output.
- Pemeriksaan diff/whitespace lulus. Rencana, kontrak, migrasi, dan batas cakupan tercatat di `docs/BUSINESS_ACCESS.md`.

- Master produk: tes paket terkait, go test ./..., go vet ./..., dan pemeriksaan Swagger lulus. Migrasi diuji pada SQLite sementara.
