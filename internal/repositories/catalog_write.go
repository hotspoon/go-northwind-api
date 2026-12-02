package repositories

import (
	"context"
	"database/sql"
	"strconv"

	"northwind-api/internal/access"
)

func masterWrite(ctx context.Context, db *sql.DB, table, key string, fn func(*sql.Conn) error) error {
	switch {
	case table == "Categories" && key == "CategoryID":
	case table == "Suppliers" && key == "SupplierID":
	case table == "Shippers" && key == "ShipperID":
	default:
		return ErrForbidden
	}
	return writeBusiness(ctx, db, func(conn *sql.Conn) error {
		if access.FromContext(ctx).Role != "admin" {
			return ErrForbidden
		}
		return fn(conn)
	})
}

func masterSnapshot(ctx context.Context, conn *sql.Conn, table, key string, id int64) (map[string]any, error) {
	rows, err := conn.QueryContext(ctx, "SELECT * FROM "+table+" WHERE "+key+"=?", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, sql.ErrNoRows
	}
	values := make([]any, len(columns))
	destinations := make([]any, len(columns))
	for i := range values {
		destinations[i] = &values[i]
	}
	if err := rows.Scan(destinations...); err != nil {
		return nil, err
	}
	snapshot := make(map[string]any, len(columns))
	for i, column := range columns {
		snapshot[column] = values[i]
	}
	return snapshot, nil
}

func createMaster(ctx context.Context, db *sql.DB, table, key, query string, args ...any) (int64, error) {
	var id int64
	err := masterWrite(ctx, db, table, key, func(conn *sql.Conn) error {
		result, err := conn.ExecContext(ctx, query, args...)
		if err != nil {
			return err
		}
		id, err = result.LastInsertId()
		if err != nil {
			return err
		}
		after, err := masterSnapshot(ctx, conn, table, key, id)
		if err != nil {
			return err
		}
		return businessAudit(ctx, conn, "master.created", table, strconv.FormatInt(id, 10), nil, after)
	})
	return id, err
}

func updateMaster(ctx context.Context, db *sql.DB, table, key string, id int64, query string, args ...any) error {
	return masterWrite(ctx, db, table, key, func(conn *sql.Conn) error {
		before, err := masterSnapshot(ctx, conn, table, key, id)
		if err != nil {
			return err
		}
		if _, err := conn.ExecContext(ctx, query, args...); err != nil {
			return err
		}
		after, err := masterSnapshot(ctx, conn, table, key, id)
		if err != nil {
			return err
		}
		return businessAudit(ctx, conn, "master.updated", table, strconv.FormatInt(id, 10), before, after)
	})
}

func setMasterActive(ctx context.Context, db *sql.DB, table, key string, id int64, active bool) error {
	return masterWrite(ctx, db, table, key, func(conn *sql.Conn) error {
		var previous bool
		if err := conn.QueryRowContext(ctx, "SELECT IsActive FROM "+table+" WHERE "+key+"=?", id).Scan(&previous); err != nil {
			return err
		}
		if previous == active {
			return nil
		}
		if _, err := conn.ExecContext(ctx, "UPDATE "+table+" SET IsActive=? WHERE "+key+"=?", active, id); err != nil {
			return err
		}
		action := "master.deactivated"
		if active {
			action = "master.activated"
		}
		return businessAudit(ctx, conn, action, table, strconv.FormatInt(id, 10), previous, active)
	})
}
