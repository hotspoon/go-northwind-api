package config

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"northwind-api/internal/migrations"
)

func TestValidateSchemaRejectsEmptyDatabaseWithoutCreatingTables(t *testing.T) {
	db := SetupDB(filepath.Join(t.TempDir(), "empty.db"))
	defer db.Close()
	err := ValidateSchema(context.Background(), db)
	if err == nil || !strings.Contains(err.Error(), "DB_PATH") {
		t.Fatalf("expected actionable schema error, got %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("schema validation mutated database: count=%d error=%v", count, err)
	}
}

func TestValidateSchemaAcceptsMigrationsAndRejectsMissingBusinessColumns(t *testing.T) {
	db := SetupDB(filepath.Join(t.TempDir(), "migrated.db"))
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err := db.Exec(`
		CREATE TABLE Employees(EmployeeID INTEGER PRIMARY KEY);
		CREATE TABLE Customers(CustomerID TEXT PRIMARY KEY);
		CREATE TABLE Orders(OrderID INTEGER PRIMARY KEY);
		CREATE TABLE Categories(CategoryID INTEGER PRIMARY KEY);
		CREATE TABLE Suppliers(SupplierID INTEGER PRIMARY KEY);
		CREATE TABLE Shippers(ShipperID INTEGER PRIMARY KEY);
		CREATE TABLE Products(ProductID INTEGER PRIMARY KEY, UnitsInStock INTEGER, ReorderLevel INTEGER);
	`)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.Run(context.Background(), db, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	if err := ValidateSchema(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP INDEX idx_orders_sales_user; ALTER TABLE Orders DROP COLUMN SalesUserID`); err != nil {
		t.Fatal(err)
	}
	if err := ValidateSchema(context.Background(), db); err == nil || !strings.Contains(err.Error(), "kepemilikan pesanan") {
		t.Fatalf("missing migration 008 column was not detected: %v", err)
	}
}
