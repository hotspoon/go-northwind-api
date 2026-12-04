# Migrasi database distributor ke Neon

API memakai PostgreSQL melalui `DB_PATH_NEON`. Simpan URL koneksi dan kunci JWT di environment atau penyimpanan secret untuk deployment. Gunakan koneksi TLS ke Neon dan pertahankan `channel_binding=require` jika tercantum pada URL. Driver pgx yang mendukungnya memerlukan Go 1.25 atau lebih baru. `BIND_HOST=127.0.0.1` membatasi proses API ke localhost saat smoke test.

## Latihan impor

1. Sediakan database PostgreSQL terpisah dengan skema `public` kosong. Isi `NORTHWIND_PG_REHEARSAL` dengan URL latihan dan `NORTHWIND_TEST_POSTGRES` dengan URL PostgreSQL untuk tes integrasi. Tes membuat skema unik dan membersihkannya setelah jalan.
2. Jalankan `go run ./cmd/import-neon -source ./tmp/dev-migrations.db -target-env NORTHWIND_PG_REHEARSAL`. Importer membaca snapshot SQLite versi 009, membuat skema, menyalin dan mencocokkan isi 28 tabel, mengatur sequence, dan memvalidasi foreign key dalam satu transaksi. Riwayat skema sumber disimpan sebagai `SQLiteSchemaMigrations`. Importer menolak target yang sudah terisi.
3. Jalankan `go test ./test/integration`, `go test ./...`, dan `go vet ./...`. Arahkan API ke URL latihan, gunakan bind localhost, dan periksa `/healthz`, login, serta pembacaan pesanan, stok dan laporan.

## Pengalihan

1. Hentikan penulisan SQLite dan simpan binary API SQLite yang sudah dipakai. Buat snapshot konsisten dengan `go run ./cmd/import-neon -source ./tmp/dev-migrations.db -backup-only ./tmp/neon-rollback/dev-migrations-backup.db`. Direktori tujuan harus tersedia dan file backup harus punya nama baru.
2. Pastikan `DB_PATH_NEON` menunjuk database Neon tujuan. Jalankan `go run ./cmd/import-neon -source ./tmp/neon-rollback/dev-migrations-backup.db`. Alat menampilkan jumlah baris setelah verifikasi dan commit berhasil. Seluruh sesi lama dicabut agar pengguna login ulang.
3. Rotasi `JWT_SECRET` di environment API baru sebelum membuka akses. Jalankan API di localhost, periksa health dan login, lalu periksa pembacaan data sebelum membuka trafik pengguna.
4. Untuk versi skema PostgreSQL berikutnya jalankan `go run ./cmd/migrate` dengan `DB_PATH_NEON` yang sama. Impor pertama sudah menerapkan skema. `go run ./cmd/bootstrap-admin` hanya berlaku untuk database PostgreSQL dengan tabel akun kosong.

## Pemulihan

Sebelum ada transaksi bisnis di Neon, hentikan API PostgreSQL dan hidupkan binary SQLite dengan `DB_PATH` menunjuk snapshot yang sudah diverifikasi. Setelah Neon menerima transaksi bisnis, hentikan penulisan dan rekonsiliasi perubahan di Neon sebelum memilih database aktif. Simpan backup SQLite di tempat yang aksesnya terbatas karena memuat data operasional dan hash akun.
