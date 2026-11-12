# Status proyek

Terakhir diperbarui: 11 November 2026.

## Keputusan tetap

- Proyek diarahkan menjadi Sistem Operasional Distributor internal.
- FRD v1.0 di `docs/FRD-sistem-operasional-distributor.md` sudah ditinjau dan disetujui pengguna.
- Lanjutkan repository yang sama secara bertahap. Belum ada instruksi untuk commit, membuat branch, atau mengubah implementasi seluruh FRD.
- Aturan kerja ada di `AGENTS.md`; kebutuhan rinci tetap berada di FRD.

## Kondisi terverifikasi

- API Go/Gin/SQLite dengan CRUD master data, CRUD data utama pesanan, pembacaan detail item, dan berbagai laporan.
- Pembuatan pesanan saat inspeksi hanya menyimpan `Orders`, belum item, reservasi, atau mutasi stok.
- Helper JWT/password/refresh token tersedia; route akun/login dan role belum ditemukan pada inspeksi.
- Middleware autentikasi pada registrasi route saat ini hanya aktif untuk environment `production`.
- Laporan status saat ini diturunkan dari tanggal kirim; belum state machine FRD. Laporan laba memakai harga katalog sebagai perkiraan modal.
- Runner migrasi SQLite sudah ditambahkan (`cmd/migrate`, `internal/migrations`) dengan tabel `SchemaMigrations` dibuat oleh runner, bukan oleh file migrasi bernomor.
- Aturan runner: baca file migrasi berdasarkan versi, transaksi per migrasi + pencatatan versi, skip migrasi yang sudah ada, dan tolak perubahan checksum migrasi lama.
- Sudah ada uji unit dasar untuk runner migrasi (`internal/migrations/runner_test.go`), tetapi belum diverifikasi dengan eksekusi test di lingkungan ini.
- Dokumen rancangan database MVP sudah ditambahkan di `docs/DB_DESIGN_MVP.md` mencakup tabel, relasi, constraint, validasi, dan strategi data legacy Northwind.
- Migrasi SQL bernomor `002` sampai `007` sudah ditambahkan untuk akun/sesi, pesanan baru, inventory, penerimaan/penyesuaian stok, audit/idempotensi, dan seed saldo awal stok dari `Products.UnitsInStock`.

## Langkah berikutnya

1. Jalankan dan verifikasi runner migrasi pada `tmp/dev-migrations.db`, termasuk skenario skip dan checksum mismatch.
2. Validasi manual constraint penting pada skema baru (transisi status, lock item non-draft, dan batas stok fisik/reservasi).
3. Implementasikan login/refresh/logout serta enforcement role dan ownership sesuai FRD.
4. Lanjut service transaksi pesanan/stok atomik (confirm, ship, cancel, complete) berbasis tabel baru.

## Catatan working tree

- Saat mulai pekerjaan dokumentasi ini, `go.mod` sudah memiliki perubahan pengguna. Tidak disentuh oleh pekerjaan ini.
- Status commit dapat berubah; cek Git kembali pada setiap sesi. Dokumen ini tidak menggantikan pemeriksaan source dan diff.

## Verifikasi terakhir

- Dokumen `docs/DB_DESIGN_MVP.md` diturunkan menjadi migrasi SQL `002`–`007` di direktori `migrations`.
- Diagnostics proyek berhasil direfresh; ada warning existing di `internal/repositories/report_repo.go` (4 warning), tidak terkait perubahan migrasi.
- Tes Go, `go vet`, dan eksekusi CLI migrasi belum dijalankan di lingkungan ini karena terminal WSL sandbox tidak tersedia.
