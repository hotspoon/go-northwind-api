# BRD — Sistem Operasional Distributor

| Informasi | Nilai |
| --- | --- |
| Versi | 1.0 |
| Tanggal | 1 Desember 2026 |
| Cakupan | Operasional internal satu perusahaan distributor dengan satu gudang |
| Acuan kebutuhan | [FRD v1.0](FRD-sistem-operasional-distributor.md) |

## Ringkasan bisnis

Distributor menerima barang dari supplier dan menjualnya ke pelanggan usaha seperti toko, kafe, dan restoran. Sistem membantu tim mengetahui barang yang masih bisa dijual, pesanan yang perlu ditindaklanjuti, dan penjualan yang sudah selesai.

Sales atau admin mencatat pesanan pelanggan. Admin memastikan seluruh barang tersedia sebelum mengalokasikannya, mencatat pengiriman, lalu menandai pesanan selesai saat pelanggan menerima barang. Pemilik memantau pesanan aktif, stok rendah, dan penjualan selesai. [Lihat diagram dan contoh satu transaksi](DIAGRAM_PROSES_BISNIS.md).

## Tujuan dan ukuran keberhasilan

| ID | Kebutuhan bisnis | Ukuran keberhasilan | Acuan |
| --- | --- | --- | --- |
| BR-01 | Setiap orang bekerja sesuai kewenangannya. | Admin mengelola akun, sales hanya melihat pesanan dan ringkasan penjualannya sendiri, pemilik dapat memantau seluruh perusahaan dengan akses baca. Akses akun nonaktif ditolak. | FR-01, FR-07, FR-08 |
| BR-02 | Tim memakai data pelanggan, produk, dan mitra yang konsisten. | Master aktif tersedia untuk transaksi sesuai peran. Penonaktifan master mempertahankan riwayat transaksi yang telah menggunakannya. | FR-02 |
| BR-03 | Tim mengetahui jumlah barang yang masih bisa dijanjikan ke pelanggan. | Stok fisik, reservasi, dan stok tersedia dapat diperiksa. Dua pesanan bersamaan tidak bisa mengalokasikan unit yang sama. | FR-03, FR-05 |
| BR-04 | Setiap pesanan punya penanggung jawab dan jejak proses. | Tim dapat melihat pelanggan, alamat, item, harga saat dipesan, total, status, dan riwayat. Pesanan yang batal menyimpan alasan. | FR-04–FR-07 |
| BR-05 | Pemilik bisa menilai hasil penjualan dan antrean operasional. | Dashboard menunjukkan penjualan dan jumlah pesanan selesai, pesanan aktif per status, dan stok rendah. Laporan penjualan menghitung nilai item setelah diskon menurut tanggal penyelesaian. | FR-08 |
| BR-06 | Perubahan penting dapat ditelusuri. | Admin dan pemilik dapat melihat pelaku, waktu, objek, dan perubahan yang dicatat dalam audit. | FR-09 |

Ukuran tersebut adalah kriteria penerimaan operasional. FRD tidak menetapkan target numerik seperti persentase penghematan waktu atau pertumbuhan penjualan.

## Pihak yang terlibat

| Pihak | Tanggung jawab dan kebutuhan |
| --- | --- |
| Admin operasional | Mengelola akun dan master, mencatat penerimaan dan penyesuaian stok, meninjau diskon dan ongkos kirim, mengonfirmasi, mengirim, menyelesaikan, atau membatalkan pesanan. |
| Sales | Memilih pelanggan dan produk aktif, membuat draft, mengubah draft dan pelanggan dalam tanggung jawabnya, serta memantau pesanan dan ringkasannya sendiri. |
| Pemilik | Membaca data operasional, dashboard, laporan, dan audit perusahaan. |
| Supplier | Menyerahkan barang. Tim internal mencatat penerimaannya. |
| Kurir | Mengantar barang. Tim internal mencatat kurir, waktu kirim, dan referensi bila tersedia. |
| Pelanggan usaha | Memesan dan menerima barang. Tim internal mencatat pesanan serta waktu penerimaan. |

## Cakupan MVP

- **Akun internal dan master data.** Admin mengelola akun, pelanggan, produk, kategori, supplier, dan kurir. Data master yang pernah dipakai dapat dinonaktifkan dengan riwayat tetap terbaca.
- **Persediaan.** Admin mencatat barang masuk dan selisih stok. Sistem menyimpan riwayat mutasi dan menunjukkan stok fisik, reservasi, stok tersedia, serta indikator stok rendah.
- **Pesanan.** Tim membuat draft dengan snapshot harga, pelanggan, dan alamat. Admin mengonfirmasi, mengirim satu pesanan sekaligus, mencatat penerimaan pelanggan, atau membatalkan sebelum pengiriman.
- **Pemantauan.** Pemilik dan admin memantau antrean, stok rendah, penjualan selesai, dan audit. Sales mendapat ringkasan penjualan pribadi.

Portal pelanggan, purchase order, pembayaran dan piutang, akuntansi dan pajak, retur, pengiriman sebagian, multi gudang, batch atau tanggal kedaluwarsa, serta integrasi kurir berada di luar MVP. Laporan laba menunggu pencatatan harga modal dan metode biaya yang disepakati.

## Aturan bisnis utama

1. **Stok tersedia = stok fisik − reservasi.** Draft tidak mengubah stok. Konfirmasi mengalokasikan seluruh item sekaligus. Pengiriman mengurangi stok fisik dan reservasi. Pembatalan pesanan terkonfirmasi melepas reservasi.
2. **Perubahan stok memiliki referensi dan alasan yang dapat ditelusuri.** Penerimaan menambah stok fisik. Penyesuaian beralasan dapat memperbaiki selisih atau mengoreksi penerimaan, dengan stok fisik tetap minimal sebesar jumlah terreservasi. Pengulangan aksi yang sama dengan kunci dan payload identik tidak menggandakan mutasi.
3. **Harga dan total dihitung backend dalam rupiah bulat.** Harga item disalin dari katalog ke pesanan. Admin dapat meninjau diskon per item dan ongkos kirim selama pesanan masih draft. Total pesanan adalah nilai item setelah diskon ditambah ongkos kirim.
4. **Status menentukan tindakan berikutnya.** Draft dan Confirmed dapat dibatalkan dengan alasan. Pengiriman hanya dari Confirmed dan penyelesaian hanya dari Shipped. Completed dan Cancelled merupakan status akhir.
5. **Penjualan dihitung saat pelanggan menerima barang.** Completed menandakan penerimaan. Penjualan dikelompokkan berdasarkan waktu selesai di Jakarta. Ongkos kirim dan total pesanan ditampilkan terpisah dari nilai penjualan neto.

## Penerimaan bisnis

| Skenario | Hasil yang diharapkan |
| --- | --- |
| Terima 20 unit, lalu kirim ulang permintaan identik. | Stok fisik bertambah tepat 20 dan tercatat sebagai satu penerimaan. |
| Konfirmasi dua pesanan masing-masing 6 unit saat tersedia 10 unit. | Maksimal satu terkonfirmasi. Pesanan yang gagal tetap Draft tanpa perubahan saldo. |
| Batalkan pesanan Confirmed. | Fisik tetap, reservasi dilepas, dan alasan pembatalan tercatat. |
| Kirim pesanan Confirmed, kemudian tandai diterima. | Fisik dan reservasi berkurang sekali saat dikirim. Penjualan masuk laporan saat Completed. |
| Ganti harga katalog atau nonaktifkan produk setelah transaksi. | Harga dan identitas pada dokumen transaksi historis tetap terbaca. |
| Sales mencoba melihat pesanan sales lain atau akun yang nonaktif mencoba mengakses API. | Akses ditolak sesuai cakupan akun. |

Detail kriteria dan skenario teknis tersedia di [FRD](FRD-sistem-operasional-distributor.md#11-skenario-penerimaan-minimum).

## Kondisi proyek

Backend telah menyelesaikan Tahap 1–5 dengan pengujian integrasi. Frontend dan deployment berada di luar capaian backend tersebut. [Status implementasi](PROJECT_STATUS.md) dan [rencana serta kontrak API](API_IMPLEMENTATION_PLAN.md).
