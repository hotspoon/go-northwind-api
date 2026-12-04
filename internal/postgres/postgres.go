package postgres

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
)

//go:embed schema/*.sql
var schema embed.FS

const migrationTable = `CREATE TABLE IF NOT EXISTS PostgreSQLSchemaMigrations (
	Version bigint PRIMARY KEY, Name text NOT NULL, Checksum text NOT NULL,
	AppliedAt timestamptz NOT NULL DEFAULT now())`

var migrations = []string{"001_schema.sql", "002_guards.sql"}

func Open(ctx context.Context, url string) (*sql.DB, error) {
	if url == "" {
		return nil, errors.New("DB_PATH_NEON wajib diisi")
	}
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, errors.New("format DB_PATH_NEON tidak valid")
	}
	// Use bound parameters without prepared statement names across transactions.
	cfg.DefaultQueryExecMode = pgx.QueryExecModeExec
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(2)
	db.SetConnMaxIdleTime(2 * time.Minute)
	if err := ping(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func ping(ctx context.Context, db *sql.DB) error {
	for attempt := 0; ; attempt++ {
		probe, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := db.PingContext(probe)
		cancel()
		if err == nil {
			return nil
		}
		var serverErr *pgconn.PgError
		if errors.As(err, &serverErr) {
			return safeError("koneksi PostgreSQL", err)
		}
		var networkErr *net.OpError
		retry := errors.As(err, &networkErr) || errors.Is(err, io.EOF) ||
			errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, context.DeadlineExceeded)
		if !retry {
			return safeError("koneksi PostgreSQL", err)
		}
		if attempt == 2 || ctx.Err() != nil {
			break
		}
		select {
		case <-ctx.Done():
			return errors.New("koneksi PostgreSQL gagal karena batas waktu jaringan")
		case <-time.After(time.Duration(attempt+1) * time.Second):
		}
	}
	return errors.New("koneksi PostgreSQL gagal karena gangguan jaringan atau koneksi terputus")
}

func safeError(stage string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return fmt.Errorf("%s gagal (SQLSTATE %s)", stage, pgErr.Code)
	}
	return fmt.Errorf("%s gagal (%T)", stage, err)
}

func apply(ctx context.Context, tx *sql.Tx, version int, name string) error {
	content, err := schema.ReadFile("schema/" + name)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, string(content)); err != nil {
		return safeError(name, err)
	}
	checksum := fmt.Sprintf("%x", sha256.Sum256(content))
	_, err = tx.ExecContext(ctx, "INSERT INTO PostgreSQLSchemaMigrations (Version, Name, Checksum) VALUES ($1,$2,$3)", version, name, checksum)
	if err != nil {
		return safeError("catat versi skema", err)
	}
	return nil
}

func Validate(ctx context.Context, db *sql.DB) error {
	for i, name := range migrations {
		content, err := schema.ReadFile("schema/" + name)
		if err != nil {
			return err
		}
		var checksum string
		err = db.QueryRowContext(ctx, "SELECT Checksum FROM PostgreSQLSchemaMigrations WHERE Version=$1 AND Name=$2", i+1, name).Scan(&checksum)
		if err != nil || checksum != fmt.Sprintf("%x", sha256.Sum256(content)) {
			return fmt.Errorf("versi atau checksum skema PostgreSQL tidak cocok untuk %s", name)
		}
	}
	return nil
}

// Migrate installs pending versions in the connection's current schema.
func Migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return safeError("buka transaksi skema", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(86020928)"); err != nil {
		return safeError("kunci skema", err)
	}
	if _, err := tx.ExecContext(ctx, migrationTable); err != nil {
		return safeError("buat riwayat skema", err)
	}
	for i, name := range migrations {
		var appliedName, checksum string
		err := tx.QueryRowContext(ctx, "SELECT Name, Checksum FROM PostgreSQLSchemaMigrations WHERE Version=$1", i+1).Scan(&appliedName, &checksum)
		if errors.Is(err, sql.ErrNoRows) {
			if err := apply(ctx, tx, i+1, name); err != nil {
				return err
			}
			continue
		}
		content, readErr := schema.ReadFile("schema/" + name)
		if err != nil || readErr != nil || appliedName != name || checksum != fmt.Sprintf("%x", sha256.Sum256(content)) {
			return fmt.Errorf("versi atau checksum skema PostgreSQL tidak cocok untuk %s", name)
		}
	}
	return tx.Commit()
}
