package integration_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"northwind-api/internal/postgres"
)

func openAuthTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("NORTHWIND_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("NORTHWIND_TEST_POSTGRES diperlukan untuk pengujian integrasi PostgreSQL")
	}
	target, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("URL PostgreSQL pengujian tidak valid")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	control, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("nw_test_%x", rand.Text())
	if _, err := control.ExecContext(ctx, "CREATE SCHEMA "+name); err != nil {
		control.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		defer control.Close()
		if _, err := control.Exec("DROP SCHEMA " + name + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	params := target.Query()
	params.Set("search_path", name)
	target.RawQuery = params.Encode()
	db, err := postgres.Open(ctx, target.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := postgres.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	return db
}
