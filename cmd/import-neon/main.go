package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"time"

	"northwind-api/internal/postgres"

	"github.com/joho/godotenv"
)

func main() {
	source := flag.String("source", "", "path file SQLite sumber")
	targetEnv := flag.String("target-env", "DB_PATH_NEON", "nama variabel URL PostgreSQL")
	backup := flag.String("backup-only", "", "buat snapshot SQLite di path baru tanpa membuka PostgreSQL")
	flag.Parse()
	_ = godotenv.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if *backup != "" {
		if err := postgres.BackupSQLite(ctx, *source, *backup); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("Backup SQLite berhasil dibuat")
		return
	}
	if err := run(ctx, *source, os.Getenv(*targetEnv)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, source, target string) error {
	if source == "" {
		return fmt.Errorf("gunakan -source untuk memilih SQLite sumber")
	}
	connect, cancel := context.WithTimeout(ctx, 15*time.Second)
	db, err := postgres.Open(connect, target)
	cancel()
	if err != nil {
		return err
	}
	defer db.Close()
	counts, err := postgres.ImportSQLite(ctx, db, source)
	if err != nil {
		return err
	}
	tables := make([]string, 0, len(counts))
	for name := range counts {
		tables = append(tables, name)
	}
	sort.Strings(tables)
	for _, name := range tables {
		fmt.Printf("%s: %d baris\n", name, counts[name])
	}
	return nil
}
