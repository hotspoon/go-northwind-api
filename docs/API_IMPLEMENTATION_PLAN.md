# Rencana API operasional distributor

Urutan ini mengikuti [FRD v1.0](FRD-sistem-operasional-distributor.md) dan [status proyek](PROJECT_STATUS.md). Master produk sudah tersedia dan migrasi 009 sudah diterapkan di development. Semua path di bawah memakai prefix `/api/v1`. Centang butir setelah hasilnya terverifikasi.

## 1. Selesaikan master data yang sudah ada

- [ ] Lengkapi create/update pelanggan, kategori, supplier, dan kurir dengan validasi serta audit yang belum tercakup. Tetapkan kontrak pengaktifan kembali dan pertahankan penonaktifan yang menjaga riwayat.
- [ ] Uji admin, pemilik, dan sales sesuai matriks FRD. Uji kepemilikan pelanggan, ID tidak ditemukan, serta rollback jika audit gagal. Gunakan produk sebagai pola referensi.

## 2. Persediaan dan mutasi

- [ ] `GET /inventory`: baca saldo MVP, tampilkan fisik, reservasi, tersedia = fisik − reservasi, dan filter stok rendah (`tersedia <= batas minimum`). Rekonsiliasi saldo pembukaan yang sudah tercatat dan pastikan penerapan migrasi ulang tidak menggandakan stok.
- [ ] `GET/POST /stock-receipts`: validasi supplier, referensi unik, tanggal, produk, dan kuantitas positif. Simpan penerimaan, kenaikan saldo, mutasi, dan audit dalam satu transaksi.
- [ ] `GET/POST /stock-adjustments`: wajibkan alasan dan validasi referensi penerimaan jika merupakan koreksi. Tolak saldo fisik di bawah reservasi. `GET /stock-movements` menampilkan riwayat beserta referensi dan pelaku.
- [ ] Terima 20 barang dan ulangi request dengan kunci dan payload yang sama. Saldo naik tepat 20. Kunci sama dengan payload berbeda ditolak. Uji kegagalan salah satu item, koreksi yang melanggar reservasi, serta operasi bersamaan (AC-10, AC-14).

## 3. Draft pesanan MVP

- [ ] Siapkan `POST /orders`, `PUT /orders/:id`, dan pembacaan detail MVP. Tentukan kompatibilitas jalur legacy sebelum mengganti kontrak. Pertahankan histori Northwind dan gunakan akun saat membuat pesanan untuk menentukan penanggung jawab.
- [ ] Validasi pelanggan dan produk aktif, item unik, kuantitas, serta tanggal. Wajibkan harga rupiah yang sudah ditetapkan untuk produk yang dipilih. Simpan snapshot pelanggan, alamat, dan harga. Hitung diskon serta total integer di backend sesuai FRD.
- [ ] Uji draft multi-item tanpa mutasi stok, rollback item gagal, replay create, konflik versi, akses lintas sales, serta snapshot tetap saat harga katalog berubah (AC-01, AC-02, AC-08, AC-09, AC-16).

## 4. Transisi dan pengiriman

- [ ] `POST /orders/:id/confirm` mereservasi seluruh item secara atomik. `POST /orders/:id/cancel` hanya untuk Draft/Confirmed, dengan alasan dan pelepasan reservasi jika diperlukan.
- [ ] `POST /orders/:id/ship` mengurangi fisik dan reservasi sekaligus. `POST /orders/:id/complete` mencatat waktu selesai. Simpan status, saldo, mutasi, dan audit yang relevan dalam satu transaksi. Lindungi retry dan tolak perubahan mundur atau edit item setelah konfirmasi.
- [ ] Uji dua pesanan masing-masing 6 dengan fisik 10. Hanya satu konfirmasi berhasil. Setelah konfirmasi, fisik 10, reservasi 6, tersedia 4. Cabang pembatalan menghasilkan fisik 10 dan reservasi 0. Cabang pengiriman menghasilkan fisik 4 dan reservasi 0, termasuk setelah retry. Uji penolakan konfirmasi untuk produk yang dinonaktifkan (AC-03–AC-07, AC-13).

## 5. Audit, laporan, dan penerimaan MVP

- [ ] `GET /audit-logs` menyediakan riwayat untuk admin dan pemilik sesuai FRD. Lengkapi daftar dan filter dashboard sesuai cakupan role.
- [ ] Selaraskan laporan ke Completed berdasarkan waktu selesai dan nilai item bersih setelah diskon. Pisahkan ongkos kirim. Tunda laporan laba sampai sumber modal dan metode biaya disepakati.
- [ ] Uji laporan lintas periode, pengecualian pesanan belum selesai/batal, scope sales, dan penolakan akun nonaktif (AC-11, AC-12, AC-15). Jalankan alur penerimaan → draft → konfirmasi → kirim → selesai serta cabang pembatalan.

## Pemeriksaan tiap tahap

- [ ] Cocokkan kontrak, izin, dan status error dengan FRD. Catat perubahan kompatibilitas sebelum mengubah jalur yang dipakai klien.
- [ ] Jika skema berubah, gunakan migrasi baru. Uji pada SQLite sementara dan database development terpisah dengan `DB_PATH` eksplisit, termasuk jalur upgrade dari migrasi 009.
- [ ] Jalankan tes paket terkait, `go test ./...`, dan `go vet ./...` untuk perubahan logika/API. Uji rollback, retry, konkurensi, serta hak akses yang relevan.
- [ ] Regenerasi Swagger setelah perubahan kontrak. Periksa route, payload, dan status respons. Catat hasil serta batasannya di status proyek.
