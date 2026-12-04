package postgres

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	_ "modernc.org/sqlite"
)

// Order follows the foreign keys of schema 001.
var importTables = strings.Fields(`Categories CustomerDemographics Employees Regions Shippers Suppliers Territories
	SQLiteSchemaMigrations Users RefreshTokens UserSessions StockReceipts StockAdjustments AuditLogs IdempotencyKeys
	Customers EmployeeTerritories Orders Products SalesOrders SalesOrderItems SalesOrderStatusHistory InventoryBalances
	InventoryMutations StockReceiptItems StockAdjustmentItems CustomerCustomerDemo OrderDetails`)

func ImportSQLite(ctx context.Context, db *sql.DB, sourcePath string) (map[string]int, error) {
	source, err := openSQLiteSource(sourcePath)
	if err != nil {
		return nil, err
	}
	defer source.Close()
	return importSnapshot(ctx, db, source)
}

func openSQLiteSource(sourcePath string) (*sql.DB, error) {
	if sourcePath == "" {
		return nil, fmt.Errorf("path sumber SQLite wajib diisi")
	}
	p, err := filepath.Abs(sourcePath)
	if err != nil {
		return nil, err
	}
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	sourceURL := url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro"}
	source, err := sql.Open("sqlite", sourceURL.String())
	if err != nil {
		return nil, safeError("buka SQLite", err)
	}
	return source, nil
}

// BackupSQLite uses SQLite's own snapshot mechanism, including committed WAL data.
func BackupSQLite(ctx context.Context, sourcePath, backupPath string) error {
	if _, err := os.Lstat(backupPath); !os.IsNotExist(err) {
		return fmt.Errorf("path backup harus baru dan dapat diakses")
	}
	source, err := openSQLiteSource(sourcePath)
	if err != nil {
		return err
	}
	defer source.Close()
	if _, err := source.ExecContext(ctx, "VACUUM INTO ?", backupPath); err != nil {
		return safeError("buat backup SQLite", err)
	}
	return nil
}

func importSnapshot(ctx context.Context, db *sql.DB, source *sql.DB) (map[string]int, error) {
	read, err := source.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, safeError("buka snapshot SQLite", err)
	}
	defer read.Rollback()
	if err := validateSource(ctx, read); err != nil {
		return nil, err
	}

	write, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, safeError("buka transaksi PostgreSQL", err)
	}
	defer write.Rollback()
	_, err = write.ExecContext(ctx, `SET LOCAL search_path = public;
		SELECT pg_advisory_xact_lock(86020928)`)
	if err != nil {
		return nil, safeError("kunci impor", err)
	}
	var populated bool
	err = write.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
		WHERE n.nspname='public' AND c.relkind IN ('r','p','v','m','S','f')
	)`).Scan(&populated)
	if err != nil {
		return nil, safeError("periksa target", err)
	}
	if populated {
		return nil, fmt.Errorf("impor ditolak karena skema public sudah berisi objek")
	}
	_, err = write.ExecContext(ctx, migrationTable+`;
		CREATE TABLE SQLiteImport (ID integer PRIMARY KEY CHECK (ID=1),
		ImportedAt timestamptz NOT NULL DEFAULT now(), TableCount integer NOT NULL)`)
	if err != nil {
		return nil, safeError("buat metadata impor", err)
	}
	if err := apply(ctx, write, 1, "001_schema.sql"); err != nil {
		return nil, err
	}
	// Employees can reference another employee that appears later in a copy batch.
	_, err = write.ExecContext(ctx, `ALTER TABLE Employees ALTER CONSTRAINT employees_reportsto_fkey DEFERRABLE INITIALLY DEFERRED`)
	if err != nil {
		return nil, safeError("tunda validasi relasi karyawan", err)
	}
	counts := make(map[string]int, len(importTables))
	for _, table := range importTables {
		count, err := copyTable(ctx, read, write, table)
		if err != nil {
			return nil, err
		}
		counts[table] = count
	}
	_, err = write.ExecContext(ctx, `SET CONSTRAINTS ALL IMMEDIATE;
		UPDATE UserSessions SET RevokedAt=GREATEST(IssuedAt,to_char(clock_timestamp() AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.MS"Z"')),
		RevokedReason='database_migration' WHERE RevokedAt IS NULL;
		UPDATE RefreshTokens SET RevokedAt=GREATEST(CreatedAt,to_char(clock_timestamp() AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.MS"Z"'))
		WHERE RevokedAt IS NULL`)
	if err != nil {
		return nil, safeError("validasi relasi dan cabut sesi", err)
	}
	if err := apply(ctx, write, 2, "002_guards.sql"); err != nil {
		return nil, err
	}
	if _, err := write.ExecContext(ctx, "INSERT INTO SQLiteImport (ID, TableCount) VALUES (1,$1)", len(counts)); err != nil {
		return nil, safeError("catat impor", err)
	}
	if err := write.Commit(); err != nil {
		return nil, safeError("commit impor", err)
	}
	return counts, nil
}

func validateSource(ctx context.Context, tx *sql.Tx) error {
	var integrity string
	var count, version int
	err := tx.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity)
	if err != nil || integrity != "ok" {
		return fmt.Errorf("integritas SQLite gagal")
	}
	rows, err := tx.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return safeError("periksa relasi SQLite", err)
	}
	hasViolations := rows.Next()
	rows.Close()
	if hasViolations || rows.Err() != nil {
		return fmt.Errorf("validasi relasi SQLite gagal")
	}
	err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_schema WHERE type='table' AND name NOT GLOB 'sqlite_*'").Scan(&count)
	if err != nil || count != len(importTables) {
		return fmt.Errorf("jumlah tabel SQLite tidak cocok dengan manifest impor")
	}
	err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(Version),0) FROM SchemaMigrations").Scan(&version)
	if err != nil || version != 9 {
		return fmt.Errorf("impor memerlukan SQLite dengan migrasi sampai versi 009")
	}
	return nil
}

func copyTable(ctx context.Context, read, write *sql.Tx, table string) (int, error) {
	source := table
	if table == "SQLiteSchemaMigrations" {
		source = "SchemaMigrations"
	}
	sourceIdent := pgx.Identifier{source}.Sanitize()
	destIdent := pgx.Identifier{strings.ToLower(table)}.Sanitize()
	meta, err := read.QueryContext(ctx, "SELECT * FROM "+sourceIdent+" LIMIT 0")
	if err != nil {
		return 0, safeError("periksa kolom "+table, err)
	}
	types, err := meta.ColumnTypes()
	meta.Close()
	if err != nil {
		return 0, safeError("periksa tipe "+table, err)
	}
	srcCols, dstCols, verifyCols := make([]string, len(types)), make([]string, len(types)), make([]string, len(types))
	numeric := make([]bool, len(types))
	for i, col := range types {
		srcCols[i] = pgx.Identifier{col.Name()}.Sanitize()
		dstCols[i] = pgx.Identifier{strings.ToLower(col.Name())}.Sanitize()
		verifyCols[i] = dstCols[i]
		switch strings.ToUpper(col.DatabaseTypeName()) {
		case "DATE", "DATETIME":
			srcCols[i] = "CAST(" + srcCols[i] + " AS TEXT)"
		case "NUMERIC":
			numeric[i] = true
			verifyCols[i] += "::text"
		}
	}
	from, err := read.QueryContext(ctx, "SELECT "+strings.Join(srcCols, ",")+" FROM "+sourceIdent)
	if err != nil {
		return 0, safeError("baca "+table, err)
	}
	defer from.Close()
	values, pointers := make([]any, len(types)), make([]any, len(types))
	for i := range values {
		pointers[i] = &values[i]
	}
	fingerprints := make(map[[32]byte]int)
	count := 0
	prefix := "INSERT INTO " + destIdent + " (" + strings.Join(dstCols, ",") + ") VALUES "
	var args []any
	var groups []string
	flush := func() error {
		if len(groups) == 0 {
			return nil
		}
		_, err := write.ExecContext(ctx, prefix+strings.Join(groups, ","), args...)
		args, groups = args[:0], groups[:0]
		return err
	}
	for from.Next() {
		if err := from.Scan(pointers...); err != nil {
			return 0, safeError("baca baris "+table, err)
		}
		for i, value := range values {
			if !numeric[i] {
				continue
			}
			switch v := value.(type) {
			case nil:
			case int64:
				values[i] = strconv.FormatInt(v, 10)
			case float64:
				values[i] = strconv.FormatFloat(v, 'f', -1, 64)
			default:
				return 0, fmt.Errorf("tipe harga lama tidak valid untuk %s", table)
			}
		}
		digest, err := fingerprint(values)
		if err != nil {
			return 0, safeError("verifikasi baris sumber "+table, err)
		}
		fingerprints[digest]++
		params := make([]string, len(values))
		for i, value := range values {
			args = append(args, value)
			params[i] = fmt.Sprintf("$%d", len(args))
		}
		groups = append(groups, "("+strings.Join(params, ",")+")")
		count++
		if len(groups) == 1000 {
			if err := flush(); err != nil {
				return 0, safeError("salin "+table, err)
			}
		}
	}
	if err := from.Err(); err != nil {
		return 0, safeError("baca "+table, err)
	}
	if err := flush(); err != nil {
		return 0, safeError("salin "+table, err)
	}
	out, err := write.QueryContext(ctx, "SELECT "+strings.Join(verifyCols, ",")+" FROM "+destIdent)
	if err != nil {
		return 0, safeError("baca ulang "+table, err)
	}
	defer out.Close()
	remaining := count
	for out.Next() {
		if err := out.Scan(pointers...); err != nil {
			return 0, safeError("baca ulang baris "+table, err)
		}
		digest, err := fingerprint(values)
		if err != nil || fingerprints[digest] == 0 {
			return 0, fmt.Errorf("isi baris hasil impor berbeda untuk %s", table)
		}
		fingerprints[digest]--
		remaining--
	}
	out.Close()
	if out.Err() != nil || remaining != 0 {
		return 0, fmt.Errorf("hasil verifikasi jumlah baris gagal untuk %s", table)
	}
	return count, resetIdentity(ctx, read, write, table, destIdent)
}

func fingerprint(values []any) ([32]byte, error) {
	data, err := json.Marshal(values)
	return sha256.Sum256(data), err
}

func resetIdentity(ctx context.Context, read, write *sql.Tx, table, destIdent string) error {
	var column, sequence string
	err := write.QueryRowContext(ctx, `SELECT column_name, pg_get_serial_sequence('public.'||table_name,column_name)
		FROM information_schema.columns WHERE table_schema='public' AND table_name=$1 AND is_identity='YES'`,
		strings.ToLower(table)).Scan(&column, &sequence)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return safeError("baca sequence "+table, err)
	}
	var original int64
	if err := read.QueryRowContext(ctx, "SELECT COALESCE(MAX(seq),0) FROM sqlite_sequence WHERE name=?", table).Scan(&original); err != nil {
		return safeError("baca sequence SQLite "+table, err)
	}
	id := pgx.Identifier{column}.Sanitize()
	_, err = write.ExecContext(ctx, "SELECT setval($1, GREATEST($2, COALESCE(MAX("+id+"),0), 1), GREATEST($2, COALESCE(MAX("+id+"),0)) > 0) FROM "+destIdent, sequence, original)
	if err != nil {
		return safeError("atur sequence "+table, err)
	}
	return nil
}
