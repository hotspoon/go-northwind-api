# Status proyek

Terakhir diperbarui 27 November 2026.

## Mulai dari sini

API Go/Gin/SQLite untuk Sistem Operasional Distributor internal. Untuk mulai bekerja, baca status ini, pilih satu rujukan sesuai tugas, lalu verifikasi route, kode, dan tes yang terkait. FRD menetapkan perilaku target dan status ini merangkum implementasi yang terverifikasi.

| Kebutuhan | Rujukan |
| --- | --- |
| Aturan bisnis, izin, dan kriteria penerimaan | [FRD v1.0](FRD-sistem-operasional-distributor.md) |
| Urutan kerja dan checklist tiap tahap | [Rencana implementasi API](API_IMPLEMENTATION_PLAN.md) |
| Skema, constraint, dan strategi data Northwind | [Rancangan database MVP](DB_DESIGN_MVP.md) |
| Kontrak akun, sesi, dan otorisasi | [Auth](AUTH_API.md) dan [Akses bisnis](BUSINESS_ACCESS.md) |
| Kontrak dan uji manual produk | [Master produk](PRODUCT_MASTER_PLAN.md) |

## Kondisi terverifikasi

- Akun dan sesi tersedia. Middleware memeriksa akun aktif dan role terkini. Manajemen akun khusus admin. Pemilik hanya baca. Sales dibatasi ke katalog dan pelanggan aktif, perubahan pelanggan tanggung jawabnya, serta pesanan sendiri dan ringkasannya.
- Master produk mendukung satuan, harga jual integer rupiah, batas stok minimum, validasi kategori/supplier aktif, dan aktivasi/nonaktivasi. Saldo MVP hanya baca dari API produk. Perubahan produk dan audit atomik. Admin mengisi harga rupiah produk legacy secara manual.
- Pelanggan, kategori, supplier, dan kurir punya route CRUD dengan penonaktifan. Kontrak pengaktifan kembali, validasi, dan cakupan audit create/update masih perlu dilengkapi per master.
- `/orders` masih memakai header/detail Northwind legacy. Penulisan khusus admin. Draft MVP beritem, reservasi, dan transisi status belum tersedia. Penghapusan pesanan permanen ditolak.
- Tabel saldo, mutasi, penerimaan, penyesuaian, dan audit sudah tersedia. API persediaan operasional dan pembacaan audit belum tersedia. `/reports/sales-summary` memakai `SalesOrders` Completed, waktu `CompletedAt`, dan nilai item neto tanpa ongkir. Laporan lain yang masih tersedia memakai data legacy. API wilayah, teritori, penjualan per wilayah, kinerja karyawan, dan estimasi laba produk sudah dipensiunkan.

## Development dan verifikasi

- Pensiun API Northwind terverifikasi lewat tes HTTP 404, pemeriksaan Swagger hasil regenerasi, `go test ./...`, dan `go vet ./...`.
- API dan runner harus memakai `DB_PATH` yang sama. `tmp/dev-migrations.db` sudah dimigrasi sampai 009. Startup memvalidasi skema. Runner menerapkan transaksi per migrasi dan memverifikasi checksum. Gunakan DB sementara untuk tes mutasi dan migrasi.
- Verifikasi implementasi master produk terakhir mencakup `go test ./...`, `go vet ./...`, dan regenerasi Swagger. Migrasi 009 diuji pada SQLite sementara sebelum diterapkan di development.
- Air terakhir merespons `/healthz` dan Swagger dengan HTTP 200. Instance yang dijalankan agen kemudian dihentikan agar pengguna bisa menjalankan Air dari Warp. Perintah dan konfigurasi ada di [README](../README.md).

## Pekerjaan berikutnya

1. Lengkapi master pelanggan, kategori, supplier, dan kurir per irisan.
2. Buat `GET /inventory`, lalu penerimaan, penyesuaian, dan riwayat stok.
3. Lanjutkan draft beritem, transisi pesanan dengan mutasi stok atomik, lalu pembacaan audit dan penyelarasan laporan. Gunakan [checklist penerimaan](API_IMPLEMENTATION_PLAN.md).
