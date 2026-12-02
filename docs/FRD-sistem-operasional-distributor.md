# FRD — Sistem Operasional Distributor

Versi: 1.0 — rancangan awal  
Tanggal: 5 November 2026  
Status: Usulan kebutuhan untuk meninjau alur sebelum implementasi

## 1. Tujuan produk

Aplikasi internal untuk distributor yang menjual barang ke toko, kafe, restoran, atau pelanggan usaha lainnya. Aplikasi membantu tim mencatat pesanan, menjaga persediaan, menyiapkan pengiriman, dan memantau penjualan dalam satu tempat.

Hasil yang ingin dicapai:

- Setiap pesanan memiliki pelanggan, penanggung jawab, item, harga, dan status yang jelas.
- Stok yang sudah dialokasikan ke pesanan tidak dapat dijual dua kali.
- Tim dapat menelusuri siapa yang mengubah pesanan dan persediaan.
- Pemilik dapat melihat penjualan berdasarkan transaksi yang benar-benar selesai.

Dokumen ini menjelaskan perilaku target. Fitur yang dijelaskan belum semuanya tersedia di API saat ini. Keputusan operasional di bawah merupakan asumsi MVP yang dapat direvisi sebelum pengembangan.

## 2. Batas MVP dan asumsi

| Aspek | Keputusan awal |
| --- | --- |
| Organisasi | Satu perusahaan distributor, satu gudang |
| Pengguna | Internal perusahaan; pelanggan belum login sendiri |
| Produk | Barang satuan dengan kuantitas bilangan bulat; belum ada konversi dus ke satuan |
| Mata uang | IDR; nilai uang disimpan dan dihitung sebagai rupiah bulat, bukan floating point |
| Harga | Satu harga jual per produk; diskon per item dalam persen, maksimal dua desimal |
| Pengiriman | Satu pesanan dikirim sekaligus; belum ada pengiriman sebagian |
| Pembayaran | Pencatatan pembayaran dan piutang di luar MVP; selesai berarti diterima pelanggan, bukan lunas |
| Persediaan | Stok fisik, stok direservasi, dan stok tersedia dibedakan |
| Pembelian | MVP mencatat penerimaan barang langsung dari supplier; belum ada purchase order |
| Waktu | Timestamp disimpan secara konsisten; tanggal dan batas periode bisnis mengikuti Asia/Jakarta |
| Data awal | Northwind digunakan untuk demo; data historis perlu pemetaan sebelum dipakai dengan aturan baru |

Di luar MVP: portal B2B, payment gateway, akuntansi, pajak, retur, pengiriman sebagian, multi gudang, batch/kedaluwarsa, harga bertingkat, dan integrasi kurir. Dokumen pesanan atau surat jalan sederhana dapat ditambahkan setelah alur inti stabil.

## 3. Aktor dan hak akses

| Aktivitas | Admin operasional | Sales | Pemilik |
| --- | --- | --- | --- |
| Kelola akun, role, dan status akun | Ya | Tidak | Tidak |
| Kelola produk, kategori, supplier, kurir | Ya | Lihat katalog aktif | Lihat |
| Kelola pelanggan | Semua | Buat; ubah pelanggan tanggung jawabnya | Lihat semua |
| Membuat dan mengubah draft pesanan | Semua | Pesanan sendiri | Tidak |
| Konfirmasi dan batalkan pesanan | Semua | Tidak | Tidak |
| Kirim dan selesaikan pesanan | Semua | Tidak | Tidak |
| Menerima barang dan menyesuaikan stok | Ya | Tidak | Tidak |
| Melihat pesanan | Semua | Pesanan sendiri | Semua |
| Laporan dan audit | Semua | Ringkasan penjualan sendiri | Semua |

Sales boleh memilih pelanggan aktif untuk membuat pesanan, tetapi tidak boleh membaca pesanan milik sales lain. Identitas penanggung jawab diambil dari akun saat membuat pesanan; perubahan penanggung jawab hanya oleh admin dan tercatat di audit. Role pemilik dibuat hanya baca untuk MVP. Seluruh pembatasan diperiksa di backend, termasuk akses melalui ID langsung.

## 4. Alur utama

```mermaid
flowchart TD
    A[Admin menyiapkan master data] --> B[Catat stok awal atau penerimaan supplier]
    B --> C[Sales atau admin memilih pelanggan]
    C --> D[Buat draft berisi produk dan kuantitas]
    D --> E[Backend menghitung harga dan total]
    E --> F[Admin mengonfirmasi pesanan]
    F --> G{Stok tersedia cukup?}
    G -- Tidak --> D
    G -- Ya --> H[Reservasi stok dan kunci detail pesanan]
    H --> I[Admin menyiapkan dan mengirim barang]
    I --> J[Kurangi stok fisik dan lepaskan reservasi]
    J --> K[Admin mencatat barang diterima pelanggan]
    K --> L[Pesanan selesai dan masuk laporan penjualan]
    H --> M[Batalkan sebelum dikirim]
    M --> N[Lepaskan reservasi dan catat alasan]
```

Contoh: stok fisik kopi 100, reservasi 0, tersedia 100. Pesanan 20 dikonfirmasi: fisik tetap 100, reservasi 20, tersedia 80. Saat dikirim: fisik 80, reservasi 0, tersedia 80. Jika dibatalkan sebelum dikirim: fisik kembali tetap 100, reservasi 0, tersedia 100.

## 5. Status pesanan

| Status awal | Aksi | Status akhir | Dampak dan syarat |
| --- | --- | --- | --- |
| — | Buat | Draft | Belum memengaruhi stok |
| Draft | Ubah item/alamat | Draft | Hitung ulang total; belum memengaruhi stok |
| Draft | Konfirmasi | Confirmed | Validasi lengkap dan reservasi seluruh item sekaligus |
| Draft | Batalkan | Cancelled | Wajib alasan; tanpa perubahan stok |
| Confirmed | Batalkan | Cancelled | Wajib alasan; lepas seluruh reservasi |
| Confirmed | Kirim | Shipped | Wajib kurir dan tanggal kirim; kurangi fisik dan reservasi |
| Shipped | Tandai diterima | Completed | Catat waktu penerimaan; masuk laporan penjualan |

Completed dan Cancelled adalah status akhir. Tidak ada penghapusan permanen pesanan. Setelah Confirmed, item, harga, diskon, pelanggan, dan alamat terkunci. Kesalahan sebelum dikirim ditangani dengan pembatalan lalu pembuatan draft baru. Pesanan Shipped tidak dapat dibatalkan; kebutuhan retur berada di fase berikutnya. Untuk MVP, tidak tersedia perubahan status mundur.

## 6. Kebutuhan fungsional

### FR-01 — Akun dan sesi

- Pengguna masuk memakai identitas akun dan password; akun nonaktif ditolak.
- Admin membuat akun internal dan menetapkan satu role. Tidak ada registrasi publik.
- Tersedia logout dan perpanjangan sesi. Logout mencabut refresh token; akun nonaktif tidak dapat mengakses API meskipun access token belum kedaluwarsa.
- Password tidak pernah dikembalikan oleh API; pesan gagal login tidak membedakan akun tidak ada dan password salah.
- Akun pertama dibuat melalui proses bootstrap yang terkendali; tidak ada password default publik.

### FR-02 — Master data

- Admin mengelola produk, kategori, supplier, pelanggan, dan kurir.
- Produk memuat nama, kategori, supplier, satuan, harga jual, batas stok minimum, dan status aktif.
- Pelanggan memuat nama usaha, kontak, alamat pengiriman default, dan sales penanggung jawab.
- Data yang telah dipakai transaksi dinonaktifkan, bukan dihapus sehingga riwayat tetap terbaca.
- Produk dan pelanggan nonaktif tidak dapat dipilih pada pesanan baru atau konfirmasi draft.
- Stok tidak dapat diubah lewat formulir edit produk; perubahan wajib melalui penerimaan atau penyesuaian.

### FR-03 — Persediaan

- Tampilkan stok fisik, reservasi, tersedia, dan indikator stok rendah. Tersedia = fisik − reservasi; stok rendah jika tersedia <= batas minimum.
- Penerimaan barang mencatat supplier, referensi penerimaan unik, tanggal, item, kuantitas positif, dan pengguna pencatat. Pencatatan berhasil menambah stok fisik.
- Stok awal dicatat sebagai mutasi pembukaan, bukan perubahan langsung tanpa jejak.
- Penyesuaian stok memerlukan alasan. Pengurangan tidak boleh membuat fisik lebih kecil dari reservasi.
- Riwayat mutasi menampilkan produk, jenis, perubahan fisik/reservasi, referensi, waktu, dan pelaku.
- Penerimaan yang salah dikoreksi melalui penyesuaian beralasan dengan referensi ke penerimaan asal; catatan asal tidak dihapus.
- Pengiriman, reservasi, pelepasan reservasi, dan penerimaan tidak boleh menghasilkan stok atau reservasi negatif.

### FR-04 — Membuat dan mengubah draft

- Pengguna memilih pelanggan, tanggal dibutuhkan, alamat pengiriman, lalu minimal satu produk aktif dengan kuantitas > 0.
- Produk yang sama tidak boleh muncul dua kali dalam satu pesanan.
- Harga awal diambil backend dari katalog saat item ditambahkan; harga disimpan sebagai snapshot. Client tidak boleh menetapkan harga bebas.
- Saat kuantitas berubah, harga snapshot tetap. Saat produk diganti, gunakan harga katalog produk baru. Perubahan katalog tidak mengubah pesanan lama secara otomatis.
- Admin boleh menetapkan diskon item 0–100%; sales tidak boleh mengubah diskon. Semua diskon tercatat.
- Ongkos kirim >= 0 ditetapkan admin; draft sales menggunakan nilai awal 0 dan ditinjau admin sebelum konfirmasi.
- Backend menghitung nilai tiap baris, subtotal, total diskon, ongkos kirim, dan total akhir.
- Diskon dibulatkan ke rupiah terdekat per baris, setengah dibulatkan ke atas. Total akhir = jumlah nilai bersih baris + ongkos kirim. Tidak ada pajak pada MVP.
- Simpan data utama dan item secara atomik; pesanan kosong atau tersimpan sebagian ditolak.
- Draft dapat disimpan walau stok saat ini kurang, dengan peringatan. Ketersediaan dijamin baru saat konfirmasi.

### FR-05 — Konfirmasi

- Admin melihat ringkasan item, harga snapshot, diskon, alamat, ongkos kirim, dan stok tersedia sebelum mengonfirmasi.
- Konfirmasi memeriksa status Draft, pelanggan dan produk aktif, minimal satu item, serta kecukupan seluruh stok.
- Bila satu item tidak cukup, konfirmasi seluruh pesanan gagal dan tidak ada stok yang direservasi.
- Dua pesanan bersamaan tidak boleh mengalokasikan stok yang sama melebihi stok tersedia.
- Status, reservasi, dan audit berubah dalam satu transaksi.

### FR-06 — Pengiriman, penyelesaian, pembatalan

- Admin memilih kurir dan tanggal kirim; nomor resi/referensi pengiriman opsional.
- Hanya Confirmed dapat dikirim. Sistem mengurangi fisik dan reservasi seluruh item secara atomik.
- Hanya Shipped dapat diselesaikan, dengan waktu penerimaan yang tidak mendahului waktu kirim.
- Pembatalan hanya dari Draft atau Confirmed, wajib alasan, dan mempertahankan riwayat.
- Permintaan ulang aksi yang sama tidak boleh menggandakan mutasi stok. Aksi atas status yang sudah berubah ditolak sebagai konflik atau mengembalikan hasil sebelumnya jika merupakan retry identik.

### FR-07 — Daftar dan detail

- Daftar pesanan dapat dicari berdasarkan nomor/referensi dan nama pelanggan, serta difilter status, periode tanggal pesanan, dan sales.
- Detail pesanan memuat pelanggan dan alamat snapshot, item dan nama produk snapshot, harga, total, penanggung jawab, status, pengiriman, dan riwayat status.
- Daftar produk dan pelanggan menyediakan pencarian dan filter status; produk juga dapat difilter kategori dan stok rendah.
- Seluruh daftar menggunakan pagination dengan ukuran default 20, maksimal 100, dan urutan deterministik. Rentang tanggal awal/akhir inklusif menurut zona waktu bisnis.

### FR-08 — Dashboard dan laporan

- Dashboard menampilkan nilai penjualan selesai, jumlah pesanan selesai, pesanan aktif per status, dan produk dengan stok rendah.
- Penjualan dan peringkat produk/pelanggan dihitung hanya dari Completed berdasarkan tanggal penyelesaian, bukan tanggal pembuatan pesanan.
- Nilai penjualan = nilai item setelah diskon, tidak termasuk ongkos kirim. Nilai total pesanan ditampilkan terpisah agar tidak tertukar.
- Laporan bulanan, per kategori, per sales, produk terlaris, dan pelanggan terbesar mendukung periode. Peringkat terlaris menggunakan kuantitas, dengan nilai penjualan sebagai informasi tambahan.
- Sales hanya melihat ringkasan sendiri. Admin dan pemilik melihat seluruh perusahaan.
- Laporan laba ditunda sampai ada pencatatan harga modal dan metode perhitungan biaya yang disepakati. Harga jual katalog tidak boleh dianggap modal.
- Tidak ada transaksi pada periode terpilih menghasilkan angka 0 dan daftar kosong.

### FR-09 — Audit

- Catat pelaku, waktu, objek, aksi, serta perubahan relevan pada status pesanan, diskon, mutasi stok, master data, dan akun/role.
- Audit tidak dapat diubah atau dihapus melalui aplikasi; password dan token tidak dicatat.
- Simpan snapshot nama, alamat, dan harga yang dibutuhkan agar perubahan master data tidak mengubah dokumen transaksi historis.

## 7. Validasi dan penanganan kegagalan

| Kondisi | Hasil yang diharapkan |
| --- | --- |
| ID atau payload tidak valid | 400 dengan pesan field yang bermasalah |
| Belum login atau sesi tidak valid | 401 |
| Role atau kepemilikan tidak memenuhi izin | 403 tanpa mengembalikan data objek |
| Objek tidak ditemukan | 404 |
| Stok kurang, perubahan bersamaan, atau transisi status tidak sah | 409; tanpa perubahan parsial |
| Gangguan internal/database | 500 dengan pesan umum dan request ID; detail hanya di log |

Tanggal wajib sesuai format yang disepakati; tanggal dibutuhkan tidak boleh sebelum tanggal pesanan. Tanggal kirim tidak boleh sebelum konfirmasi atau di masa depan. ID relasi harus merujuk data valid. Update dan delete master data harus membedakan objek tidak ditemukan dari operasi berhasil.

Mutasi kritis memakai transaksi database dan kontrol konkurensi. Retry pembuatan pesanan/penerimaan menggunakan kunci idempotensi: payload identik mengembalikan hasil yang sama, payload berbeda dengan kunci yang sama ditolak. Perubahan draft yang sudah kedaluwarsa ditolak memakai versi record agar perubahan pengguna lain tidak tertimpa.

## 8. Halaman aplikasi

| Halaman | Isi dan tindakan utama |
| --- | --- |
| Login | Masuk dan pesan kegagalan |
| Dashboard | KPI, tren penjualan, antrean pesanan, stok rendah |
| Pesanan | Pencarian, filter, daftar, buat draft |
| Detail pesanan | Item, total, timeline, aksi sesuai status dan izin |
| Produk dan kategori | Katalog, harga, status aktif, indikator stok |
| Persediaan | Stok, penerimaan supplier, penyesuaian, riwayat mutasi |
| Pelanggan | Kontak, alamat, penanggung jawab, riwayat pesanan sesuai izin |
| Supplier dan kurir | Master data pendukung |
| Laporan | Periode dan rincian penjualan |
| Pengguna dan audit | Kelola akun untuk admin; audit untuk admin/pemilik |

Tombol hanya tampil jika pengguna memiliki izin dan status mendukung. Backend tetap memvalidasi semua aksi. Kegagalan simpan mempertahankan isian formulir agar pengguna dapat memperbaikinya.

## 9. Pemetaan terhadap API saat ini

Hasil inspeksi statis repository; belum merupakan hasil uji runtime.

| Area | Kondisi saat ini | Pekerjaan menuju kebutuhan target |
| --- | --- | --- |
| Master data | CRUD produk, kategori, pelanggan, supplier, kurir, karyawan tersedia | Validasi, status aktif, aturan arsip dan hak akses |
| Pesanan | CRUD data utama; detail item hanya dapat dibaca | Request item, snapshot, perhitungan total, transaksi atomik |
| Status | Ada tanggal kirim; laporan menyimpulkan Pending/Late/Shipped | Status eksplisit dan transisi; keterlambatan menjadi indikator terpisah |
| Persediaan | Ada field stok di produk | Reservasi, penerimaan, penyesuaian, mutasi, kontrol konkurensi |
| Autentikasi | Helper JWT/password/refresh token; middleware aktif pada production | Akun, login/logout/refresh, role, kepemilikan, penonaktifan akun |
| Laporan | Banyak endpoint agregasi tersedia | Samakan status, definisi nilai, filter periode, dan izin |
| Laba | Modal diperkirakan memakai harga katalog | Tunda atau tandai tidak tersedia sampai model modal valid |
| Pagination | Pesanan memiliki endpoint paginated | Standarkan semua daftar, pencarian, filter, batas ukuran |
| Audit | Logging teknis tersedia | Riwayat perubahan bisnis yang terstruktur |
| Database | SQLite dengan data Northwind | Migrasi skema, constraint relasi, indeks, dan strategi data awal |

Data historis tidak boleh otomatis dianggap Completed hanya karena memiliki ShippedDate. Untuk demo, gunakan dataset baru atau pemetaan eksplisit yang terdokumentasi. Migrasi stok awal harus direkonsiliasi supaya transaksi historis tidak mengurangi stok untuk kedua kalinya.

## 10. Usulan kontrak aksi API

Daftar ini adalah rancangan; bukan pernyataan endpoint sudah tersedia. Prefix mengikuti `/api/v1`.

| Metode dan path | Tujuan |
| --- | --- |
| POST /auth/login, /auth/refresh, /auth/logout | Sesi pengguna |
| GET /auth/me | Profil dan role aktif |
| GET/POST /users; PATCH /users/:id | Kelola akun internal |
| POST /orders | Buat draft beserta item |
| PUT /orders/:id | Ubah draft dengan versi record |
| POST /orders/:id/confirm | Konfirmasi dan reservasi |
| POST /orders/:id/cancel | Pembatalan dengan alasan |
| POST /orders/:id/ship | Catat pengiriman dan keluarkan stok |
| POST /orders/:id/complete | Catat penerimaan pelanggan |
| GET /inventory | Posisi stok dan filter stok rendah |
| GET/POST /stock-receipts | Daftar dan catat penerimaan |
| GET/POST /stock-adjustments | Daftar dan catat penyesuaian |
| GET /stock-movements | Riwayat stok |
| GET /audit-logs | Riwayat perubahan bisnis |

Endpoint baca master data, pesanan, dan laporan dapat dikembangkan dari route yang ada. DELETE pesanan digantikan pembatalan; perubahan ini perlu pembaruan Swagger dan kompatibilitas client. Model karyawan tetap merupakan profil bisnis, sedangkan akun adalah identitas login yang dapat dihubungkan ke profil tersebut.

## 11. Skenario penerimaan minimum

| ID | Skenario | Kriteria lulus |
| --- | --- | --- |
| AC-01 | Draft dengan dua item valid | Data utama dan kedua item tersimpan; total dihitung backend; stok tetap |
| AC-02 | Satu item gagal disimpan | Tidak ada data utama atau item tersisa |
| AC-03 | Konfirmasi stok 10 untuk pesanan 6 | Fisik 10, reservasi 6, tersedia 4 |
| AC-04 | Dua pesanan masing-masing 6 memperebutkan stok 10 | Maksimal satu berhasil dikonfirmasi; tidak ada stok negatif |
| AC-05 | Batalkan pesanan Confirmed pada AC-03 | Fisik 10, reservasi 0; alasan dan pelaku tercatat |
| AC-06 | Kirim pesanan Confirmed pada AC-03 | Fisik 4, reservasi 0; retry tidak mengurangi stok lagi |
| AC-07 | Ubah item pesanan Confirmed | Ditolak; harga, item, dan stok tidak berubah |
| AC-08 | Sales mengakses pesanan sales lain | Ditolak tanpa mengembalikan isi pesanan |
| AC-09 | Harga katalog berubah setelah draft dibuat | Harga snapshot item lama tetap; produk baru memakai harga terbaru |
| AC-10 | Terima 20 barang dan kirim ulang request identik | Stok bertambah tepat 20; satu penerimaan tercatat |
| AC-11 | Selesaikan pesanan pada periode terpilih | Nilai bersih item masuk laporan tepat satu kali; ongkos kirim terpisah |
| AC-12 | Pesanan Cancelled atau belum Completed | Tidak masuk penjualan selesai |
| AC-13 | Nonaktifkan produk yang pernah terjual | Riwayat tetap terbaca; pesanan baru/konfirmasi ditolak untuk produk itu |
| AC-14 | Penyesuaian membuat fisik kurang dari reservasi | Ditolak tanpa mutasi parsial |
| AC-15 | Akun dinonaktifkan saat token masih berlaku | Akses berikutnya ditolak |
| AC-16 | Dua pengguna mengubah versi draft yang sama | Perubahan pertama tersimpan; perubahan kedua mendapat konflik |

## 12. Urutan pengembangan

1. Tetapkan skema, migrasi, constraint, aturan uang, dan rekonsiliasi data demo.
2. Bangun akun, role, dan pembatasan akses; lengkapi master data aktif/nonaktif.
3. Bangun stok awal/penerimaan, penyesuaian, dan riwayat mutasi.
4. Bangun draft dengan item dan total; lanjut konfirmasi, reservasi, dan pembatalan.
5. Bangun pengiriman dan penyelesaian, termasuk idempotensi dan audit.
6. Bangun daftar/filter serta dashboard dengan definisi laporan yang sama.
7. Uji skenario penerimaan, terutama transaksi gagal, retry, dan perebutan stok.

MVP siap dipakai ketika pengguna dapat menjalankan alur stok masuk → draft → konfirmasi → kirim → selesai, serta pembatalan sebelum kirim, dengan stok dan laporan yang konsisten dan izin yang teruji. Implementasi frontend dapat berjalan bertahap setelah kontrak tiap alur disepakati.
