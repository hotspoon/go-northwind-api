package config

import (
	"path/filepath"
	"testing"
)

func TestSetupDBConnectsSQLite(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "core-test.db")
	db := SetupDB(dbPath)
	t.Cleanup(func() {
		_ = db.Close()
	})

	if err := db.Ping(); err != nil {
		t.Fatalf("ping database gagal: %v", err)
	}

	var value int
	if err := db.QueryRow("SELECT 1").Scan(&value); err != nil {
		t.Fatalf("query sederhana gagal: %v", err)
	}
	if value != 1 {
		t.Fatalf("hasil query = %d, mau = 1", value)
	}
}
