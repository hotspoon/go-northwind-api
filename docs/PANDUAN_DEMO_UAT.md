# Panduan demo dan UAT — Sistem Operasional Distributor

Skenario ini memakai satu produk dan dua pesanan. Pesanan A selesai dan masuk laporan. Pesanan B dikonfirmasi lalu dibatalkan untuk membuktikan reservasi kembali tersedia. Gunakan tiga akun demo dengan role admin, sales, dan pemilik. [Gambaran proses bisnis](DIAGRAM_PROSES_BISNIS.md).

## 1. Siapkan database demo dan server

Jalankan dari root repo di PowerShell atau Warp dengan shell PowerShell. Perintah berikut membuat salinan database Northwind dengan nama unik di `tmp`, menjalankan migrasi, lalu membuat admin pertama. Gunakan `northwind.db` awal repo yang belum dimigrasi dan sedang tidak dipakai oleh proses lain. Gunakan password demo tersendiri dengan panjang 12–72 byte.

```powershell
New-Item -ItemType Directory -Path ./tmp -Force | Out-Null
$demoName = 'uat-' + [guid]::NewGuid().ToString('N') + '.db'
$demoPath = Join-Path (Resolve-Path ./tmp).Path $demoName
Copy-Item -LiteralPath ./northwind.db -Destination $demoPath -ErrorAction Stop
$env:DB_PATH = $demoPath
$env:PORT = '8081'
$env:GO_ENV = 'development'
$env:API_VERSION = 'v1'
$env:JWT_SECRET = [guid]::NewGuid().ToString('N') + [guid]::NewGuid().ToString('N')
go run ./cmd/migrate -db $env:DB_PATH -dir ./migrations
if ($LASTEXITCODE -ne 0) { throw 'Migrasi database demo gagal' }

$env:BOOTSTRAP_ADMIN_USERNAME = 'uat-admin'
$env:BOOTSTRAP_ADMIN_PASSWORD = Read-Host 'Masukkan password admin demo' -MaskInput
try {
    go run ./cmd/bootstrap-admin -db $env:DB_PATH
    if ($LASTEXITCODE -ne 0) { throw 'Bootstrap admin demo gagal' }
} finally {
    Remove-Item Env:BOOTSTRAP_ADMIN_PASSWORD
}
```

Dari terminal yang sama, jalankan salah satu perintah berikut. Pakai `go run .` bila generator `swag.exe` yang dibutuhkan Air belum tersedia.

```powershell
air -c .air.windows.toml
# Alternatif: go run .
```

- `GET /healthz` harus memberi HTTP 200. Buka [Swagger UI demo](http://localhost:8081/swagger/index.html).
- Semua path di bawah diawali `/api/v1`. Di Bruno, set variabel `url` ke `http://localhost:8081` dan gunakan URL seperti `{{url}}/api/v1/auth/login`.
- Di Swagger, tempel nilai `access_token` di **Authorize → BearerAuth**. Prefix ditambahkan otomatis. Di Bruno, gunakan tab **Auth → Bearer Token** dengan `{{access_token}}`, atau set header `Authorization: Bearer {{access_token}}` bila menggunakan tab **Headers**.
- Login dan ganti token saat berpindah role. Periksa role melalui `GET /auth/me`. Access token berlaku 900 detik. Bila kedaluwarsa, login ulang untuk melanjutkan dengan akun yang sama.

## 2. Buat akun dan master demo

Login admin dengan `POST /auth/login` dan body berikut. Ganti nilai password dengan password bootstrap yang tadi dimasukkan.

```json
{"username":"uat-admin","password":"GANTI_PASSWORD_BOOTSTRAP"}
```

Dengan token admin, kirim masing-masing body berikut ke `POST /users`. Harapkan **201** dan simpan `user_id` sales. Ganti password contoh sebelum dipakai di luar demo lokal.

```json
{"username":"uat-sales","password":"UatSales-12345!","role":"sales"}
```

```json
{"username":"uat-owner","password":"UatOwner-12345!","role":"owner"}
```

Masih sebagai admin, buat master berikut. Semua POST ini mengharapkan **201**.

| Endpoint | Body JSON | Nilai yang dicatat |
| --- | --- | --- |
| `POST /categories` | `{"category_name":"UAT Kopi"}` | Cari `category_id` untuk nama itu melalui `GET /categories`. |
| `POST /suppliers` | `{"company_name":"UAT Supplier Kopi"}` | Cari `supplier_id` melalui `GET /suppliers`. |
| `POST /shippers` | `{"company_name":"UAT Kurir","phone":"0215550101"}` | Cari `shipper_id` melalui `GET /shippers`. |
| `POST /products` | `{"product_name":"UAT Kopi 250g","category_id":101,"supplier_id":102,"unit_name":"pak","unit_price_rp":25000,"min_stock_qty":4}` | Ganti `101` dan `102` dengan ID hasil GET. Ambil `product_id` dari respons. |

Login sebagai `uat-sales` memakai password yang dikirim ke `POST /users`, lalu buat pelanggan melalui `POST /customers`. Harapkan **201** dan simpan `customer_id`. Endpoint menetapkan sales yang sedang login sebagai penanggung jawab pelanggan.

```json
{"company_name":"UAT Kedai Senja","contact_name":"Rani","address":"Jl. Kopi No. 10","city":"Jakarta","country":"Indonesia"}
```

## 3. Terima stok dan buat dua draft

Pada contoh berikut, ganti `102`, `103`, dan `104` dengan `supplier_id`, `shipper_id`, dan `product_id` yang sebenarnya. Ganti `GANTI_CUSTOMER_ID` dengan ID pelanggan dari respons. Ketik ID numerik tanpa tanda kutip.

Sebagai admin, kirim `POST /stock-receipts` dengan header `Idempotency-Key: uat-receipt-01`. Ganti `receipt_date` dengan tanggal Jakarta saat pengujian dalam format `YYYY-MM-DD`.

```json
{"receipt_ref_no":"UAT-PO-01","supplier_id":102,"receipt_date":"2026-12-01","items":[{"product_id":104,"quantity":10}]}
```

Harapkan **201**. Kirim ulang dengan kunci dan body persis sama. Harapkan **201** dengan penerimaan yang sama. Cek `GET /products/104` atau cari produk demo lewat `GET /inventory`. Saldo tetap **fisik 10, reservasi 0, tersedia 10**.

Sebagai sales, kirim `POST /sales-orders` dua kali dengan body di bawah. Gunakan `Idempotency-Key: uat-draft-a` dan `uat-draft-b` agar terbentuk dua pesanan. Gunakan tanggal dibutuhkan yang sama dengan atau setelah tanggal Jakarta saat draft dibuat. Harapkan **201** untuk keduanya. Simpan `sales_order_id` masing-masing sebagai **A** dan **B**, dan catat `version` pesanan A.

```json
{
  "customer_id": "GANTI_CUSTOMER_ID",
  "required_date": "2099-12-31",
  "shipping_address": {"name":"UAT Kedai Senja","address":"Jl. Kopi No. 10","city":"Jakarta","country":"Indonesia"},
  "items": [{"product_id":104,"quantity":6}]
}
```

## 4. Selesaikan pesanan A

Sebagai admin, kirim `PUT /sales-orders/{A}` dengan versi A terakhir dan body lengkap berikut. Harapkan **200**, status `Draft`, dan `grand_total_rp: 150000`. Diskon `1000` basis point berarti 10%.

```json
{
  "version": 1,
  "customer_id": "GANTI_CUSTOMER_ID",
  "required_date": "2099-12-31",
  "shipping_address": {"name":"UAT Kedai Senja","address":"Jl. Kopi No. 10","city":"Jakarta","country":"Indonesia"},
  "items": [{"product_id":104,"quantity":6,"discount_bps":1000}],
  "shipping_cost_rp": 15000
}
```

Jalankan aksi dalam tabel menurut urutan. Isi `shipped_at` dengan waktu sekarang **setelah aksi confirm berhasil**. Ambil waktu baru untuk `completed_at` **setelah ship berhasil**. Keduanya memakai RFC3339 dan waktunya sudah tercapai saat dikirim. Untuk mendapat waktu UTC, jalankan perintah ini setiap kali dibutuhkan di terminal PowerShell lain.

```powershell
[DateTimeOffset]::UtcNow.ToString('o')
```

| Request sebagai admin | `Idempotency-Key` | Body JSON | Harapan |
| --- | --- | --- | --- |
| `POST /sales-orders/{A}/confirm` | `uat-confirm-a` | `{}` | **200** Confirmed. Saldo **10 / 6 / 4**. |
| `POST /sales-orders/{A}/ship` | `uat-ship-a` | `{"shipper_id":103,"shipped_at":"GANTI_WAKTU_KIRIM","shipping_ref_no":"UAT-RESI-A"}` | **200** Shipped. Saldo **4 / 0 / 4**. |
| `POST /sales-orders/{A}/complete` | `uat-complete-a` | `{"completed_at":"GANTI_WAKTU_TERIMA"}` | **200** Completed. Saldo **4 / 0 / 4**. |

Saldo pada tabel berurutan **fisik / reservasi / tersedia**. Setelah ship dan sebelum complete, `GET /reports/sales-summary` seharusnya masih menunjukkan `total_orders: 0` pada database demo baru. Ulangi request ship identik setelah aksi ship pertama jika ingin memeriksa idempotensi. Respons replay tetap **200** dan pengurangan fisik terjadi satu kali.

## 5. Buktikan penolakan stok dan pembatalan pesanan B

Stok tersisa 4 sedangkan draft B meminta 6. Sebagai admin, gunakan `POST /sales-orders/{B}/confirm`, header `Idempotency-Key: uat-confirm-b-insufficient`, dan body `{}`. Harapkan **409**, status B tetap Draft, dan saldo **4 / 0 / 4**.

Sebagai sales, ambil `version` terbaru melalui `GET /sales-orders/{B}`, lalu kirim `PUT /sales-orders/{B}` dengan body draft semula, tambahkan `"version": 1` atau versi terbaru, dan ganti kuantitas menjadi **3**. Harapkan **200**.

| Request sebagai admin | `Idempotency-Key` | Body JSON | Harapan |
| --- | --- | --- | --- |
| `POST /sales-orders/{B}/confirm` | `uat-confirm-b` | `{}` | **200** Confirmed. Saldo **4 / 3 / 1**. |
| `POST /sales-orders/{B}/cancel` | `uat-cancel-b` | `{"reason":"Pelanggan membatalkan pesanan demo"}` | **200** Cancelled. Saldo **4 / 0 / 4**. |

## 6. Verifikasi hasil sebagai pemilik

Login sebagai `uat-owner`, ganti token, lalu jalankan checklist berikut. Untuk laporan, pakai tanggal Jakarta pada saat **complete A**. Ganti `YYYY-MM-DD` pada kedua parameter dengan tanggal yang sama.

| Pemeriksaan | Target lulus |
| --- | --- |
| `GET /sales-orders/{A}` dan `GET /sales-orders/{B}` | A `Completed` dengan riwayat confirm, ship, complete. B `Cancelled` dengan alasan dan riwayat confirm, cancel. |
| `GET /reports/sales-summary?date_from=YYYY-MM-DD&date_to=YYYY-MM-DD` | HTTP **200**. `total_orders` = **1**, `total_revenue_rp` = **135000**, `total_shipping_rp` = **15000**, `total_order_value_rp` = **150000**. |
| `GET /reports/dashboard` dan `GET /products/104` | Tidak ada pesanan aktif dari skenario ini. Untuk produk demo, saldo **4 / 0 / 4** dan indikator stok rendah bernilai `true` karena batas minimum 4. Dashboard menampilkan maksimal 20 produk stok rendah. |
| `GET /stock-movements?product_id=104` | Ada satu `RECEIPT`, dua `ORDER_RESERVE`, satu `ORDER_SHIP`, dan satu `ORDER_RELEASE` untuk produk demo. |
| `GET /audit-logs?object_type=sales_order&object_id={A}` | Audit pesanan A memuat `sales_order.complete` dengan ID pelaku admin. |
| `GET /audit-logs?object_type=sales_order&object_id={B}` | Audit pesanan B memuat `sales_order.cancel`. |
| `GET /users` sebagai pemilik | **403**. |
| `GET /audit-logs` sebagai sales | **403**. `GET /reports/sales-summary` sebagai sales tetap **200** dan memuat hasil pesanan A miliknya. |

Bila perlu menguji penonaktifan akun, simpan token sales yang masih berlaku. Sebagai admin, kirim `PATCH /users/{sales_user_id}` dengan body `{"is_active":false}`. Ulangi `GET /auth/me` memakai token sales lama dan harapkan **401**.

## 7. Catat hasil UAT

### Hasil verifikasi backend, 1 Desember 2026

| Informasi | Nilai |
| --- | --- |
| Waktu | 13:49 WIB |
| Penguji | Codex |
| Commit backend | `7b11712` |
| Metode | Request HTTP ke handler Gin melalui Go `httptest`, dengan fixture SQLite sementara |
| Data uji | Produk `1`, penerimaan `1` (`MVP-01`), pesanan A `1`, pesanan B `2` |
| Status | **5 dari 5 skenario backend lulus** |

Server demo lokal gagal merespons di loopback pada lingkungan ini. Bukti di bawah berasal dari handler backend dengan data fixture. Setup akun dan master melalui UI, penggunaan Swagger atau Bruno, serta replay pengiriman belum diverifikasi pada sesi ini.

| Skenario | Hasil aktual | Lulus/gagal | Bukti |
| --- | --- | --- | --- |
| Penerimaan dan retry | Dua respons **201** dengan ID penerimaan yang sama. Saldo fisik/reservasi/tersedia **10 / 0 / 10**. | Lulus | E1 |
| Pesanan A selesai dan masuk laporan | Confirm, ship, dan complete masing-masing **200**. Sebelum Completed, laporan masih **0** pesanan. Sesudahnya, laporan memuat **1** pesanan, neto **Rp135.000**, ongkir **Rp15.000**, dan total **Rp150.000**. | Lulus | E2 |
| Pesanan B ditolak saat stok kurang, lalu dibatalkan | Confirm 6 unit mendapat **409** dan B tetap Draft. Setelah diubah ke 3 unit, confirm **200** menghasilkan **4 / 3 / 1**. Cancel **200** mengembalikan saldo ke **4 / 0 / 4**. | Lulus | E3 |
| Pemilik membaca laporan, stok, dan audit | Laporan, detail produk, mutasi, detail pesanan, audit, dan dashboard memberi **200**. Produk terdeteksi sebagai stok rendah. Audit mencatat penyelesaian A dan pembatalan B oleh admin. | Lulus | E4 |
| Pembatasan akses sales dan pemilik | Pemilik ke daftar akun **403**. Sales ke audit **403** dan ke ringkasan sendiri **200**. Token sales lama ditolak **401** saat mengakses ringkasan setelah akun dinonaktifkan. | Lulus | E5 |

### Bukti respons

Cuplikan berikut memuat field yang relevan dari respons aktual serta hasil pemeriksaan saldo dan audit.

**E1 — Penerimaan dan retry**

```text
POST /api/v1/stock-receipts → 201 · stock_receipt_id=1 · quantity=10
POST /api/v1/stock-receipts → 201 · stock_receipt_id=1 · quantity=10
Saldo setelah retry: fisik=10, reservasi=0, tersedia=10
```

**E2 — Penyelesaian dan laporan**

```text
POST /api/v1/sales-orders/1/confirm  → 200 · Confirmed · version=3
POST /api/v1/sales-orders/1/ship     → 200 · Shipped   · version=4
POST /api/v1/sales-orders/1/complete → 200 · Completed · version=5
GET /api/v1/reports/sales-summary?date_from=2026-12-01&date_to=2026-12-01 → 200
```

```json
{"total_orders":1,"total_revenue_rp":135000,"total_shipping_rp":15000,"total_order_value_rp":150000}
```

**E3 — Stok kurang dan pembatalan**

```text
POST /api/v1/sales-orders/2/confirm → 409 · order status, stock, or idempotency conflict
GET  /api/v1/sales-orders/2         → 200 · Draft
PUT  /api/v1/sales-orders/2         → 200 · kuantitas diubah menjadi 3
POST /api/v1/sales-orders/2/confirm → 200 · Confirmed · version=3
POST /api/v1/sales-orders/2/cancel  → 200 · Cancelled · version=4
```

**E4 — Saldo, dashboard, mutasi, dan audit**

```text
GET /api/v1/products/1 → 200 · fisik=4, reservasi=0, tersedia=4, is_low_stock=true
GET /api/v1/reports/dashboard → 200 · Draft=0, Confirmed=0, Shipped=0
GET /api/v1/stock-movements?product_id=1 → 200
  RECEIPT=1, ORDER_RESERVE=2, ORDER_SHIP=1, ORDER_RELEASE=1
GET /api/v1/audit-logs?object_type=sales_order&object_id=1 → 200
  audit ID 7 · sales_order.complete · actor_user_id=1
GET /api/v1/audit-logs?object_type=sales_order&object_id=2 → 200
  audit ID 10 · sales_order.cancel · actor_user_id=1
```

**E5 — Hak akses dan penonaktifan**

```text
Pemilik · GET /api/v1/users                    → 403
Sales   · GET /api/v1/audit-logs               → 403
Sales   · GET /api/v1/reports/sales-summary    → 200
Admin   · PATCH /api/v1/users/2                → 200
Sales   · GET /api/v1/reports/sales-summary    → 401 setelah akun dinonaktifkan
```

### Template untuk pengujian manual berikutnya

Catat tanggal Jakarta, penguji, commit, dan ID kedua pesanan. Gunakan bukti respons tanpa token dan password.

| Skenario | Hasil aktual | Lulus/gagal | Bukti atau catatan |
| --- | --- | --- | --- |
| Penerimaan dan retry | | | |
| Pesanan A selesai dan masuk laporan | | | |
| Stok kurang dan pembatalan B | | | |
| Pemilik membaca laporan, stok, dan audit | | | |
| Pembatasan akses sales dan pemilik | | | |


Tes otomatis pendamping di [tes penerimaan distributor](../test/integration/distributor_acceptance_test.go) memakai fixture SQLite terpisah dan menguji alur setara dengan data uji sendiri.

```powershell
go test ./test/integration -run '^TestDistributorMVPAcceptance$' -count=1
```
