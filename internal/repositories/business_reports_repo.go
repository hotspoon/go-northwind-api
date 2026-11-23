package repositories

import (
	"context"
	"database/sql"
	"fmt"
	"northwind-api/internal/access"
	"northwind-api/internal/models"
)

func (r *ReportRepository) GetCompletedSalesSummary(ctx context.Context, from, to string) (models.CompletedSalesSummary, error) {
	var result models.CompletedSalesSummary
	scope := access.SalesScope(ctx)
	err := r.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(ItemsSubtotalRp-ItemsDiscountRp),0),COUNT(*),COUNT(DISTINCT CustomerID),MIN(CompletedAt),MAX(CompletedAt) FROM SalesOrders WHERE Status='Completed' AND (?=0 OR SalesUserID=?) AND (?='' OR julianday(CompletedAt)>=julianday(?)) AND (?='' OR julianday(CompletedAt)<julianday(?))`, scope, scope, from, from, to, to).Scan(&result.TotalRevenueRp, &result.TotalOrders, &result.TotalCustomers, &result.FirstCompletedAt, &result.LastCompletedAt)
	return result, err
}

// deactivateMaster hanya menerima nama tabel/kolom dari pemanggil internal yang terdaftar.
func deactivateMaster(ctx context.Context, db *sql.DB, table, key string, id any) error {
	allowed := map[string]string{"Products": "ProductID", "Categories": "CategoryID", "Suppliers": "SupplierID", "Shippers": "ShipperID"}
	if allowed[table] != key {
		return ErrForbidden
	}
	column, value := "IsActive", 0
	if table == "Products" {
		column = "Discontinued"
		value = 1
	}
	return writeBusiness(ctx, db, func(conn *sql.Conn) error {
		if access.FromContext(ctx).Role != "admin" {
			return ErrForbidden
		}
		var before any
		if err := conn.QueryRowContext(ctx, `SELECT `+column+` FROM `+table+` WHERE `+key+`=?`, id).Scan(&before); err != nil {
			return err
		}
		if _, err := conn.ExecContext(ctx, `UPDATE `+table+` SET `+column+`=? WHERE `+key+`=?`, value, id); err != nil {
			return err
		}
		return businessAudit(ctx, conn, "master.deactivated", table, fmt.Sprint(id), before, value)
	})
}
