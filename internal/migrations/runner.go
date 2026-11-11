package migrations

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var migrationFilePattern = regexp.MustCompile(`^(\d+)_([A-Za-z0-9_]+)\.sql$`)

const schemaMigrationsDDL = `CREATE TABLE IF NOT EXISTS SchemaMigrations (
    Version INTEGER PRIMARY KEY,
    Name TEXT NOT NULL,
    Checksum TEXT NOT NULL,
    AppliedAt TEXT NOT NULL DEFAULT (
        strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
    )
);`

type Migration struct {
	Version  int
	Name     string
	FileName string
	SQL      string
	Checksum string
}

type appliedMigration struct {
	Name     string
	Checksum string
}

func Run(ctx context.Context, db *sql.DB, migrationsDir string) error {
	migrations, err := Load(migrationsDir)
	if err != nil {
		return err
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("ambil koneksi database: %w", err)
	}
	defer conn.Close()

	if err := enableForeignKeys(ctx, conn); err != nil {
		return err
	}

	if err := ensureSchemaMigrationsTable(ctx, conn); err != nil {
		return err
	}

	applied, err := loadAppliedMigrations(ctx, conn)
	if err != nil {
		return err
	}

	for _, migration := range migrations {
		if old, ok := applied[migration.Version]; ok {
			if old.Checksum != migration.Checksum {
				return fmt.Errorf(
					"checksum migration %03d_%s berubah (tersimpan=%s, sekarang=%s)",
					migration.Version,
					migration.Name,
					old.Checksum,
					migration.Checksum,
				)
			}
			continue
		}

		if err := applyMigration(ctx, conn, migration); err != nil {
			return err
		}
	}

	return nil
}

func Load(migrationsDir string) ([]Migration, error) {
	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return nil, fmt.Errorf("baca direktori migrasi %q: %w", migrationsDir, err)
	}

	migrations := make([]Migration, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		if strings.ToLower(filepath.Ext(entry.Name())) != ".sql" {
			continue
		}

		matches := migrationFilePattern.FindStringSubmatch(entry.Name())
		if matches == nil {
			return nil, fmt.Errorf("nama migration tidak valid %q (format: NNN_nama.sql)", entry.Name())
		}

		version, err := strconv.Atoi(matches[1])
		if err != nil {
			return nil, fmt.Errorf("parse versi migration %q: %w", entry.Name(), err)
		}

		content, err := os.ReadFile(filepath.Join(migrationsDir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("baca migration %q: %w", entry.Name(), err)
		}

		sum := sha256.Sum256(content)
		migrations = append(migrations, Migration{
			Version:  version,
			Name:     matches[2],
			FileName: entry.Name(),
			SQL:      string(content),
			Checksum: hex.EncodeToString(sum[:]),
		})
	}

	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].Version < migrations[j].Version
	})

	for i := 1; i < len(migrations); i++ {
		if migrations[i-1].Version == migrations[i].Version {
			return nil, fmt.Errorf(
				"duplikat versi migration %03d (%s dan %s)",
				migrations[i].Version,
				migrations[i-1].FileName,
				migrations[i].FileName,
			)
		}
	}

	return migrations, nil
}

func enableForeignKeys(ctx context.Context, conn *sql.Conn) error {
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = ON;"); err != nil {
		return fmt.Errorf("aktifkan foreign_keys: %w", err)
	}

	var enabled int
	if err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys;").Scan(&enabled); err != nil {
		return fmt.Errorf("verifikasi foreign_keys: %w", err)
	}
	if enabled != 1 {
		return fmt.Errorf("PRAGMA foreign_keys tidak aktif")
	}

	return nil
}

func ensureSchemaMigrationsTable(ctx context.Context, conn *sql.Conn) error {
	if _, err := conn.ExecContext(ctx, schemaMigrationsDDL); err != nil {
		return fmt.Errorf("buat tabel SchemaMigrations: %w", err)
	}
	return nil
}

func loadAppliedMigrations(ctx context.Context, conn *sql.Conn) (map[int]appliedMigration, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT Version, Name, Checksum
		FROM SchemaMigrations
		ORDER BY Version ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("baca migration yang sudah diterapkan: %w", err)
	}
	defer rows.Close()

	applied := make(map[int]appliedMigration)
	for rows.Next() {
		var (
			version  int
			name     string
			checksum string
		)
		if err := rows.Scan(&version, &name, &checksum); err != nil {
			return nil, fmt.Errorf("scan SchemaMigrations: %w", err)
		}
		applied[version] = appliedMigration{
			Name:     name,
			Checksum: checksum,
		}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterasi SchemaMigrations: %w", err)
	}

	return applied, nil
}

func applyMigration(ctx context.Context, conn *sql.Conn, migration Migration) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mulai transaksi migration %03d_%s: %w", migration.Version, migration.Name, err)
	}

	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if _, err := tx.ExecContext(ctx, migration.SQL); err != nil {
		return fmt.Errorf("jalankan migration %03d_%s: %w", migration.Version, migration.Name, err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO SchemaMigrations (Version, Name, Checksum)
		VALUES (?, ?, ?)
	`, migration.Version, migration.Name, migration.Checksum); err != nil {
		return fmt.Errorf("catat migration %03d_%s: %w", migration.Version, migration.Name, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration %03d_%s: %w", migration.Version, migration.Name, err)
	}
	committed = true

	return nil
}
