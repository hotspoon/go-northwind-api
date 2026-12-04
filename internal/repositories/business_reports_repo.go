package repositories

import (
	"context"
	"northwind-api/internal/access"
	"northwind-api/internal/models"
)

func (r *ReportRepository) GetCompletedSalesSummary(ctx context.Context, from, to string) (models.CompletedSalesSummary, error) {
	var result models.CompletedSalesSummary
	scope := access.SalesScope(ctx)
	err := r.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(ItemsSubtotalRp-ItemsDiscountRp),0),COALESCE(SUM(ShippingCostRp),0),COALESCE(SUM(GrandTotalRp),0),COUNT(*),COUNT(DISTINCT CustomerID),MIN(CompletedAt),MAX(CompletedAt) FROM SalesOrders WHERE Status='Completed' AND ($1=0 OR SalesUserID=$2) AND ($3='' OR CompletedAt::timestamptz>=NULLIF($4,'')::timestamptz) AND ($5='' OR CompletedAt::timestamptz<NULLIF($6,'')::timestamptz)`, scope, scope, from, from, to, to).Scan(&result.TotalRevenueRp, &result.TotalShippingRp, &result.TotalOrderValueRp, &result.TotalOrders, &result.TotalCustomers, &result.FirstCompletedAt, &result.LastCompletedAt)
	return result, err
}
