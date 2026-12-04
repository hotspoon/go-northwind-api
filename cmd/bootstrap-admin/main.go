package main

import (
	"context"
	"flag"
	"log"
	"os"
	"strings"
	"time"

	"northwind-api/internal/postgres"

	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
)

func main() {
	targetEnv := flag.String("target-env", "DB_PATH_NEON", "nama variabel URL PostgreSQL")
	flag.Parse()
	_ = godotenv.Load()

	username := strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_USERNAME"))
	password := os.Getenv("BOOTSTRAP_ADMIN_PASSWORD")

	if len(username) < 3 || len(username) > 100 {
		log.Fatal("username harus 3–100 byte")
	}
	if len(password) < 12 || len(password) > 72 {
		log.Fatal("password harus 12–72 byte")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Fatal("gagal membuat hash password")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := postgres.Open(ctx, os.Getenv(*targetEnv))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if err := postgres.Validate(ctx, db); err != nil {
		log.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		log.Fatal("gagal membuka transaksi admin")
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(86020929)"); err != nil {
		log.Fatal("gagal mengunci pembuatan admin")
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO Users (Username, PasswordHash, Role)
		SELECT $1, $2, 'admin'
		WHERE NOT EXISTS (SELECT 1 FROM Users)
	`, username, string(hash))
	if err != nil {
		log.Fatal("gagal membuat admin")
	}

	affected, err := result.RowsAffected()
	if err != nil {
		log.Fatal("gagal memeriksa hasil insert: ", err)
	}
	if affected == 0 {
		log.Fatal("bootstrap hanya berlaku saat tabel Users masih kosong")
	}
	if err := tx.Commit(); err != nil {
		log.Fatal("gagal menyimpan admin")
	}

	log.Print("admin pertama berhasil dibuat")
}
