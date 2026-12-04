package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"northwind-api/internal/migrations"
	"northwind-api/internal/postgres"

	"github.com/joho/godotenv"
	_ "modernc.org/sqlite"
)

func main() {
	dbPath := flag.String("db", "", "path SQLite arsip untuk runner versi lama")
	targetEnv := flag.String("target-env", "DB_PATH_NEON", "nama variabel URL PostgreSQL")
	migrationsDir := flag.String("dir", "migrations", "direktori file migrasi SQL")
	allowNorthwind := flag.Bool("allow-northwind", false, "izinkan menjalankan migrasi ke northwind.db")
	timeout := flag.Duration("timeout", 30*time.Second, "batas waktu eksekusi")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	if *dbPath == "" {
		_ = godotenv.Load()
		db, err := postgres.Open(ctx, os.Getenv(*targetEnv))
		if err != nil {
			fail(err.Error())
		}
		defer db.Close()
		if err := postgres.Migrate(ctx, db); err != nil {
			fail(fmt.Sprintf("migrasi PostgreSQL gagal (%T): periksa target dan versi skema", err))
		}
		fmt.Println("Migrasi skema PostgreSQL selesai")
		return
	}

	if !*allowNorthwind && isNorthwindDB(*dbPath) {
		fail("refuse menjalankan migrasi ke northwind.db tanpa -allow-northwind")
	}

	if err := ensureParentDirectory(*dbPath); err != nil {
		fail(fmt.Sprintf("gagal menyiapkan direktori database: %v", err))
	}

	db, err := sql.Open("sqlite", *dbPath)
	if err != nil {
		fail(fmt.Sprintf("gagal membuka database: %v", err))
	}
	defer db.Close()

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := db.PingContext(ctx); err != nil {
		fail(fmt.Sprintf("gagal menghubungkan database: %v", err))
	}

	if err := migrations.Run(ctx, db, *migrationsDir); err != nil {
		fail(fmt.Sprintf("migrasi gagal: %v", err))
	}

	fmt.Printf("Migrasi selesai. DB target: %s\n", *dbPath)
}

func ensureParentDirectory(dbPath string) error {
	parent := filepath.Dir(dbPath)
	if parent == "." || parent == "" {
		return nil
	}
	return os.MkdirAll(parent, 0o755)
}

func isNorthwindDB(dbPath string) bool {
	base := filepath.Base(filepath.Clean(dbPath))
	return strings.EqualFold(base, "northwind.db")
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}
