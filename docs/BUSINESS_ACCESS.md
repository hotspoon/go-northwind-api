# Kontrol akses bisnis — irisan setelah FR-01

## Rencana dan cakupan

1. Terapkan izin role pada seluruh route bisnis setelah autentikasi akun aktif.
2. Tambahkan kepemilikan eksplisit pelanggan/pesanan dan pemeriksaan ownership dalam transaksi perubahan.
3. Batasi sales ke katalog aktif, pesanan sendiri, dan ringkasan penjualan sendiri.
4. Uji akses lintas role/ID, pagination, pemalsuan pemilik, rollback audit, dan perubahan pemilik bersamaan; perbarui Swagger.

## Matriks akses yang diterapkan

| Kelompok API | Admin | Sales | Pemilik |
| --- | --- | --- | --- |
| `/users` | Kelola | Ditolak | Ditolak |
| `/products`, `/categories`, `/suppliers`, `/shippers` | Baca/tulis | Baca aktif, termasuk pemeriksaan ID dan relasi produk | Baca semua |
| `/customers` | Baca/tulis; tetapkan sales penanggung jawab | Baca pelanggan aktif; buat atas nama sendiri; ubah pelanggan aktif tanggung jawabnya | Baca semua |
| `/orders` dan `/orders/paginated` | Baca semua; tulis header legacy | Baca pesanan yang SalesUserID-nya sama dengan akun | Baca semua |
| `/orders/:id/details` | Baca semua | Hanya item pesanan sendiri | Baca semua |
| `PATCH /orders/:id/owner` | Tetapkan akun sales aktif, diaudit | Ditolak | Ditolak |
| `/reports/sales-summary` | Ringkasan semua sales | Ringkasan sendiri | Ringkasan semua sales |
| Laporan lain | Baca | Ditolak | Baca |
| Karyawan | Baca; tulis karyawan sesuai route lama | Ditolak | Baca |

Pemilik tidak dapat mengubah data. Akses tanpa token/akun nonaktif mendapat 401; role/ownership yang melarang perubahan mendapat 403. Pesanan di luar scope sales, pesanan tidak ada, dan katalog nonaktif yang dibaca sales mendapat 404. Filter client seperti `sales_user_id` tidak dapat memperluas scope akun.

Daftar pelanggan aktif boleh dibaca sales agar dapat memilih pelanggan sesuai FRD; pembatasan kepemilikan berlaku pada perubahan pelanggan. Metadata total/halaman pesanan difilter dengan scope yang sama dalam satu read transaction. Batas `page_size` adalah 100.

## Migrasi 008

`migrations/008_business_access_scope.sql` menambah:

- Customers: SalesUserID nullable (FK Users), IsActive (default 1).
- Orders legacy: SalesUserID nullable (FK Users).
- Categories, Suppliers, Shippers: IsActive (default 1).
- Index kepemilikan pelanggan dan pesanan.

Products tetap menggunakan Discontinued untuk status aktif. Tidak ada penebakan SalesUserID dari EmployeeID; pelanggan/pesanan historis tetap tanpa pemilik sampai admin menetapkannya. Tidak mengubah status pesanan lama, harga, saldo stok, atau tabel SalesOrders MVP. Master lama selain produk dianggap aktif pada saat penambahan kolom; produk mengikuti Discontinued yang sudah ada.

Database development tujuan harus sudah memiliki skema dasar Northwind dan migrasi sebelumnya. Hentikan proses API saat memigrasi database development, gunakan path database yang sama untuk runner dan konfigurasi DB_PATH, lalu jalankan ulang API. Contoh perintah (ganti path dengan database development yang memang dituju):

```powershell
$env:DB_PATH = 'F:\path\database-development.db'
go run ./cmd/migrate -db $env:DB_PATH -dir migrations
```

Database development repository `tmp/dev-migrations.db` sudah dimigrasi sampai 008 dan konfigurasi lokal DB_PATH menunjuk file tersebut. Database `northwind.db` asli tidak diubah. Untuk database development lain, jalankan runner dengan path eksplisit yang sesuai. Pengujian memakai SQLite sementara dan file migrasi asli.

## Kepemilikan dan audit

`POST /customers` oleh sales selalu mengambil SalesUserID dari akun, termasuk bila payload mencoba memakai ID orang lain. Pada `PUT /customers/:id`, field sales_user_id yang tidak dikirim dipertahankan. Hanya admin dapat menggantinya; ID tujuan wajib akun sales aktif. Nilai null tidak mengosongkan pemilik. CompanyName wajib diisi. Update pelanggan tetap memakai kontrak PUT penuh untuk field profil lainnya.

Admin menetapkan penanggung jawab pesanan legacy melalui:

```http
PATCH /api/v1/orders/123/owner
Content-Type: application/json
Authorization: Bearer <access_token>
```

```json
{"sales_user_id": 7}
```

POST header pesanan legacy mengambil pemilik awal dari akun admin pembuat. EmployeeID tetap profil bisnis. PUT header tidak boleh mengubah SalesUserID; gunakan endpoint owner. Kepemilikan pesanan tidak ikut berganti ketika pemilik pelanggan berubah.

Perubahan pelanggan, header/pemilik pesanan legacy, dan penonaktifan master dilakukan bersama audit dalam transaksi tulis SQLite. Identitas/role pelaku dicek ulang di dalam transaksi; kegagalan audit membatalkan perubahan. Audit menyimpan pelaku, waktu, objek, dan nilai sebelum/sesudah. Perubahan pemilik dan update pelanggan yang bersamaan diserialisasi, sehingga request sales dengan kepemilikan usang tidak dapat mengembalikan pemilik lama.

DELETE produk/kategori/supplier/kurir/pelanggan menonaktifkan data dan mengembalikan 200. DELETE pesanan oleh admin menghasilkan 409. Pembatalan MVP belum tersedia. Admin dapat mengubah status pelanggan dengan `PATCH /api/v1/customers/:id/active` dan body `{"is_active":true}` atau `{"is_active":false}`. Perubahan status dan audit berada dalam transaksi yang sama. Pengulangan status yang sama mengembalikan 200 tanpa audit tambahan.

## Kontrak ringkasan penjualan

`GET /api/v1/reports/sales-summary` sekarang memakai SalesOrders MVP dengan Status=Completed. Nilai merupakan ItemsSubtotalRp dikurangi ItemsDiscountRp, tanpa ShippingCostRp. Orders/OrderDetails Northwind lama tidak dihitung dan tidak dimigrasikan menjadi Completed.

Parameter opsional `from` dan `to` adalah timestamp RFC3339 berdasarkan CompletedAt, dengan interval mulai inklusif dan akhir eksklusif. Format/periode tidak valid menghasilkan 400.

```json
{
  "total_revenue_rp": 900000,
  "total_orders": 3,
  "total_customers": 2,
  "first_completed_at": "2026-11-23T01:00:00Z",
  "last_completed_at": "2026-11-23T09:00:00Z"
}
```

Uang berupa integer rupiah. Saat belum ada data, nilai agregat adalah 0 dan timestamp null. Ini perubahan kontrak dari ringkasan legacy yang menggunakan total_revenue, average_order_value, dan tanggal OrderDate; client perlu menyesuaikan.

## Batasan dan pekerjaan berikutnya

Admin juga dapat mengubah status kategori, supplier, dan kurir melalui `PATCH /api/v1/categories/:id/active`, `PATCH /api/v1/suppliers/:id/active`, dan `PATCH /api/v1/shippers/:id/active`. Body berisi `{"is_active":true}` atau `{"is_active":false}`. GET daftar/detail menyertakan `is_active`. Create dan update mewajibkan nama yang berisi karakter selain spasi dan mencatat kondisi sebelum/sesudah secara atomik. DELETE menonaktifkan data dan pengulangan status yang sama tidak menambah audit.

- `/orders` masih API header/detail Northwind lama. Endpoint tulisnya sementara khusus admin; sales belum dapat membuat/mengubah Draft MVP. Ini mencegah menyamakan header legacy yang belum punya status eksplisit dengan Draft. Implementasi Draft beritem, snapshot, rupiah bulat, dan state machine tetap tahap selanjutnya.
- Laporan selain sales-summary masih perhitungan legacy; hanya admin/pemilik dapat membacanya. Penyelarasan seluruh laporan ke Completed dan modal yang benar belum termasuk irisan akses ini.
- Alur pemilihan kembali pelanggan/produk aktif pada Draft dan konfirmasi mengikuti implementasi pesanan MVP. Lihat kontrak produk dan checklist implementasi.
- Request baca yang sudah memperoleh data sebelum perubahan kepemilikan dapat menyelesaikan responsnya; query baru selalu memakai ownership terkini.
