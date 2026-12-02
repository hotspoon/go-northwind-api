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

Laporan lama `GET /reports/inventory-status` kini memakai kontrak dan saldo MVP yang sama dengan `GET /inventory`. Klien perlu beralih dari field stok Northwind ke fisik, reservasi, dan stok tersedia serta membaca semua halaman jika diperlukan.

- [x] Buat `GET /stock-movements` untuk admin/pemilik. Tampilkan produk, jenis mutasi, delta fisik/reservasi, saldo sesudah, referensi, waktu, dan pelaku. Izinkan pelaku kosong pada mutasi pembukaan hasil migrasi. Siapkan filter produk, jenis, periode, dan pagination stabil.
- [x] Uji urutan dan filter riwayat, penolakan akses, serta kecocokan saldo dan jejak mutasi setelah penerimaan dan koreksi. Periksa Swagger untuk setiap endpoint tahap 2 serta jalankan regresi Go dan vet.
- [x] Tinjauan penggantian laporan legacy `/reports/inventory-status` setelah kontrak API persediaan baru terverifikasi. Catat dampak ke klien sebelum mencabut route.

## 3. Draft pesanan MVP

### 3A. Kontrak pesanan MVP

- [x] Gunakan `/api/v1/sales-orders` untuk data `SalesOrders` dan `SalesOrderItems`. Selama transisi, `/api/v1/orders` tetap melayani kontrak dan histori Northwind. ID dari kedua API berada di ruang yang berbeda. Histori Northwind tidak diberi status Completed otomatis dan tidak memicu mutasi stok.
- [x] Tetapkan kontrak berikut berdasarkan FR-04, aturan akses FRD, dan kolom migrasi 003. Route dan Swagger tersedia setelah 3B–3D. POST dan PUT menerima maksimal 100 item. Kunci idempotensi maksimal 128 byte.

| Operasi | Izin | Hasil |
| --- | --- | --- |
| `POST /api/v1/sales-orders` | Admin dan sales | 201, detail draft baru. Wajib `Idempotency-Key`. |
| `GET /api/v1/sales-orders/:id` | Admin dan pemilik membaca semua. Sales membaca miliknya. | 200, detail pesanan. Sales menerima 404 untuk ID di luar kepemilikannya. |
| `PUT /api/v1/sales-orders/:id` | Admin dan sales pemilik draft | 200, detail versi baru. Status selain Draft atau versi lama menghasilkan 409. |

Request POST berisi `customer_id`, `required_date`, `shipping_address`, dan `items`. PUT memakai format yang sama ditambah `version` positif dan merepresentasikan isi draft lengkap. Alamat pengiriman dikirim eksplisit. `name`, `address`, `city`, dan `country` wajib diisi, sedangkan `region` dan `postal_code` opsional. Tanggal memakai `YYYY-MM-DD` dalam zona bisnis Jakarta. Backend menetapkan tanggal pesanan saat create dan mempertahankannya saat update. Tanggal dibutuhkan minimal sama dengan tanggal pesanan.

```json
{
  "customer_id": "ALFKI",
  "required_date": "2026-12-05",
  "shipping_address": {
    "name": "Toko Uji",
    "address": "Jl. Contoh 10",
    "city": "Jakarta",
    "country": "Indonesia"
  },
  "items": [{"product_id": 1, "quantity": 2}]
}
```

- Backend menetapkan nomor pesanan unik, status `Draft`, versi awal 1, dan `sales_user_id` dari akun pembuat. PUT tidak menerima perubahan penanggung jawab. Pelanggan dan produk harus aktif. Item minimal satu, ID produk unik, dan kuantitas berupa integer positif.
- Backend mengambil nama, satuan, dan `unit_price_rp` dari katalog untuk produk yang baru masuk. Harga rupiah harus sudah ditetapkan. PUT mempertahankan snapshot item yang masih memiliki ID produk sama. Nama pelanggan diambil dari master saat create atau saat pelanggan berubah. Alamat yang dikirim disimpan sebagai snapshot.
- Admin boleh mengirim `discount_bps` 0–10000 per item dan `shipping_cost_rp` integer nonnegatif. Nilai yang tidak dikirim memakai 0 pada create atau item baru, dan mempertahankan nilai sebelumnya pada update item yang sama atau ongkir yang sudah tercatat. Kiriman kedua field oleh sales ditolak dengan 403, termasuk nilai 0. Perubahan diskon dicatat dalam audit.
- Respons memuat `sales_order_id`, `order_number`, `status`, `version`, `customer_id`, `sales_user_id`, tanggal, nama pelanggan dan alamat snapshot, serta item. Tiap item memuat ID produk, snapshot nama/satuan, harga satuan, kuantitas, diskon bps, nilai diskon, dan nilai bersih. Total meliputi `items_subtotal_rp`, `items_discount_rp`, `shipping_cost_rp`, dan `grand_total_rp`. Diskon dihitung per baris dengan pembulatan setengah ke atas. Cek overflow sebelum menyimpan integer rupiah.
- POST dan PUT mengembalikan `warnings` per produk jika stok tersedia kurang atau saldo belum tercatat. Peringatan menggambarkan kondisi saat penyimpanan. Draft tetap tersimpan dan tidak melakukan reservasi. GET detail membaca nilai persisten draft.
- Kunci idempotensi POST berlaku per akun dan operasi. Payload setara setelah parsing mengembalikan 201 dan respons asli. Payload berbeda dengan kunci sama menghasilkan 409. Header, item, total, audit, dan hasil replay disimpan secara atomik. PUT memeriksa kepemilikan, status, dan versi dalam transaksi yang sama dengan perubahan serta menaikkan versi setelah berhasil.
- Gunakan 400 untuk format atau aturan input yang tidak valid, termasuk produk/pelanggan tidak tersedia dan harga belum ditetapkan. Gunakan 401 untuk autentikasi gagal, 403 untuk operasi atau field yang dilarang, 404 untuk pesanan tidak ditemukan atau di luar cakupan sales, dan 409 untuk konflik status, versi, atau idempotensi.

### 3B. Buat draft beritem

- [x] Implementasikan POST beserta snapshot, kalkulasi rupiah, peringatan stok, dan audit. Uji draft multi-item tanpa mutasi stok, pembulatan, validasi role, rollback item/audit, dan replay (AC-01, AC-02).

### 3C. Baca detail dan cek kepemilikan

- [x] Implementasikan GET detail dengan item, snapshot, total, serta versi. Uji izin semua role dan penolakan akses lintas sales (AC-08).

### 3D. Ubah draft dengan versi

- [x] Implementasikan PUT. Uji konflik versi, pembatasan status dan role, serta snapshot tetap setelah harga katalog berubah (AC-09, AC-16). Verifikasi regresi, Swagger, dan checklist Tahap 3.

Verifikasi Tahap 3 lulus pada SQLite sementara melalui `TestDraftCreate`, `TestDraftDetailOwnership`, dan `TestDraftUpdateVersionAndSnapshots`. Regresi, vet, dan Swagger lulus. Tahap 4 akan menambahkan transisi pada resource MVP `/sales-orders/:id`.

## 4. Transisi dan pengiriman

Keempat aksi memakai `POST /api/v1/sales-orders/:id/{aksi}`, khusus admin, dan mewajibkan `Idempotency-Key`. Scope per akun, pesanan, dan aksi. Retry identik mengembalikan 200 dan hasil asli. Kunci yang sama dengan payload berbeda atau aksi yang tidak cocok dengan status menghasilkan 409.

| Aksi | Status asal | Body dan hasil |
| --- | --- | --- |
| `confirm` | Draft | Body kosong atau `{}`. Validasi pelanggan dan produk aktif serta reservasi semua item. |
| `cancel` | Draft atau Confirmed | `reason` wajib. Reservasi dilepas jika asalnya Confirmed. |
| `ship` | Confirmed | `shipper_id` aktif, `shipped_at` RFC3339, `shipping_ref_no` opsional. Fisik dan reservasi turun bersamaan. |
| `complete` | Shipped | `completed_at` RFC3339 sebagai waktu penerimaan. Waktu tidak boleh mendahului pengiriman atau berada di masa depan. |

Backend menyimpan timestamp dalam UTC. Waktu kirim tidak boleh mendahului konfirmasi atau berada di masa depan. Versi bertambah pada setiap transisi. Detail pesanan menampilkan informasi pengiriman, penyelesaian, pembatalan, dan riwayat status. Gunakan skema yang tersedia.

- [x] `POST /sales-orders/:id/confirm` mereservasi seluruh item secara atomik. `POST /sales-orders/:id/cancel` hanya untuk Draft/Confirmed, dengan alasan dan pelepasan reservasi jika diperlukan.
- [x] `POST /sales-orders/:id/ship` mengurangi fisik dan reservasi sekaligus. `POST /sales-orders/:id/complete` mencatat waktu selesai. Simpan status, saldo, mutasi, dan audit yang relevan dalam satu transaksi. Lindungi retry dan tolak perubahan mundur atau edit item setelah konfirmasi.
- [x] Uji dua pesanan masing-masing 6 dengan fisik 10. Hanya satu konfirmasi berhasil. Setelah konfirmasi, fisik 10, reservasi 6, tersedia 4. Cabang pembatalan menghasilkan fisik 10 dan reservasi 0. Cabang pengiriman menghasilkan fisik 4 dan reservasi 0, termasuk setelah retry. Uji penolakan konfirmasi untuk produk yang dinonaktifkan (AC-03–AC-07, AC-13).

## 5. Audit, laporan, dan penerimaan MVP

- [x] `GET /audit-logs` menyediakan riwayat untuk admin dan pemilik sesuai FRD. Lengkapi daftar dan filter dashboard sesuai cakupan role.
- [x] Selaraskan laporan ke Completed berdasarkan waktu selesai dan nilai item bersih setelah diskon. Pisahkan ongkos kirim. Tunda laporan laba sampai sumber modal dan metode biaya disepakati.
- [x] Uji laporan lintas periode, pengecualian pesanan belum selesai/batal, scope sales, dan penolakan akun nonaktif (AC-11, AC-12, AC-15). Jalankan alur penerimaan → draft → konfirmasi → kirim → selesai serta cabang pembatalan.

### Kontrak Tahap 5

| Endpoint | Perilaku |
| --- | --- |
| `GET /sales-orders` | `q` untuk nomor pesanan, nama pelanggan, atau referensi pengiriman. Filter `status`, `sales_user_id`, `customer_id`, `date_from`, `date_to`. Filter pelanggan mencocokkan ID persis. Sales hanya membaca pesanan sendiri. |
| `GET /products`, `GET /customers` | `q` dan `is_active`. Produk juga menerima `category_id` dan `low_stock`. Sales hanya membaca master aktif. |
| `GET /audit-logs` | Admin/pemilik, filter `actor_user_id`, `object_type`, `object_id`, `action`, dan tanggal. |
| `GET /reports/dashboard` | Admin/pemilik. Ringkasan Completed dalam periode, hitungan Draft/Confirmed/Shipped, dan 20 produk aktif pertama dengan stok rendah. Gunakan `GET /inventory?is_active=true&low_stock=true` untuk menelusuri sisanya. |
| `GET /reports/sales-summary` | Penjualan neto, total pesanan, dan ongkir dalam field rupiah terpisah. Sales hanya membaca ringkasan sendiri. |
| `GET /reports/monthly-sales`, `/sales-by-category`, `/sales-by-employee`, `/top-products`, `/top-customers` | Admin/pemilik. Laporan Completed. Rute `sales-by-employee` memakai ID dan nama pengguna sales internal. Top produk diurutkan menurut kuantitas dan menampilkan nilai neto. Pengelompokan kategori menggunakan relasi katalog saat ini. |

Daftar pesanan, produk, pelanggan, dan audit memakai `limit` 20 secara default, maksimal 100, serta `offset` mulai dari 0. Tanggal kalender `date_from` dan `date_to` inklusif waktu Jakarta. Laporan berperiode juga menerima pasangan `from`/ `to` RFC3339 dengan batas akhir eksklusif. Kedua format periode dipakai secara terpisah.

Kunci lama `total_sales` dan `total_purchase` kini memuat nilai neto integer rupiah. `/reports/average-order-value` mengembalikan `average_rp` berupa rata-rata neto yang dipotong ke rupiah bulat. `/reports/top-suppliers` menggunakan supplier produk saat ini, `/reports/customer-growth` menggunakan penyelesaian pertama per pelanggan, dan `/reports/order-status-summary` memakai status pesanan MVP. Histori Northwind tetap tersedia melalui `/orders`.

## Pemeriksaan tiap tahap

- [ ] Cocokkan kontrak, izin, dan status error dengan FRD. Catat perubahan kompatibilitas sebelum mengubah jalur yang dipakai klien.
- [ ] Jika skema berubah, gunakan migrasi baru. Uji pada SQLite sementara dan database development terpisah dengan `DB_PATH` eksplisit, termasuk jalur upgrade dari migrasi 009.
- [ ] Jalankan tes paket terkait, `go test ./...`, dan `go vet ./...` untuk perubahan logika/API. Uji rollback, retry, konkurensi, serta hak akses yang relevan.
- [ ] Regenerasi Swagger setelah perubahan kontrak. Periksa route, payload, dan status respons. Catat hasil serta batasannya di status proyek.
