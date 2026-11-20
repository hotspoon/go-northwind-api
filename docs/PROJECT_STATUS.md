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
- Endpoint auth sesi sudah terpasang: `POST /api/v1/auth/login`, `POST /api/v1/auth/refresh`, `POST /api/v1/auth/logout`, dan `GET /api/v1/auth/me`.
- Middleware autentikasi pada registrasi route saat ini hanya aktif untuk environment `production`.
- Unit test dasar core app sudah ditambahkan untuk koneksi DB (`SetupDB`) dan alur login (`/api/v1/auth/login`) menggunakan DB sementara.
- Laporan status saat ini diturunkan dari tanggal kirim; belum state machine FRD. Laporan laba memakai harga katalog sebagai perkiraan modal.
- Runner migrasi SQLite sudah ditambahkan (`cmd/migrate`, `internal/migrations`) dengan tabel `SchemaMigrations` dibuat oleh runner, bukan oleh file migrasi bernomor.
- Aturan runner: baca file migrasi berdasarkan versi, transaksi per migrasi + pencatatan versi, skip migrasi yang sudah ada, dan tolak perubahan checksum migrasi lama.
- Sudah ada uji unit dasar untuk runner migrasi (`internal/migrations/runner_test.go`), tetapi belum diverifikasi dengan eksekusi test di lingkungan ini.
- Dokumen rancangan database MVP sudah ditambahkan di `docs/DB_DESIGN_MVP.md` mencakup tabel, relasi, constraint, validasi, dan strategi data legacy Northwind.
- Migrasi SQL bernomor `002` sampai `007` sudah ditambahkan untuk akun/sesi, pesanan baru, inventory, penerimaan/penyesuaian stok, audit/idempotensi, dan seed saldo awal stok dari `Products.UnitsInStock`.

## Langkah berikutnya

1. Implementasikan manajemen akun internal (`GET/POST /users`, `PATCH /users/:id`) dengan pembatasan role admin/owner.
2. Terapkan enforcement role dan ownership pada endpoint bisnis, tidak hanya login.
3. Validasi manual constraint penting pada skema baru (transisi status, lock item non-draft, dan batas stok fisik/reservasi).
4. Lanjut service transaksi pesanan/stok atomik (confirm, ship, cancel, complete) berbasis tabel baru.

## Catatan working tree

- Saat mulai pekerjaan dokumentasi ini, `go.mod` sudah memiliki perubahan pengguna. Tidak disentuh oleh pekerjaan ini.
- Status commit dapat berubah; cek Git kembali pada setiap sesi. Dokumen ini tidak menggantikan pemeriksaan source dan diff.

## Verifikasi terakhir

- Unit test auth + core lulus: `go test ./internal/config ./internal/routes`.
- Regresi lintas modul lulus: `go test ./...`.
- Tes menggunakan SQLite temporary file (`t.TempDir()`), tidak menyentuh `northwind.db`.
- `swag init -g main.go -o ./docs` dijalankan tetapi gagal karena file docs sedang terkunci (user-mapped section), sehingga pembaruan Swagger belum lengkap.
