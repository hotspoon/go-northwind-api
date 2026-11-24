package config

import (
	"context"
	"database/sql"
	"fmt"
)

// ValidateSchema memeriksa struktur tanpa membaca isi tabel atau menjalankan migrasi.
func ValidateSchema(ctx context.Context, db *sql.DB) error {
	checks := []struct{ name, query string }{
		{"akun", `SELECT UserID, Username, PasswordHash, Role, IsActive, DisabledAt FROM Users LIMIT 0`},
		{"sesi", `SELECT SessionID, UserID, RefreshTokenHash, ExpiresAt, RevokedAt FROM UserSessions LIMIT 0`},
		{"audit", `SELECT ActorUserID, Action, ObjectType, ObjectID, MetadataJSON FROM AuditLogs LIMIT 0`},
		{"kepemilikan pelanggan", `SELECT SalesUserID, IsActive FROM Customers LIMIT 0`},
		{"kepemilikan pesanan", `SELECT SalesUserID FROM Orders LIMIT 0`},
		{"kategori aktif", `SELECT IsActive FROM Categories LIMIT 0`},
		{"supplier aktif", `SELECT IsActive FROM Suppliers LIMIT 0`},
		{"kurir aktif", `SELECT IsActive FROM Shippers LIMIT 0`},
		{"master produk MVP", `SELECT UnitName, UnitPriceRp, ReorderLevel FROM Products LIMIT 0`},
		{"saldo produk", `SELECT ProductID, PhysicalQty, ReservedQty FROM InventoryBalances LIMIT 0`},
		{"ringkasan MVP", `SELECT SalesUserID, Status, CompletedAt, ItemsSubtotalRp, ItemsDiscountRp FROM SalesOrders LIMIT 0`},
	}
	for _, check := range checks {
		rows, err := db.QueryContext(ctx, check.query)
		if err != nil {
			return fmt.Errorf("skema %s belum siap; pastikan DB_PATH menunjuk database development yang sudah dimigrasi: %w", check.name, err)
		}
		if err := rows.Close(); err != nil {
			return fmt.Errorf("periksa skema %s: %w", check.name, err)
		}
	}
	return nil
}
