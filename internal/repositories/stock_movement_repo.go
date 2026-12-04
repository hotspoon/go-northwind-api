package repositories

import (
	"context"
	"database/sql"

	"northwind-api/internal/models"
)

type StockMovementRepository struct{ DB *sql.DB }

type StockMovementFilter struct {
	ProductID *int64
	Type      string
	DateFrom  string
	DateTo    string
	Limit     int
	Offset    int
}

func (r *StockMovementRepository) List(ctx context.Context, filter StockMovementFilter) ([]models.StockMovement, error) {
	rows, err := r.DB.QueryContext(ctx, `
 SELECT m.MutationID,m.ProductID,COALESCE(p.ProductName,''),m.MutationType,
  m.DeltaPhysicalQty,m.DeltaReservedQty,m.PhysicalAfter,m.ReservedAfter,
  m.ReferenceType,m.ReferenceID,m.Note,m.ActorUserID,m.CreatedAt
 FROM InventoryMutations m
 JOIN Products p ON p.ProductID=m.ProductID
 WHERE ($1::bigint IS NULL OR m.ProductID=$1)
   AND ($2='' OR m.MutationType=$2)
   AND ($3='' OR to_char(m.CreatedAt::timestamptz AT TIME ZONE 'Asia/Jakarta','YYYY-MM-DD')>=$3)
   AND ($4='' OR to_char(m.CreatedAt::timestamptz AT TIME ZONE 'Asia/Jakarta','YYYY-MM-DD')<=$4)
 ORDER BY m.CreatedAt DESC, m.MutationID DESC
 LIMIT $5 OFFSET $6`, filter.ProductID, filter.Type, filter.DateFrom, filter.DateTo, filter.Limit, filter.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]models.StockMovement, 0)
	for rows.Next() {
		var m models.StockMovement
		if err := rows.Scan(&m.ID, &m.ProductID, &m.ProductName, &m.Type, &m.DeltaPhysicalQty, &m.DeltaReservedQty, &m.PhysicalAfter, &m.ReservedAfter, &m.ReferenceType, &m.ReferenceID, &m.Note, &m.ActorUserID, &m.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, m)
	}
	return items, rows.Err()
}
