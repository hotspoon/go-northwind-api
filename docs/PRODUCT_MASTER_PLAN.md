# Rencana dan kontrak API master produk MVP

## Tujuan dan urutan implementasi

1. Kunci kontrak produk MVP dan kompatibilitas data Northwind.
2. Migrasi 009: tambahkan UnitName dan UnitPriceRp yang nullable untuk data legacy, constraint rupiah integer/nonnegatif, serta validasi minimum stok pada penulisan baru. Jangan mengubah checksum migrasi lama.
3. Pisahkan request tulis dari response: product_name, category_id, supplier_id, unit_name, unit_price_rp, min_stock_qty, is_active. Tolak field harga/stok legacy dan seluruh field yang tidak dikenal.
4. Implementasikan create/update/status dalam transaksi yang sama dengan validasi kategori/supplier aktif, pengecekan role admin, dan audit sebelum/sesudah. Produk baru memperoleh saldo persediaan nol; update master tidak memutasi stok.
5. Pertahankan GET daftar/ID/relasi, tambah PATCH /products/:id/active untuk aktivasi/nonaktivasi, dan pertahankan DELETE sebagai alias nonaktivasi. Admin/pemilik melihat semua, sales hanya produk aktif.
6. Uji field/input/ID, relasi hilang/nonaktif, integer rupiah, otorisasi, stok tidak berubah, riwayat transaksi tetap, rollback audit, retry status, dan konkurensi.
7. Generate dan periksa Swagger, jalankan tes paket terkait lalu go test ./... dan go vet ./..., perbarui status dan panduan manual.

## Keputusan data legacy

- UnitPrice lama tidak diubah, tidak dibulatkan, dan tidak dianggap rupiah. UnitPriceRp awalnya NULL pada seluruh produk lama; admin menetapkan nilai integer rupiah secara eksplisit melalui PUT. Konversi otomatis memerlukan aturan bisnis terpisah.
- QuantityPerUnit lama tetap disimpan sebagai deskripsi kemasan. UnitName baru tidak ditebak dari deskripsi tersebut; admin menetapkan satuan eksplisit, tanpa konversi dus/satuan.
- ReorderLevel digunakan sebagai minimum stok (min_stock_qty); Discontinued tetap menjadi penyimpanan status aktif dengan representasi API boolean.
- Status aktif lama tidak diubah otomatis. Response menunjukkan catalog_ready=false bila field MVP/relasi aktif belum lengkap. Produk lama masih dapat dibaca sesuai role; aktivasi melalui API baru hanya berhasil setelah konfigurasi valid.
- Stok dibaca dari InventoryBalances, bukan dari kolom stok legacy. Jika saldo belum ada, inventory_ready=false dan kuantitas null; tidak menebak saldo historis.
- Tidak ada perubahan snapshot/harga item pesanan, mutasi stok, atau status transaksi lama. Migrasi/pengujian dijalankan pada DB sementara saja dalam tahap implementasi ini.

## Request dan respons

POST wajib mengirim semua field selain is_active (default true). PUT juga wajib mengirim semua field inti; is_active yang tidak dikirim mempertahankan status sebelumnya. Harga 0 dan minimum 0 diperbolehkan bila dikirim eksplisit. JSON pecahan, eksponen, string angka, overflow int64, null pada field wajib, field tak dikenal, dan body tambahan ditolak 400.

```json
{
  "product_name": "Beras 5 kg",
  "category_id": 1,
  "supplier_id": 1,
  "unit_name": "karung",
  "unit_price_rp": 75000,
  "min_stock_qty": 5,
  "is_active": true
}
```

Nama produk 1–200 karakter, satuan 1–50 karakter setelah trim. ID relasi harus positif dan merujuk kategori/supplier aktif. Rupiah dan minimum berupa integer nonnegatif hingga batas int64. Field stok tidak diterima, termasuk jika dikirim 0 atau null.

Response produk memuat ID, field inti, is_active, catalog_ready, inventory_ready, physical_qty, reserved_qty, available_qty, dan is_low_stock. Stok tersedia = fisik − reservasi; stok rendah jika tersedia <= minimum. Field stok hanya baca.

## Checklist penerimaan

- [x] Migrasi mempertahankan harga/kemasan/stok lama dan tidak mengisi harga rupiah otomatis.
- [x] Create mengembalikan produk dengan ID yang benar, harga int64, saldo nol, dan audit atomik.
- [x] Update memvalidasi relasi aktif dan tidak mengubah stok/snapshot transaksi.
- [x] Semua payload stok/harga legacy ditolak, termasuk nilai 0/null.
- [x] Aktivasi memerlukan konfigurasi/relasi valid; nonaktivasi mempertahankan riwayat dan aman diulang.
- [x] Sales/pemilik tidak dapat menulis; sales tidak dapat membaca produk nonaktif lewat ID atau relasi.
- [x] Kesalahan membedakan 400, 401, 403, 404, 409, dan 500 tanpa membocorkan SQL.
- [x] Kegagalan audit membatalkan seluruh perubahan termasuk saldo awal produk baru.
- [x] Penulisan bersamaan diserialisasi dengan audit sebelum/sesudah yang konsisten.
- [x] Swagger, panduan manual, status proyek, tes dan vet selesai.

## Uji manual di Swagger

Terapkan migrasi 009 dengan runner pada database development yang dipilih melalui DB_PATH, lalu mulai ulang API. Gunakan akun admin dan ID kategori serta supplier aktif untuk POST dan PUT. Simpan ID produk dari respons 201.

| Request | Hasil yang diharapkan |
| --- | --- |
| POST /api/v1/products dengan payload di atas | 201, harga rupiah sesuai input, saldo nol |
| PUT /api/v1/products/:id dengan payload lengkap dan harga baru | 200, harga berubah dan saldo tetap |
| PUT dengan tambahan physical_qty: 0 | 400 |
| PATCH /api/v1/products/:id/active dengan {"is_active":false} | 200, produk nonaktif |
| GET /api/v1/products/:id sebagai sales setelah nonaktivasi | 404 |
| PATCH yang sama dengan {"is_active":true} sebagai admin | 200 jika konfigurasi produk lengkap dan relasi aktif |
| GET produk lama yang belum dikonfigurasi | unit_price_rp null dan catalog_ready false |
