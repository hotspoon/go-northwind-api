# Rancangan Database MVP (Acuan Implementasi FRD v1.0)

Status: Draft implementasi teknis (acuan sebelum migrasi SQL)  
Tanggal: 11 November 2026  
Acuan: `docs/FRD-sistem-operasional-distributor.md` (v1.0)

## 1. Tujuan dan prinsip rancangan

Dokumen ini memecah kebutuhan FRD v1.0 ke desain database yang aman untuk:

1. Akun, role, dan sesi pengguna.
2. Status pesanan, item, serta snapshot harga/alamat.
3. Reservasi dan riwayat mutasi stok.
4. Penerimaan barang dan penyesuaian stok.
5. Audit perubahan.

Prinsip utama:

- **Tidak menimpa histori Northwind lama secara diam-diam**.
- **Uang disimpan sebagai rupiah bulat (INTEGER)** untuk fitur baru.
- **Mutasi kritis atomik** (status pesanan + stok + audit dalam satu transaksi).
- **Integritas data dipaksa di DB** (FK, CHECK, UNIQUE), bukan hanya di handler.
- **Tabel `SchemaMigrations` dibuat runner**, bukan oleh migrasi bernomor.

---

## 2. Strategi kompatibilitas data Northwind lama

### 2.1 Keputusan

- Tabel Northwind lama (`Orders`, `OrderDetails`, dll) **tetap dipertahankan** sebagai data historis.
- Alur MVP baru menggunakan tabel transaksi baru dengan prefix **`Sales`** / **`Inventory`**.
- Data lama **tidak otomatis dipetakan** ke status `Completed`.
- Laporan MVP default hanya membaca transaksi dari tabel baru, kecuali ada kebutuhan laporan gabungan yang didefinisikan eksplisit.

### 2.2 Cutover

- Tetapkan `MVP_CUTOVER_AT` (timestamp UTC, dikonversi dari keputusan bisnis zona Asia/Jakarta).
- Pesanan baru setelah cutover masuk ke `SalesOrders`.
- Endpoint lama bisa tetap tersedia sementara, tapi tidak dipakai untuk alur operasional baru.

### 2.3 Uang lama (float) vs uang baru (integer)

- Data Northwind lama boleh tetap pada kolom lama (NUMERIC/REAL).
- Untuk fitur baru, gunakan kolom integer rupiah:
  - `UnitPriceRp`, `DiscountAmountRp`, `LineNetRp`, `ShippingCostRp`, `GrandTotalRp`, dll.
- Jika suatu saat histori lama perlu dipindahkan ke tabel baru, migrasi harus menyebutkan aturan konversi eksplisit (bukan pembulatan diam-diam).

---

## 3. Rancangan tabel inti

## 3.1 Akun, role, dan sesi

> `Users` dan `RefreshTokens` sudah ada dari migrasi awal. Di bawah ini adalah bentuk target yang direkomendasikan.

### A. `Users` (existing, disempurnakan)

Kolom penting:

- `UserID` INTEGER PK AUTOINCREMENT
- `Username` TEXT NOT NULL UNIQUE COLLATE NOCASE
- `PasswordHash` TEXT NOT NULL
- `Role` TEXT NOT NULL CHECK (`admin`, `sales`, `owner`)
- `EmployeeID` INTEGER NULL UNIQUE FK -> `Employees(EmployeeID)` ON DELETE RESTRICT
- `IsActive` INTEGER NOT NULL DEFAULT 1 CHECK (0/1)
- `CreatedAt`, `UpdatedAt` TEXT UTC
- `DisabledAt` TEXT NULL

Validasi DB:

- `CHECK(length(trim(Username)) BETWEEN 3 AND 100)`
- `CHECK(length(PasswordHash) > 0)`

### B. `UserSessions` (baru, pengganti/pendamping refresh token sederhana)

Tujuan: sesi refresh yang bisa dicabut granular per perangkat/login.

Kolom:

- `SessionID` TEXT PK (UUID)
- `UserID` INTEGER NOT NULL FK -> `Users(UserID)`
- `RefreshTokenHash` TEXT NOT NULL UNIQUE (SHA-256)
- `IssuedAt` TEXT NOT NULL
- `ExpiresAt` TEXT NOT NULL
- `RevokedAt` TEXT NULL
- `RevokedReason` TEXT NULL
- `UserAgent` TEXT NULL
- `IPAddress` TEXT NULL

Constraint:

- `CHECK(length(RefreshTokenHash) = 64)`
- `CHECK(RevokedAt IS NULL OR RevokedAt >= IssuedAt)`

Index:

- `idx_usersessions_user_expires (UserID, ExpiresAt)`

> Catatan: jika ingin minim perubahan, `RefreshTokens` bisa dipertahankan lalu ditambah metadata setara.

---

## 3.2 Pesanan, item, snapshot, status

### A. `SalesOrders` (baru)

Kolom identitas dan relasi:

- `SalesOrderID` INTEGER PK AUTOINCREMENT
- `OrderNumber` TEXT NOT NULL UNIQUE
- `CustomerID` TEXT NOT NULL FK -> `Customers(CustomerID)`
- `SalesUserID` INTEGER NOT NULL FK -> `Users(UserID)`
- `Status` TEXT NOT NULL CHECK (`Draft`,`Confirmed`,`Shipped`,`Completed`,`Cancelled`)

Snapshot pelanggan/alamat:

- `CustomerNameSnapshot` TEXT NOT NULL
- `ShipNameSnapshot` TEXT NOT NULL
- `ShipAddressSnapshot` TEXT NOT NULL
- `ShipCitySnapshot` TEXT NOT NULL
- `ShipRegionSnapshot` TEXT NULL
- `ShipPostalCodeSnapshot` TEXT NULL
- `ShipCountrySnapshot` TEXT NOT NULL

Tanggal proses:

- `OrderDate` TEXT NOT NULL
- `RequiredDate` TEXT NOT NULL
- `ConfirmedAt` TEXT NULL
- `ShippedAt` TEXT NULL
- `CompletedAt` TEXT NULL
- `CancelledAt` TEXT NULL

Pengiriman:

- `ShipperID` INTEGER NULL FK -> `Shippers(ShipperID)`
- `ShippingRefNo` TEXT NULL

Nilai (rupiah integer):

- `ItemsSubtotalRp` INTEGER NOT NULL DEFAULT 0
- `ItemsDiscountRp` INTEGER NOT NULL DEFAULT 0
- `ShippingCostRp` INTEGER NOT NULL DEFAULT 0
- `GrandTotalRp` INTEGER NOT NULL DEFAULT 0

Kontrol konkurensi:

- `Version` INTEGER NOT NULL DEFAULT 1

Audit ringkas pada record:

- `CreatedByUserID` INTEGER NOT NULL FK -> `Users(UserID)`
- `UpdatedByUserID` INTEGER NOT NULL FK -> `Users(UserID)`
- `CreatedAt` TEXT NOT NULL
- `UpdatedAt` TEXT NOT NULL
- `CancelReason` TEXT NULL

Constraint minimum:

- `CHECK(RequiredDate >= OrderDate)`
- `CHECK(ShippingCostRp >= 0)`
- `CHECK(ItemsSubtotalRp >= 0 AND ItemsDiscountRp >= 0 AND GrandTotalRp >= 0)`
- `CHECK(Status != 'Cancelled' OR length(trim(COALESCE(CancelReason,''))) > 0)`
- `CHECK((Status != 'Shipped' AND Status != 'Completed') OR ShipperID IS NOT NULL)`

### B. `SalesOrderItems` (baru)

Kolom:

- `SalesOrderItemID` INTEGER PK AUTOINCREMENT
- `SalesOrderID` INTEGER NOT NULL FK -> `SalesOrders(SalesOrderID)` ON DELETE RESTRICT
- `ProductID` INTEGER NOT NULL FK -> `Products(ProductID)`

Snapshot produk/harga:

- `ProductNameSnapshot` TEXT NOT NULL
- `UnitNameSnapshot` TEXT NULL
- `UnitPriceRp` INTEGER NOT NULL

Diskon dan kuantitas:

- `Quantity` INTEGER NOT NULL
- `DiscountBps` INTEGER NOT NULL DEFAULT 0  -- basis points (0..10000)
- `DiscountAmountRp` INTEGER NOT NULL DEFAULT 0
- `LineNetRp` INTEGER NOT NULL DEFAULT 0

Constraint:

- `UNIQUE(SalesOrderID, ProductID)`
- `CHECK(Quantity > 0)`
- `CHECK(UnitPriceRp >= 0)`
- `CHECK(DiscountBps BETWEEN 0 AND 10000)`
- `CHECK(DiscountAmountRp >= 0 AND LineNetRp >= 0)`

### C. `SalesOrderStatusHistory` (baru)

Kolom:

- `HistoryID` INTEGER PK AUTOINCREMENT
- `SalesOrderID` INTEGER NOT NULL FK -> `SalesOrders`
- `FromStatus` TEXT NULL
- `ToStatus` TEXT NOT NULL
- `Action` TEXT NOT NULL  -- create/confirm/ship/complete/cancel
- `Reason` TEXT NULL
- `ActorUserID` INTEGER NOT NULL FK -> `Users`
- `CreatedAt` TEXT NOT NULL

Constraint:

- `CHECK(ToStatus IN ('Draft','Confirmed','Shipped','Completed','Cancelled'))`

### D. `IdempotencyKeys` (baru, generik)

Untuk retry aman pada aksi kritis (`confirm`, `ship`, `complete`, `cancel`, `stock-receipt`).

Kolom:

- `IdempotencyKeyID` INTEGER PK AUTOINCREMENT
- `Scope` TEXT NOT NULL  -- contoh: `order.confirm`
- `Key` TEXT NOT NULL
- `PayloadHash` TEXT NOT NULL
- `ResponseCode` INTEGER NOT NULL
- `ResponseBody` TEXT NOT NULL
- `CreatedAt` TEXT NOT NULL
- `ExpiresAt` TEXT NULL

Constraint:

- `UNIQUE(Scope, Key)`
- `CHECK(length(PayloadHash) = 64)`

---

## 3.3 Persediaan, reservasi, mutasi

### A. `InventoryBalances` (baru)

Satu baris per produk untuk angka stok terkini.

Kolom:

- `ProductID` INTEGER PK FK -> `Products(ProductID)`
- `PhysicalQty` INTEGER NOT NULL DEFAULT 0
- `ReservedQty` INTEGER NOT NULL DEFAULT 0
- `Version` INTEGER NOT NULL DEFAULT 1
- `UpdatedAt` TEXT NOT NULL

Constraint:

- `CHECK(PhysicalQty >= 0)`
- `CHECK(ReservedQty >= 0)`
- `CHECK(PhysicalQty >= ReservedQty)`

### B. `InventoryMutations` (baru, ledger)

Kolom:

- `MutationID` INTEGER PK AUTOINCREMENT
- `ProductID` INTEGER NOT NULL FK -> `Products(ProductID)`
- `MutationType` TEXT NOT NULL
  - `OPENING`, `RECEIPT`, `ADJUSTMENT_PLUS`, `ADJUSTMENT_MINUS`,
  - `ORDER_RESERVE`, `ORDER_RELEASE`, `ORDER_SHIP`
- `DeltaPhysicalQty` INTEGER NOT NULL DEFAULT 0
- `DeltaReservedQty` INTEGER NOT NULL DEFAULT 0
- `PhysicalAfter` INTEGER NOT NULL
- `ReservedAfter` INTEGER NOT NULL
- `ReferenceType` TEXT NOT NULL  -- `SalesOrder`, `StockReceipt`, `StockAdjustment`, `Opening`
- `ReferenceID` TEXT NOT NULL
- `Note` TEXT NULL
- `ActorUserID` INTEGER NOT NULL FK -> `Users(UserID)`
- `CreatedAt` TEXT NOT NULL

Constraint:

- `CHECK(PhysicalAfter >= 0)`
- `CHECK(ReservedAfter >= 0)`
- `CHECK(PhysicalAfter >= ReservedAfter)`
- `CHECK((DeltaPhysicalQty <> 0) OR (DeltaReservedQty <> 0))`

Index:

- `idx_inventory_mutations_product_created (ProductID, CreatedAt DESC)`
- `idx_inventory_mutations_reference (ReferenceType, ReferenceID)`

> Rekomendasi teknis: nilai `PhysicalAfter`/`ReservedAfter` diisi di service transaction yang sama agar query histori cepat dan audit mudah.

---

## 3.4 Penerimaan barang dan penyesuaian stok

### A. `StockReceipts`

Kolom:

- `StockReceiptID` INTEGER PK AUTOINCREMENT
- `ReceiptRefNo` TEXT NOT NULL UNIQUE
- `SupplierID` INTEGER NOT NULL FK -> `Suppliers(SupplierID)`
- `ReceiptDate` TEXT NOT NULL
- `Note` TEXT NULL
- `CreatedByUserID` INTEGER NOT NULL FK -> `Users(UserID)`
- `CreatedAt` TEXT NOT NULL

### B. `StockReceiptItems`

Kolom:

- `StockReceiptItemID` INTEGER PK AUTOINCREMENT
- `StockReceiptID` INTEGER NOT NULL FK -> `StockReceipts(StockReceiptID)` ON DELETE RESTRICT
- `ProductID` INTEGER NOT NULL FK -> `Products(ProductID)`
- `Quantity` INTEGER NOT NULL

Constraint:

- `UNIQUE(StockReceiptID, ProductID)`
- `CHECK(Quantity > 0)`

### C. `StockAdjustments`

Kolom:

- `StockAdjustmentID` INTEGER PK AUTOINCREMENT
- `AdjustmentRefNo` TEXT NOT NULL UNIQUE
- `AdjustmentDate` TEXT NOT NULL
- `Reason` TEXT NOT NULL
- `SourceReceiptID` INTEGER NULL FK -> `StockReceipts(StockReceiptID)`
- `CreatedByUserID` INTEGER NOT NULL FK -> `Users(UserID)`
- `CreatedAt` TEXT NOT NULL

### D. `StockAdjustmentItems`

Kolom:

- `StockAdjustmentItemID` INTEGER PK AUTOINCREMENT
- `StockAdjustmentID` INTEGER NOT NULL FK -> `StockAdjustments(StockAdjustmentID)` ON DELETE RESTRICT
- `ProductID` INTEGER NOT NULL FK -> `Products(ProductID)`
- `DeltaQty` INTEGER NOT NULL -- boleh + / -

Constraint:

- `UNIQUE(StockAdjustmentID, ProductID)`
- `CHECK(DeltaQty <> 0)`

> Validasi `PhysicalQty + DeltaQty >= ReservedQty` dilakukan dalam transaksi service saat update `InventoryBalances` + insert `InventoryMutations`.

---

## 3.5 Audit perubahan

### `AuditLogs` (baru, immutable)

Kolom:

- `AuditLogID` INTEGER PK AUTOINCREMENT
- `ActorUserID` INTEGER NULL FK -> `Users(UserID)`
- `Action` TEXT NOT NULL
- `ObjectType` TEXT NOT NULL  -- `SalesOrder`, `SalesOrderItem`, `Inventory`, `Product`, `User`, dll
- `ObjectID` TEXT NOT NULL
- `CorrelationID` TEXT NULL   -- request ID
- `MetadataJSON` TEXT NULL    -- ringkasan before/after yang aman
- `CreatedAt` TEXT NOT NULL

Aturan:

- Tidak ada endpoint update/delete untuk tabel audit.
- Jangan simpan password/token mentah.

Index:

- `idx_auditlogs_object (ObjectType, ObjectID, CreatedAt DESC)`
- `idx_auditlogs_actor_created (ActorUserID, CreatedAt DESC)`

---

## 4. Relasi antar tabel (ringkas)

```mermaid
erDiagram
    Users ||--o{ UserSessions : has
    Users ||--o{ SalesOrders : creates_updates
    Users ||--o{ SalesOrderStatusHistory : acts
    Users ||--o{ InventoryMutations : acts
    Users ||--o{ StockReceipts : records
    Users ||--o{ StockAdjustments : records
    Users ||--o{ AuditLogs : writes

    Customers ||--o{ SalesOrders : ordered_by
    Shippers ||--o{ SalesOrders : ships
    SalesOrders ||--|{ SalesOrderItems : contains
    SalesOrders ||--o{ SalesOrderStatusHistory : has

    Products ||--|| InventoryBalances : balance
    Products ||--o{ InventoryMutations : mutates
    Products ||--o{ SalesOrderItems : sold_item
    Products ||--o{ StockReceiptItems : received
    Products ||--o{ StockAdjustmentItems : adjusted

    Suppliers ||--o{ StockReceipts : source
    StockReceipts ||--|{ StockReceiptItems : details
    StockAdjustments ||--|{ StockAdjustmentItems : details
```

---

## 5. Aturan validasi database yang wajib dijaga

1. **State machine status pesanan**
   - Transisi valid: `Draft -> Confirmed -> Shipped -> Completed`.
   - Pembatalan valid: `Draft -> Cancelled`, `Confirmed -> Cancelled`.
   - Tidak ada transisi mundur dari status akhir.

2. **Integritas stok**
   - `PhysicalQty >= 0`, `ReservedQty >= 0`, `PhysicalQty >= ReservedQty` selalu benar.
   - `ORDER_RESERVE` hanya jika tersedia cukup.
   - `ORDER_SHIP` harus mengurangi fisik dan reservasi pada item yang sama secara atomik.

3. **Snapshot transaksi**
   - Saat item masuk order: simpan nama produk + harga snapshot.
   - Saat order dibuat/diubah Draft: simpan alamat snapshot.
   - Setelah `Confirmed`, item/harga/diskon/customer/alamat tidak boleh diubah.

4. **Kunci unik dan referensi**
   - Nomor dokumen unik: `OrderNumber`, `ReceiptRefNo`, `AdjustmentRefNo`.
   - Satu produk tidak boleh dobel per order/receipt/adjustment.

5. **Keamanan sesi**
   - Refresh token disimpan dalam bentuk hash.
   - Logout menandai sesi dicabut (`RevokedAt`).

---

## 6. Strategi migrasi bertahap (rencana file bernomor)

Contoh urutan setelah `001_create_auth_tables.sql`:

- `002_harden_users_and_sessions.sql`
  - Penyesuaian `Users` + buat `UserSessions` (atau perluas `RefreshTokens`).
- `003_create_sales_orders.sql`
  - `SalesOrders`, `SalesOrderItems`, `SalesOrderStatusHistory`, index utama.
- `004_create_inventory_core.sql`
  - `InventoryBalances`, `InventoryMutations`.
- `005_create_stock_receipt_and_adjustment.sql`
  - `StockReceipts`, `StockReceiptItems`, `StockAdjustments`, `StockAdjustmentItems`.
- `006_create_audit_and_idempotency.sql`
  - `AuditLogs`, `IdempotencyKeys`.
- `007_seed_inventory_opening_from_products.sql`
  - Inisialisasi `InventoryBalances` dari `Products.UnitsInStock` sebagai mutasi `OPENING` (dijalankan sekali, terdokumentasi).

Catatan:

- Semua migrasi dijalankan pada DB pengembangan terpisah (`tmp/dev-migrations.db`) terlebih dahulu.
- Tidak menjalankan migrasi ke `northwind.db` tanpa keputusan eksplisit.

---

## 7. Dampak implementasi backend setelah migrasi

Setelah skema siap, urutan implementasi aplikasi:

1. Login/refresh/logout + cek akun nonaktif.
2. Middleware role + ownership (`sales` hanya order miliknya).
3. Service pesanan Draft -> Confirmed + reservasi stok atomik.
4. Service Ship/Complete/Cancel + mutasi stok + audit.
5. Daftar/detail/laporan membaca tabel baru dengan definisi FRD yang konsisten.

Dokumen ini menjadi acuan sebelum pembuatan file migrasi SQL final.
