package repositories

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"northwind-api/internal/access"
)

var ErrInvalidRelation = errors.New("invalid related account")

// writeBusiness mengunci writer sebelum cek izin/ownership; audit gagal membatalkan perubahan.
func writeBusiness(ctx context.Context, db *sql.DB, fn func(*sql.Conn) error) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), "ROLLBACK")
	p := access.FromContext(ctx)
	var role string
	if err = conn.QueryRowContext(ctx, `SELECT Role FROM Users WHERE UserID=? AND IsActive=1 AND DisabledAt IS NULL`, p.ID).Scan(&role); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrForbidden
		}
		return err
	}
	if role != p.Role {
		return ErrForbidden
	}
	if err = fn(conn); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, "COMMIT")
	return err
}
func businessAudit(ctx context.Context, conn *sql.Conn, action, kind, id string, before, after any) error {
	data, err := json.Marshal(map[string]any{"before": before, "after": after})
	if err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, `INSERT INTO AuditLogs(ActorUserID,Action,ObjectType,ObjectID,MetadataJSON)VALUES(?,?,?,?,?)`, access.FromContext(ctx).ID, action, kind, id, string(data))
	return err
}
func validateSales(ctx context.Context, conn *sql.Conn, id *int64) error {
	if id == nil {
		return nil
	}
	var found int
	err := conn.QueryRowContext(ctx, `SELECT 1 FROM Users WHERE UserID=? AND Role='sales' AND IsActive=1 AND DisabledAt IS NULL`, *id).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidRelation
	}
	return err
}
