package main

import (
	"database/sql"
	"flag"
	"log"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

func main() {
	dbPath := flag.String("db", "", "Path database dev yang sudah dimigrasi")
	flag.Parse()

	if *dbPath == "" || strings.EqualFold(filepath.Base(*dbPath), "northwind.db") {
		log.Fatal("isi -db dengan path database dev yang sudah dimigrasi")
	}

	info, err := os.Stat(*dbPath)
	if err != nil || !info.Mode().IsRegular() {
		log.Fatal("file database dev tidak ditemukan atau bukan file biasa")
	}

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

	db, err := sql.Open("sqlite", *dbPath)
	if err != nil {
		log.Fatal("gagal membuka database: ", err)
	}
	defer db.Close()

	result, err := db.Exec(`
		INSERT INTO Users (Username, PasswordHash, Role)
		SELECT ?, ?, 'admin'
		WHERE NOT EXISTS (SELECT 1 FROM Users)
	`, username, string(hash))
	if err != nil {
		log.Fatal("gagal membuat admin: ", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		log.Fatal("gagal memeriksa hasil insert: ", err)
	}
	if affected == 0 {
		log.Fatal("bootstrap hanya berlaku saat tabel Users masih kosong")
	}

	log.Print("admin pertama berhasil dibuat")
}
