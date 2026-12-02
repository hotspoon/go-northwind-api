# Status proyek

Terakhir diperbarui 1 Desember 2026.

## Mulai dari sini

API Go/Gin/SQLite untuk Sistem Operasional Distributor internal. Untuk mulai bekerja, baca status ini, pilih satu rujukan sesuai tugas, lalu verifikasi route, kode, dan tes yang terkait. FRD menetapkan perilaku target dan status ini merangkum implementasi yang terverifikasi.

| Kebutuhan | Rujukan |
| --- | --- |
| Gambaran proyek, tujuan bisnis, dan alur dari stok masuk sampai penjualan | [BRD](BRD-sistem-operasional-distributor.md) dan [diagram proses bisnis](DIAGRAM_PROSES_BISNIS.md) |
| Demo lokal dan pengujian penerimaan manual | [Panduan demo dan UAT](PANDUAN_DEMO_UAT.md) |
| Aturan bisnis, izin, dan kriteria penerimaan | [FRD v1.0](FRD-sistem-operasional-distributor.md) |
| Urutan kerja dan checklist tiap tahap | [Rencana implementasi API](API_IMPLEMENTATION_PLAN.md) |
| Skema, constraint, dan strategi data Northwind | [Rancangan database MVP](DB_DESIGN_MVP.md) |
| Kontrak akun, sesi, dan otorisasi | [Auth](AUTH_API.md) dan [Akses bisnis](BUSINESS_ACCESS.md) |
| Kontrak dan uji manual produk | [Master produk](PRODUCT_MASTER_PLAN.md) |

## Kondisi terverifikasi

- Akun dan sesi tersedia. Middleware memeriksa akun aktif dan role terkini. Manajemen akun khusus admin. Pemilik hanya baca. Sales dibatasi ke katalog dan pelanggan aktif, perubahan pelanggan tanggung jawabnya, serta pesanan sendiri dan ringkasannya.
- Master produk mendukung satuan, harga jual integer rupiah, batas stok minimum, validasi kategori/supplier aktif, dan aktivasi/nonaktivasi. Saldo MVP hanya baca dari API produk. Perubahan produk dan audit atomik. Admin mengisi harga rupiah produk legacy secara manual.
- Tahap 1 selesai. Admin dapat mengubah status pelanggan, kategori, supplier, dan kurir lewat `PATCH /:id/active` pada masing-masing resource. Create/update memvalidasi nama dan menyimpan audit secara atomik. Pengulangan status tidak menambah audit.
- Tahap 3 selesai. Draft MVP dibuat, dibaca, dan diubah lewat `/sales-orders` dengan item, snapshot, total rupiah, audit, dan kontrol versi. Draft memberi peringatan stok tanpa reservasi. `/orders` tetap melayani histori Northwind dengan penulisan legacy khusus admin.
- Tabel saldo, mutasi, penerimaan, penyesuaian, dan audit sudah tersedia. API saldo, penerimaan, penyesuaian, dan riwayat mutasi tersedia. API wilayah, teritori, penjualan per wilayah, kinerja karyawan, dan estimasi laba produk sudah dipensiunkan.

- Tahap 4 selesai. Admin dapat konfirmasi, batal, kirim, dan selesaikan pesanan MVP. Status, riwayat, stok, audit, dan hasil retry tersimpan atomik. Detail pesanan menampilkan riwayat transisi.

- Tahap 5 menyediakan daftar pesanan MVP, filter produk dan pelanggan, pembacaan audit bagi admin/pemilik, serta dashboard dan laporan operasional. Laporan penjualan memakai Completed berdasarkan waktu selesai, dengan nilai item neto dan ongkir terpisah. Detail kontrak dan kompatibilitas ada di [rencana API](API_IMPLEMENTATION_PLAN.md#5-audit-laporan-dan-penerimaan-mvp).

## Development dan verifikasi

- Daftar pesanan MVP menerima filter customer_id untuk riwayat pelanggan frontend. Filter cocok persis dan tetap dibatasi kepemilikan sales. Tes penerimaan, go test ./..., go vet ./..., dan Swagger lulus.

- Integrasi frontend Tahap 1 memakai PUT kategori tanpa field picture. API mempertahankan gambar yang ada jika field dihilangkan dan menerima null untuk mengosongkannya. Tes regresi integrasi katalog lulus dan Swagger diregenerasi.

- Tes penerimaan Tahap 5 lulus pada SQLite sementara. Alur mencakup penerimaan stok, konfirmasi, pengiriman, penyelesaian, pembatalan, angka laporan setelah diskon, pembatasan data per sales, audit, dan penolakan akun nonaktif. Regresi `go test ./...` dan `go vet ./...` lulus. Swagger diregenerasi dan kontrak route baru diperiksa.

- Tes Tahap 4 lulus untuk perebutan stok, rollback audit, relasi nonaktif, validasi waktu, dan retry. Regresi `go test ./...`, `go vet ./...`, dan Swagger lulus.

- Tes 3B–3D lulus (retry, rollback, kepemilikan, snapshot, uang, dan konflik versi bersamaan). `go test ./...`, `go vet ./...`, dan Swagger lulus.

- Tahap 2D menyediakan GET `/api/v1/stock-movements` untuk admin/pemilik. Tes filter tanggal Jakarta, pagination, akses, dan rekonsiliasi saldo lulus. `go test ./...`, `go vet ./...`, dan Swagger tahap 2 lulus.

- Tahap 2C tersedia melalui GET/POST `/api/v1/stock-adjustments`. Tes mencakup batas reservasi, konkurensi, audit rollback, replay, dan koreksi penerimaan. Tes integrasi, `go test ./...`, `go vet ./...`, dan Swagger lulus.

- Tahap 2B tersedia melalui GET/POST `/api/v1/stock-receipts`. Stok fisik, mutasi, audit, dan hasil retry disimpan atomik. Tes khusus, `go test ./...`, `go vet ./...`, dan Swagger lulus.

- `GET /api/v1/inventory` tersedia untuk admin dan pemilik. Endpoint memakai saldo MVP, filter `low_stock` dan `is_active`, serta pagination `limit`/`offset`. Saldo hilang tampil sebagai `null`. Tes khusus inventory dan replay migrasi pembukaan lulus. Regresi awal gagal pada suite integrasi dan tidak terulang saat dijalankan ulang. `go vet ./...` dan Swagger lulus.

- Tes integrasi HTTP berada di [`test/integration`](../test/integration) dan dapat dijalankan dengan `go test ./test/integration`. Tes konfigurasi dan migrasi berada di paket masing-masing.
- Tahap 1 terverifikasi pada SQLite sementara melalui tes role, validasi, dan rollback audit. `go test ./...`, `go vet ./...`, dan regenerasi Swagger lulus. Skema yang ada sudah mendukung perubahan ini.

- Pensiun API Northwind terverifikasi lewat tes HTTP 404, pemeriksaan Swagger hasil regenerasi, `go test ./...`, dan `go vet ./...`.
- API dan runner harus memakai `DB_PATH` yang sama. `tmp/dev-migrations.db` sudah dimigrasi sampai 009. Startup memvalidasi skema. Runner menerapkan transaksi per migrasi dan memverifikasi checksum. Gunakan DB sementara untuk tes mutasi dan migrasi.
- Verifikasi implementasi master produk terakhir mencakup `go test ./...`, `go vet ./...`, dan regenerasi Swagger. Migrasi 009 diuji pada SQLite sementara sebelum diterapkan di development.
- Air terakhir merespons `/healthz` dan Swagger dengan HTTP 200. Instance yang dijalankan agen kemudian dihentikan agar pengguna bisa menjalankan Air dari Warp. Perintah dan konfigurasi ada di [README](../README.md).

## Pekerjaan berikutnya

Implementasi backend sampai Tahap 5. Laporan laba menunggu sumber harga modal dan metode biaya. Frontend dan deployment berada di luar checklist implementasi API ini.
