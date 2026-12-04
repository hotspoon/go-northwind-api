package repositories

import (
	"context"
	"database/sql"
	"encoding/json"

	"northwind-api/internal/access"
	"northwind-api/internal/models"
)

type PageFilter struct {
	From, To      string
	Limit, Offset int
}

type AuditFilter struct {
	PageFilter
	ObjectType, ObjectID, Action string
	ActorID                      int64
}

type AuditRepository struct{ DB *sql.DB }

func (r *AuditRepository) List(ctx context.Context, f AuditFilter) ([]models.AuditEntry, error) {
	rows, err := r.DB.QueryContext(ctx, `
 SELECT AuditLogID,ActorUserID,Action,ObjectType,ObjectID,CorrelationID,COALESCE(MetadataJSON,'null'),CreatedAt
 FROM AuditLogs WHERE ($1='' OR ObjectType=$1) AND ($2='' OR ObjectID=$2) AND ($3='' OR Action=$3)
 AND ($4=0 OR ActorUserID=$4)
 AND ($5='' OR to_char(CreatedAt::timestamptz AT TIME ZONE 'Asia/Jakarta','YYYY-MM-DD')>=$5)
 AND ($6='' OR to_char(CreatedAt::timestamptz AT TIME ZONE 'Asia/Jakarta','YYYY-MM-DD')<=$6)
 ORDER BY CreatedAt DESC,AuditLogID DESC LIMIT $7 OFFSET $8`, f.ObjectType, f.ObjectID, f.Action, f.ActorID, f.From, f.To, f.Limit, f.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]models.AuditEntry, 0)
	for rows.Next() {
		var item models.AuditEntry
		var metadata string
		if err := rows.Scan(&item.ID, &item.ActorUserID, &item.Action, &item.ObjectType, &item.ObjectID, &item.CorrelationID, &metadata, &item.CreatedAt); err != nil {
			return nil, err
		}
		if json.Valid([]byte(metadata)) {
			item.Metadata = json.RawMessage(metadata)
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

type SalesOrderListFilter struct {
	PageFilter
	Search, Status, CustomerID string
	SalesID                    int64
}

func (r *DraftRepository) List(ctx context.Context, f SalesOrderListFilter) ([]models.SalesOrderListItem, error) {
	scope := access.SalesScope(ctx)
	rows, err := r.DB.QueryContext(ctx, `
 SELECT SalesOrderID,OrderNumber,Status,Version,CustomerID,CustomerNameSnapshot,SalesUserID,OrderDate,RequiredDate,GrandTotalRp
 FROM SalesOrders WHERE ($1=0 OR SalesUserID=$1) AND ($2=0 OR SalesUserID=$2) AND ($3='' OR Status=$3)
 AND ($4='' OR strpos(lower(OrderNumber),lower($4))>0 OR strpos(lower(CustomerNameSnapshot),lower($4))>0
      OR strpos(lower(COALESCE(ShippingRefNo,'')),lower($4))>0)
 AND ($5='' OR OrderDate>=$5) AND ($6='' OR OrderDate<=$6)
 AND ($7='' OR CustomerID=$7)
 ORDER BY OrderDate DESC,SalesOrderID DESC LIMIT $8 OFFSET $9`, scope, f.SalesID, f.Status, f.Search, f.From, f.To, f.CustomerID, f.Limit, f.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]models.SalesOrderListItem, 0)
	for rows.Next() {
		var item models.SalesOrderListItem
		if err := rows.Scan(&item.ID, &item.OrderNumber, &item.Status, &item.Version, &item.CustomerID, &item.CustomerName, &item.SalesUserID, &item.OrderDate, &item.RequiredDate, &item.GrandTotalRp); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

type CatalogFilter struct {
	PageFilter
	Search           string
	Active, LowStock *bool
	CategoryID       int64
}
