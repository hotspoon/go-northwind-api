# Panduan kerja agen

## Aturan utama

- Lindungi kredensial. Buka `.env`, isi database, atau log besar hanya jika tugas memerlukannya. Jangan mencetak atau memasukkan secret, token, atau URL berkredensial ke Git.
- Jalankan tes yang menulis data dan latihan migrasi hanya pada database terpisah. Gunakan `NORTHWIND_TEST_POSTGRES` untuk tes integrasi dan target PostgreSQL eksplisit untuk latihan impor. Jangan mutasi database Neon operasional atau `northwind.db` asli untuk pengujian.
- Cek `git status --short` sebelum mengedit. Pertahankan perubahan pengguna dan minta instruksi sebelum mereset, menimpa, commit, atau push perubahan lain.

## Mulai dengan konteks minimum

- Gunakan bahasa Indonesia untuk komunikasi dan dokumentasi bisnis.
- Baca `docs/PROJECT_STATUS.md` terlebih dahulu. Baca bagian FRD yang relevan dengan tugas, bukan seluruh repository.
- Acuan kebutuhan: `docs/FRD-sistem-operasional-distributor.md`, versi 1.0, telah disetujui pengguna pada 6 November 2026. Jangan meminta persetujuan ulang untuk aturan yang sudah tercantum; jika ada konflik atau kebutuhan baru yang material, jelaskan dan klarifikasi.
- FRD adalah perilaku target, bukan bukti fitur sudah diimplementasikan. Verifikasi kode sebelum menyatakan kemampuan API.
- Sebelum mengubah skema atau importer, baca [panduan migrasi Neon](docs/MIGRASI_NEON.md).

## Peta kode

- Stack API memakai Go 1.25+, Gin, PostgreSQL/Neon lewat `database/sql` dan `pgx`, JWT, zerolog, serta swag. SQLite (`modernc.org/sqlite`) dipakai untuk impor dan arsip pemulihan.
- `main.go` menangani startup dan shutdown. `internal/config` memuat konfigurasi. `internal/postgres` menangani koneksi, skema, dan impor.
- `internal/routes`: registrasi route dan dependency wiring; prefix default `/api/v1`.
- `internal/handlers`: binding request dan respons HTTP.
- `internal/repositories`: akses SQL; nama berkas umumnya `*_repo.go`.
- `internal/models`: model dan respons. `internal/utils`: helper JWT dan utilitas.
- `docs/swagger.*` dan `docs/docs.go`: keluaran generator Swagger.
- Jika alur bisnis melibatkan beberapa repository, gunakan service yang mengorkestrasi satu transaksi; jangan taruh aturan stok di handler. Tidak perlu merombak modul lain untuk memperkenalkan pola ini.

## Aturan bisnis yang harus dijaga

- MVP: satu perusahaan, satu gudang, pengguna internal; role admin operasional, sales, pemilik. Detail izin mengikuti tabel FRD.
- Alur: Draft → Confirmed → Shipped → Completed. Pembatalan hanya Draft/Confirmed; status akhir tidak diubah mundur. Jangan hapus pesanan permanen.
- Stok tersedia = fisik − reservasi. Konfirmasi mereservasi; pengiriman mengurangi fisik dan reservasi; pembatalan Confirmed melepas reservasi.
- Pemeriksaan stok, mutasi, status, dan audit harus atomik dan aman terhadap request bersamaan serta retry.
- Harga dan total dihitung backend. Uang target berupa rupiah bulat; hindari floating point untuk uang baru. Migrasi data harga lama perlu aturan eksplisit, bukan pembulatan diam-diam.
- Simpan snapshot informasi transaksi. Master data yang digunakan transaksi dinonaktifkan; jangan merusak riwayat.
- Penjualan laporan hanya Completed berdasarkan waktu selesai; nilai item setelah diskon, tanpa ongkos kirim. Jangan gunakan harga jual sebagai modal.
- Pembayaran, retur, multi gudang, dan portal pelanggan di luar MVP. Jangan menambahkannya tanpa permintaan.

## Cara mengerjakan perubahan

- Kerjakan satu irisan kebutuhan hingga lengkap: skema/migrasi, logika, API, pengujian yang relevan, dan dokumentasi kontrak.
- Pertahankan struktur yang ada; hindari refactor luas, dependency baru, atau upgrade versi tanpa kebutuhan tugas.
- Perubahan skema harus melalui migrasi yang terdokumentasi.
- Jangan menganggap data historis Northwind sebagai Completed atau mengurangi stoknya lagi tanpa strategi migrasi.
- Validasi input dan relasi; cek keberadaan objek pada update/delete. Terapkan role serta kepemilikan di backend.
- Respons error tidak membocorkan SQL, secret, atau token. Log teknis berbeda dari audit bisnis.
- Untuk pengembangan frontend beda origin, tentukan konfigurasi CORS sesuai kebutuhan; jangan membuka semua origin secara otomatis.

## Perintah dan verifikasi

- Unduh dependensi dengan `go mod download`. Build dengan `go build ./...`.
- Jalankan API dengan `go run .` atau `air -c .air.windows.toml` untuk live reload di Windows. Siapkan `DB_PATH_NEON` dan `JWT_SECRET` sesuai [README](README.md).
- Format hanya berkas Go yang berubah: `gofmt -w <files>`.
- Jalankan tes paket yang relevan dahulu, lalu `go test ./...` untuk perubahan Go lintas modul/kontrak sebelum selesai. Jalankan `go vet ./...` jika perubahan logika atau API memerlukannya.
- Isi `NORTHWIND_TEST_POSTGRES` dengan URL database tes lalu jalankan `go test ./test/integration`. Tanpa variabel itu, tes integrasi PostgreSQL dilewati meski `go test ./...` lulus.
- Tes penting mencakup rollback, stok bersamaan, retry/idempotensi, transisi status, otorisasi, dan total uang.
- Jika route/request/response berubah, perbarui anotasi lalu jalankan `swag init -g main.go -o ./docs --exclude ./tmp` bila tool tersedia. Jangan mengklaim Swagger diperbarui jika generator tidak dijalankan.
- Perubahan dokumentasi saja cukup diperiksa isi, tautan lokal, dan diff; tidak perlu menjalankan tes Go.
- Jika pemeriksaan gagal karena lingkungan, laporkan kendala dan pemeriksaan yang belum dilakukan; jangan menganggap lulus.

## Hemat konteks dan serah terima

- Gunakan `rg` untuk mencari simbol, baca potongan file yang dibutuhkan, dan batasi output. Hindari dump seluruh source, Swagger hasil generator, `go.sum`, atau log.
- Tidak perlu membaca ulang file yang belum berubah dan sudah dipahami. Jangan menjalankan ulang pemeriksaan yang sudah lulus tanpa perubahan relevan.
- Gunakan agen tambahan hanya jika pengguna meminta atau instruksi yang berlaku mengharuskannya.
- Setelah pekerjaan material, perbarui `docs/PROJECT_STATUS.md` secara singkat: yang benar-benar selesai, verifikasi, kendala, dan langkah berikutnya. Ganti informasi usang; jangan jadikan transkrip percakapan.
- Jawaban akhir ringkas: hasil, file utama, verifikasi, dan batasan yang masih ada. Jangan mengklaim seluruh FRD selesai hanya karena satu tahap selesai.
