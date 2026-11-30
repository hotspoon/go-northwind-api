# Rencana API operasional distributor

Urutan ini mengikuti [FRD v1.0](FRD-sistem-operasional-distributor.md) dan [status proyek](PROJECT_STATUS.md). Master produk sudah tersedia dan migrasi 009 sudah diterapkan di development. Semua path di bawah memakai prefix `/api/v1`. Centang butir setelah hasilnya terverifikasi.

## 1. Selesaikan master data yang sudah ada

- [x] Pelanggan memakai `PATCH /customers/:id/active` khusus admin, dengan audit atomik dan pengulangan status tanpa audit ganda.
- [x] Create/update pelanggan, kategori, supplier, dan kurir memvalidasi nama serta mencatat audit. Pengaktifan kembali khusus admin dan penonaktifan menjaga riwayat.
- [x] Tes role, kepemilikan pelanggan, ID tidak ditemukan, rollback audit, dan pengulangan status lulus. Regresi Go, vet, serta Swagger terverifikasi.

## 2. Persediaan dan mutasi

Kerjakan 2A sampai 2D secara berurutan. Verifikasi dan dokumentasikan setiap irisan sebelum melanjutkan. Skema awal sudah tersedia melalui migrasi 004–007. Jika pemeriksaan menemukan perubahan skema yang diperlukan, tambahkan migrasi bernomor baru.

### 2A. API baca saldo dan stok rendah

Kontrak daftar memakai `limit` 1–100 (default 50), `offset` ≥ 0 (default 0), dan urutan `product_id` menaik. Respons 200 berupa array, termasuk `[]` jika tidak ada hasil. Contoh `GET /api/v1/inventory?low_stock=true&is_active=true&limit=20&offset=0`.

- [x] Buat `GET /inventory` dengan saldo dari `InventoryBalances` dan batas minimum dari katalog produk. Tampilkan ID, nama, status aktif produk, fisik, reservasi, tersedia, batas minimum, dan indikator stok rendah.
- [x] Pakai rumus tersedia = fisik − reservasi dan stok rendah jika tersedia ≤ batas minimum. Bedakan saldo nol dari produk tanpa baris saldo. Kontrak untuk saldo yang hilang adalah kuantitas dan indikator `null` serta `inventory_ready: false`, konsisten dengan API produk.
- [x] Kontrak daftar memakai `low_stock=true|false`, filter `is_active=true|false`, dan pagination terbatas dengan urutan ID produk yang stabil. Tolak filter/pagination tidak valid dengan 400. Produk tanpa saldo dikecualikan dari kedua hasil filter stok rendah.
- [x] Terapkan izin baca admin dan pemilik. Sales tetap membaca stok katalog aktif melalui API produk. Ini cakupan awal untuk endpoint gudang dan mengikuti pemisahan akses katalog dan laporan yang sudah ada.
- [x] Uji tersedia 7 dari fisik 10 dan reservasi 3. Batas minimum 7 harus masuk filter stok rendah. Uji juga saldo nol, saldo hilang, produk nonaktif, hasil kosong, pagination, dan akses 401/403. Rekonsiliasi saldo dan mutasi pembukaan migrasi 007 pada fixture. Menjalankan runner ulang tidak menggandakan data pembukaan.

### 2B. Penerimaan barang

GET mengembalikan daftar header dengan `limit` 1–100 (default 20), `offset` mulai 0, dan urutan tanggal serta ID terbaru. POST mengembalikan header dan item dengan HTTP 201. Tanggal penerimaan adalah tanggal bisnis berformat `YYYY-MM-DD`.

POST mewajibkan header `Idempotency-Key` maksimal 128 byte. Scope berlaku per akun admin dan operasi penerimaan. Server membandingkan payload yang sudah diparsing, dengan spasi di tepi nomor referensi dibuang. Urutan item termasuk dalam payload. Replay mengembalikan 201 dan body asli. Kunci yang sama dengan payload berbeda dan nomor referensi yang sudah terpakai menghasilkan 409. Nomor referensi unik lintas akun. Produk tanpa saldo atau saldo yang akan melebihi batas integer menghasilkan 409.

```json
{"receipt_ref_no":"PO-001","supplier_id":1,"receipt_date":"2026-11-30","items":[{"product_id":1,"quantity":20}]}
```

- [x] Buat `GET/POST /stock-receipts`. GET untuk admin/pemilik. POST khusus admin dan mencatat pelaku dari sesi. Validasi supplier, tanggal, referensi unik, produk aktif, item tanpa duplikasi, dan kuantitas integer positif.
- [x] Simpan header, item, kenaikan fisik, mutasi per item, audit, dan hasil idempotensi dalam satu transaksi. Reservasi tetap. Scope dan respons replay mengikuti kontrak di atas.
- [x] Uji retry identik menambah 20 tepat sekali, kunci sama dengan payload berbeda ditolak, referensi duplikat ditolak, dan request bersamaan tetap konsisten. Kegagalan satu item atau audit harus membatalkan seluruh perubahan (AC-10).

### 2C. Penyesuaian dan koreksi stok

GET mengembalikan header penyesuaian dengan `limit` 1–100 (default 20) dan `offset` mulai 0, diurutkan berdasarkan tanggal lalu ID terbaru. POST mewajibkan `Idempotency-Key` maksimal 128 byte dengan scope per akun dan operasi. Payload identik mengembalikan 201 dan body semula. Perubahan payload dengan kunci sama, referensi duplikat, saldo hilang, atau stok melewati batas menghasilkan 409.

```json
{"adjustment_ref_no":"ADJ-001","adjustment_date":"2026-11-30","reason":"Koreksi hasil hitung fisik","source_receipt_id":1,"items":[{"product_id":1,"delta_qty":-2}]}
```

`source_receipt_id` opsional. Jika diisi, semua produk harus tercatat pada penerimaan itu. Delta bisa positif atau negatif. Produk nonaktif dengan saldo masih bisa dikoreksi oleh admin agar stok historis dapat direkonsiliasi.

- [x] Buat `GET/POST /stock-adjustments`. GET untuk admin/pemilik dan POST khusus admin. Wajibkan tanggal, referensi unik, alasan, dan delta integer nonnol. Jika koreksi penerimaan, hubungkan ke penerimaan asal dan validasi item terhadap penerimaan tersebut.
- [x] Dalam satu transaksi, periksa saldo terkini, terapkan delta, simpan mutasi dan audit, serta lindungi retry. Tolak pengurangan yang membuat fisik lebih kecil daripada reservasi.
- [x] Uji penambahan, pengurangan sampai batas reservasi, pengurangan melewati batas, referensi invalid, rollback, dan request bersamaan. Riwayat penerimaan asal tetap dapat ditelusuri (AC-14).

### 2D. Riwayat mutasi dan verifikasi tahap

`GET /api/v1/stock-movements` menerima `product_id`, `mutation_type`, `date_from`, `date_to`, `limit` (1–100, default 20), dan `offset` (default 0). Periode memakai `YYYY-MM-DD` inklusif dalam waktu bisnis Jakarta (UTC+7). Respons berupa array dari waktu terbaru, lalu ID terbesar. Contoh `GET /api/v1/stock-movements?product_id=1&mutation_type=RECEIPT&limit=20`.

Untuk transisi, arahkan klien yang membutuhkan saldo operasional ke `GET /inventory`. Laporan legacy `/reports/inventory-status` membaca `UnitsInStock` dan `UnitsOnOrder` dari katalog lama, sedangkan `/inventory` membaca saldo fisik dan reservasi MVP, menghitung stok tersedia, dan memakai pagination. Klien perlu menyesuaikan field dan cara membaca halaman sebelum route legacy dapat dipensiunkan.

- [x] Buat `GET /stock-movements` untuk admin/pemilik. Tampilkan produk, jenis mutasi, delta fisik/reservasi, saldo sesudah, referensi, waktu, dan pelaku. Izinkan pelaku kosong pada mutasi pembukaan hasil migrasi. Siapkan filter produk, jenis, periode, dan pagination stabil.
- [x] Uji urutan dan filter riwayat, penolakan akses, serta kecocokan saldo dan jejak mutasi setelah penerimaan dan koreksi. Periksa Swagger untuk setiap endpoint tahap 2 serta jalankan regresi Go dan vet.
- [x] Tinjauan penggantian laporan legacy `/reports/inventory-status` setelah kontrak API persediaan baru terverifikasi. Catat dampak ke klien sebelum mencabut route.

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
