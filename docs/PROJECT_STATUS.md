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

## Langkah berikutnya

1. Rancang skema target dan strategi migrasi dari Northwind: akun/sesi, status dan snapshot pesanan, reservasi/mutasi, penerimaan/penyesuaian, audit.
2. Jalankan dan verifikasi runner migrasi pada database pengembangan terpisah (`tmp/dev-migrations.db`), bukan `northwind.db`.
3. Tentukan perlakuan data demo dan uang lama; jangan otomatis menandai histori sebagai Completed.
4. Lanjut implementasi akun/role dan master data sesuai urutan bagian 12 FRD.

## Catatan working tree

- Saat mulai pekerjaan dokumentasi ini, `go.mod` sudah memiliki perubahan pengguna. Tidak disentuh oleh pekerjaan ini.
- Status commit dapat berubah; cek Git kembali pada setiap sesi. Dokumen ini tidak menggantikan pemeriksaan source dan diff.

## Verifikasi terakhir

- Struktur kode runner migrasi dan dokumentasi diperiksa terhadap kebutuhan FRD tahap skema/migrasi.
- Tes Go, `go vet`, dan eksekusi CLI migrasi belum dijalankan di lingkungan ini karena terminal WSL sandbox tidak tersedia.
