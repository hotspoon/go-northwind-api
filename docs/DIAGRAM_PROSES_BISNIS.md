# Diagram proses bisnis — Sistem Operasional Distributor

Baca dari gambaran bisnis, lalu ikuti satu pesanan dari penerimaan barang sampai masuk laporan. [BRD](BRD-sistem-operasional-distributor.md) merangkum tujuan dan cakupan.

## 1. Hubungan antar pihak

Arus barang bergerak dari supplier ke gudang, lalu lewat kurir ke pelanggan. Admin dan sales mencatat kejadian bisnis di sistem, sementara pemilik membaca hasilnya.

```mermaid
flowchart LR
    Supplier["Supplier"] -->|Barang masuk| Gudang["Gudang distributor"]
    Gudang -->|Barang keluar| Kurir["Kurir"]
    Kurir -->|Barang diterima| Pelanggan["Pelanggan usaha"]
    Pelanggan -->|Informasi pesanan| Sales["Sales"]
    Sales -->|Draft pesanan| Sistem["Sistem Operasional Distributor"]
    Gudang -->|Penerimaan dan saldo| Admin["Admin operasional"]
    Admin -->|Master, stok, dan status pesanan| Sistem
    Sistem -->|Dashboard, laporan, dan audit| Pemilik["Pemilik"]
```

## 2. Flowchart operasional dari barang masuk sampai penjualan

```mermaid
flowchart TD
    A["Admin menyiapkan produk, supplier, pelanggan, dan kurir"] --> B["Admin mencatat penerimaan dari supplier"]
    B --> C["Sistem menambah stok fisik dan mencatat mutasi"]
    C --> D["Sales atau admin membuat draft"]
    D --> E["Sistem menyimpan snapshot dan menghitung total"]
    E --> F{"Keputusan atas draft"}
    F -->|Perlu revisi| D
    F -->|Batalkan| M["Admin mencatat alasan pembatalan"]
    F -->|Konfirmasi| G{"Master aktif dan semua stok cukup?"}
    G -->|Tidak| H["Pesanan tetap Draft dan saldo tetap"]
    H --> F
    G -->|Ya| I["Reservasi semua item dan kunci detail pesanan"]
    I --> J{"Tindakan admin"}
    J -->|Batalkan| N["Lepas reservasi dan catat alasan"]
    J -->|Kirim| K["Catat kurir dan waktu kirim, kurangi fisik dan reservasi"]
    K --> L["Admin mencatat waktu barang diterima pelanggan"]
    L --> O["Completed masuk laporan menurut tanggal selesai"]
    M --> P["Cancelled tersimpan dalam riwayat"]
    N --> P
```

Penerimaan berjalan kapan pun barang masuk. Pesanan dapat dibuat dari stok yang sudah tercatat, dan draft boleh disimpan meski stok kurang. Bila satu item gagal dicek, konfirmasi seluruh pesanan ditolak.

## 3. Diagram status pesanan

```mermaid
stateDiagram-v2
    [*] --> Draft: Buat pesanan
    Draft --> Draft: Revisi isi dan hitung ulang total
    Draft --> Confirmed: Konfirmasi dan reservasi
    Draft --> Cancelled: Batalkan dengan alasan
    Confirmed --> Cancelled: Batalkan dan lepas reservasi
    Confirmed --> Shipped: Kirim dan mutasi stok
    Shipped --> Completed: Catat penerimaan pelanggan
    Completed --> [*]
    Cancelled --> [*]
```

Completed menandakan barang sudah diterima. Pelunasan berada di luar MVP. Jika pesanan terkonfirmasi perlu diubah sebelum kirim, admin membatalkannya dan tim membuat draft baru.

## 4. Interaksi tim dan sistem

```mermaid
sequenceDiagram
    participant S as Sales
    participant A as Admin
    participant API as Sistem
    participant P as Pemilik
    A->>API: Catat penerimaan barang
    API-->>A: Stok fisik bertambah dan mutasi tercatat
    S->>API: Simpan draft dengan pelanggan dan item
    API-->>S: Draft, harga snapshot, total, dan peringatan bila stok kurang
    A->>API: Tinjau draft dan konfirmasi
    alt Seluruh item dapat dialokasikan
        API-->>A: Confirmed dan stok terreservasi
        A->>API: Catat pengiriman
        API-->>A: Shipped, stok fisik dan reservasi turun
        A->>API: Catat penerimaan pelanggan
        API-->>A: Completed
        P->>API: Buka laporan periode penyelesaian
        API-->>P: Nilai item neto, ongkos kirim, dan total pesanan
    else Master nonaktif atau stok kurang
        API-->>A: Konfirmasi ditolak, pesanan tetap Draft
    end
```

## 5. Hubungan data utama

```mermaid
flowchart LR
    Master["Pelanggan, produk, dan kurir"] -->|Referensi dan data transaksi| Pesanan["Pesanan dan item"]
    Supplier["Supplier dan produk"] --> Penerimaan["Penerimaan barang"]
    Penerimaan -->|Barang masuk| Mutasi["Riwayat mutasi stok"]
    Koreksi["Penyesuaian beralasan"] --> Mutasi
    Pesanan -->|Konfirmasi, kirim, atau batal dari Confirmed| Mutasi
    Mutasi -->|Perbarui dalam transaksi yang sama| Saldo["Saldo fisik dan reservasi"]
    Pesanan -->|Hanya Completed| Laporan["Laporan penjualan"]
    Saldo -->|Stok tersedia dan indikator minimum| Dasbor["Dashboard"]
    Laporan --> Dasbor
    Pesanan --> Audit["Riwayat audit"]
    Penerimaan --> Audit
    Koreksi --> Audit
    Master -->|Perubahan master| Audit
    Akun["Perubahan akun"] --> Audit
```

Diagram ini menggambarkan hubungan bisnis. Skema tabel dan kunci tersedia di [rancangan database MVP](DB_DESIGN_MVP.md).

## 6. Contoh satu transaksi

Kedai membeli **6 unit kopi** seharga **Rp25.000 per unit**, dengan diskon item **10%** dan ongkos kirim **Rp15.000**. Mulai dari saldo kosong, admin menerima **10 unit** dari supplier.

| Kejadian | Fisik | Reservasi | Tersedia | Dampak pada laporan penjualan |
| --- | ---: | ---: | ---: | --- |
| Terima 10 unit | 10 | 0 | 10 | Belum ada penjualan |
| Buat draft 6 unit | 10 | 0 | 10 | Belum ada penjualan |
| Konfirmasi | 10 | 6 | 4 | Belum ada penjualan |
| Kirim | 4 | 0 | 4 | Belum ada penjualan |
| Tandai diterima | 4 | 0 | 4 | Penjualan neto Rp135.000 pada tanggal selesai |

Subtotal Rp150.000 dikurangi diskon Rp15.000 menghasilkan penjualan neto Rp135.000. Ongkos kirim Rp15.000 membuat total pesanan Rp150.000.

Jika admin membatalkan pesanan setelah konfirmasi dan sebelum kirim, saldo menjadi **fisik 10, reservasi 0, tersedia 10**. Pesanan masuk riwayat pembatalan. Nilai penjualan tetap nol.

## Rujukan lanjutan

- [Aturan dan skenario penerimaan](FRD-sistem-operasional-distributor.md)
- [Kontrak API per tahap](API_IMPLEMENTATION_PLAN.md)
- [Status implementasi dan hasil verifikasi](PROJECT_STATUS.md)
