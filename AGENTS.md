# Panduan kerja agen

## Mulai dengan konteks minimum

- Gunakan bahasa Indonesia untuk komunikasi dan dokumentasi bisnis.
- Baca `docs/PROJECT_STATUS.md` terlebih dahulu. Baca bagian FRD yang relevan dengan tugas, bukan seluruh repository.
- Acuan kebutuhan: `docs/FRD-sistem-operasional-distributor.md`, versi 1.0, telah disetujui pengguna pada 6 November 2026. Jangan meminta persetujuan ulang untuk aturan yang sudah tercantum; jika ada konflik atau kebutuhan baru yang material, jelaskan dan klarifikasi.
- FRD adalah perilaku target, bukan bukti fitur sudah diimplementasikan. Verifikasi kode sebelum menyatakan kemampuan API.
- Cek `git status --short` sebelum mengedit. Pertahankan perubahan pengguna; jangan reset, overwrite, commit, atau push perubahan lain tanpa instruksi.

## Peta kode

- Stack: Go (versi di `go.mod`), Gin, `database/sql`, SQLite `modernc.org/sqlite`, JWT, zerolog, swag.
- `main.go`: startup dan shutdown. `internal/config`: konfigurasi dan koneksi DB.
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
- Perubahan skema harus melalui migrasi yang terdokumentasi. Jangan menjalankan migrasi atau tes mutasi pada `northwind.db` asli. Gunakan database sementara/terpisah dan `DB_PATH` eksplisit.
- Jangan menganggap data historis Northwind sebagai Completed atau mengurangi stoknya lagi tanpa strategi migrasi.
- Validasi input dan relasi; cek keberadaan objek pada update/delete. Terapkan role serta kepemilikan di backend.
- Respons error tidak membocorkan SQL, secret, atau token. Log teknis berbeda dari audit bisnis.
- Untuk pengembangan frontend beda origin, tentukan konfigurasi CORS sesuai kebutuhan; jangan membuka semua origin secara otomatis.
- Jangan membuka `.env`, isi database, atau log besar tanpa kebutuhan. Jangan mencetak secret atau token.

## Verifikasi

- Format hanya berkas Go yang berubah: `gofmt -w <files>`.
- Jalankan tes paket yang relevan dahulu, lalu `go test ./...` untuk perubahan Go lintas modul/kontrak sebelum selesai. Jalankan `go vet ./...` jika perubahan logika atau API memerlukannya.
- Tes penting: rollback, stok bersamaan, retry/idempotensi, transisi status, otorisasi, dan total uang. Pakai database sementara, bukan database proyek.
- Jika route/request/response berubah, perbarui anotasi lalu jalankan `swag init -g main.go -o ./docs` bila tool tersedia. Jangan mengklaim Swagger diperbarui jika generator tidak dijalankan.
- Perubahan dokumentasi saja cukup diperiksa isi, tautan lokal, dan diff; tidak perlu menjalankan tes Go.
- Jika pemeriksaan gagal karena lingkungan, laporkan kendala dan pemeriksaan yang belum dilakukan; jangan menganggap lulus.

## Hemat konteks dan serah terima

- Gunakan `rg` untuk mencari simbol, baca potongan file yang dibutuhkan, dan batasi output. Hindari dump seluruh source, Swagger hasil generator, `go.sum`, atau log.
- Tidak perlu membaca ulang file yang belum berubah dan sudah dipahami. Jangan menjalankan ulang pemeriksaan yang sudah lulus tanpa perubahan relevan.
- Gunakan agen tambahan hanya jika pengguna meminta atau instruksi yang berlaku mengharuskannya.
- Setelah pekerjaan material, perbarui `docs/PROJECT_STATUS.md` secara singkat: yang benar-benar selesai, verifikasi, kendala, dan langkah berikutnya. Ganti informasi usang; jangan jadikan transkrip percakapan.
- Jawaban akhir ringkas: hasil, file utama, verifikasi, dan batasan yang masih ada. Jangan mengklaim seluruh FRD selesai hanya karena satu tahap selesai.
