package migrations

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestRunApplyAndSkipAppliedMigration(t *testing.T) {
	migrationsDir := t.TempDir()

	writeMigrationFile(t, migrationsDir, "001_create_test_items.sql", `
CREATE TABLE TestItems (
    ID INTEGER PRIMARY KEY,
    Name TEXT NOT NULL
);
`)
	writeMigrationFile(t, migrationsDir, "002_seed_test_items.sql", `
INSERT INTO TestItems (ID, Name)
VALUES (1, 'sample');
`)

	db := openTestDB(t)
	ctx := context.Background()

	if err := Run(ctx, db, migrationsDir); err != nil {
		t.Fatalf("run pertama gagal: %v", err)
	}

	if err := Run(ctx, db, migrationsDir); err != nil {
		t.Fatalf("run kedua (harus skip) gagal: %v", err)
	}

	var migrationCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM SchemaMigrations`).Scan(&migrationCount); err != nil {
		t.Fatalf("query jumlah migration gagal: %v", err)
	}
	if migrationCount != 2 {
		t.Fatalf("jumlah migration tersimpan = %d, mau = 2", migrationCount)
	}

	var rowCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM TestItems`).Scan(&rowCount); err != nil {
		t.Fatalf("query jumlah data TestItems gagal: %v", err)
	}
	if rowCount != 1 {
		t.Fatalf("jumlah data TestItems = %d, mau = 1", rowCount)
	}
}

func TestRunRejectChecksumChanges(t *testing.T) {
	migrationsDir := t.TempDir()
	writeMigrationFile(t, migrationsDir, "001_create_things.sql", `
CREATE TABLE Things (
    ID INTEGER PRIMARY KEY
);
`)

	db := openTestDB(t)
	ctx := context.Background()

	if err := Run(ctx, db, migrationsDir); err != nil {
		t.Fatalf("run awal gagal: %v", err)
	}

	writeMigrationFile(t, migrationsDir, "001_create_things.sql", `
CREATE TABLE Things (
    ID INTEGER PRIMARY KEY,
    Name TEXT
);
`)

	err := Run(ctx, db, migrationsDir)
	if err == nil {
		t.Fatalf("harusnya gagal karena checksum berubah")
	}
	if !strings.Contains(err.Error(), "checksum migration") {
		t.Fatalf("error tidak mengandung pesan checksum: %v", err)
	}
}

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open test db gagal: %v", err)
	}

	t.Cleanup(func() {
		_ = db.Close()
	})

	return db
}

func writeMigrationFile(t *testing.T, dir, fileName, sqlContent string) {
	t.Helper()

	fullPath := filepath.Join(dir, fileName)
	if err := os.WriteFile(fullPath, []byte(sqlContent), 0o644); err != nil {
		t.Fatalf("gagal tulis migration file %s: %v", fullPath, err)
	}
}
