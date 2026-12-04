package repositories

import (
	"context"
	"database/sql"

	"northwind-api/internal/models"
)

type InventoryRepository struct{ DB *sql.DB }

func (r *InventoryRepository) List(ctx context.Context, active, low *bool, limit, offset int) ([]models.InventoryItem, error) {
	rows, err := r.DB.QueryContext(ctx, bindSQL(`
  WITH stock AS (
   SELECT p.ProductID, COALESCE(p.ProductName,'') AS name, (`+productActive+`) AS active,
    b.ProductID IS NOT NULL AS ready, b.PhysicalQty, b.ReservedQty,
    b.PhysicalQty - b.ReservedQty AS available, COALESCE(p.ReorderLevel,0) AS minimum
   FROM Products p LEFT JOIN InventoryBalances b ON b.ProductID=p.ProductID
  )
  SELECT ProductID,name,active,ready,PhysicalQty,ReservedQty,available,minimum,available<=minimum
  FROM stock WHERE (?1::boolean IS NULL OR active=?1) AND (?2::boolean IS NULL OR (available<=minimum)=?2)
  ORDER BY ProductID LIMIT ?3 OFFSET ?4`), active, low, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]models.InventoryItem, 0)
	for rows.Next() {
		var item models.InventoryItem
		if err := rows.Scan(&item.ProductID, &item.ProductName, &item.IsActive, &item.InventoryReady, &item.PhysicalQty, &item.ReservedQty, &item.AvailableQty, &item.MinStockQty, &item.IsLowStock); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
