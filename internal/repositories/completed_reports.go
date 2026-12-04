package repositories

import (
	"context"
	"database/sql"
	"northwind-api/internal/models"
)

const completedPeriod = `WITH completed AS (
 SELECT * FROM SalesOrders WHERE Status='Completed'
 AND (?1='' OR CompletedAt::timestamptz>=NULLIF(?1,'')::timestamptz)
 AND (?2='' OR CompletedAt::timestamptz<NULLIF(?2,'')::timestamptz)
) `

func readReport[T any](ctx context.Context, db *sql.DB, query string, scan func(*sql.Rows, *T) error, args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, bindSQL(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]T, 0)
	for rows.Next() {
		var entry T
		if err := scan(rows, &entry); err != nil {
			return nil, err
		}
		result = append(result, entry)
	}
	return result, rows.Err()
}
func (r *ReportRepository) CompletedTopCustomers(ctx context.Context, from, to string) ([]models.TopCustomer, error) {
	return readReport(ctx, r.DB, completedPeriod+`SELECT CustomerID,MAX(CustomerNameSnapshot),SUM(ItemsSubtotalRp-ItemsDiscountRp) FROM completed GROUP BY CustomerID ORDER BY 3 DESC,1 LIMIT 10`, func(rows *sql.Rows, item *models.TopCustomer) error {
		return rows.Scan(&item.CustomerID, &item.CompanyName, &item.TotalPurchase)
	}, from, to)
}
func (r *ReportRepository) CompletedTopProducts(ctx context.Context, from, to string) ([]models.TopProduct, error) {
	return readReport(ctx, r.DB, completedPeriod+`SELECT i.ProductID,MAX(i.ProductNameSnapshot),SUM(i.Quantity),SUM(i.LineNetRp) FROM completed o JOIN SalesOrderItems i USING(SalesOrderID) GROUP BY i.ProductID ORDER BY 3 DESC,1 LIMIT 10`, func(rows *sql.Rows, item *models.TopProduct) error {
		return rows.Scan(&item.ProductID, &item.ProductName, &item.TotalSold, &item.NetSalesRp)
	}, from, to)
}
func (r *ReportRepository) CompletedSalesByCategory(ctx context.Context, from, to string) ([]models.SalesByCategory, error) {
	return readReport(ctx, r.DB, completedPeriod+`SELECT COALESCE(p.CategoryID,0),COALESCE(c.CategoryName,'Tanpa kategori'),SUM(i.LineNetRp) FROM completed o JOIN SalesOrderItems i USING(SalesOrderID) JOIN Products p USING(ProductID) LEFT JOIN Categories c USING(CategoryID) GROUP BY p.CategoryID,c.CategoryName ORDER BY 3 DESC,1`, func(rows *sql.Rows, item *models.SalesByCategory) error {
		return rows.Scan(&item.CategoryID, &item.CategoryName, &item.TotalSales)
	}, from, to)
}
func (r *ReportRepository) CompletedSalesByEmployee(ctx context.Context, from, to string) ([]models.SalesByEmployee, error) {
	return readReport(ctx, r.DB, completedPeriod+`SELECT o.SalesUserID,u.Username,SUM(o.ItemsSubtotalRp-o.ItemsDiscountRp) FROM completed o JOIN Users u ON u.UserID=o.SalesUserID GROUP BY o.SalesUserID,u.Username ORDER BY 3 DESC,1`, func(rows *sql.Rows, item *models.SalesByEmployee) error {
		return rows.Scan(&item.EmployeeID, &item.EmployeeName, &item.TotalSales)
	}, from, to)
}
func (r *ReportRepository) CompletedMonthlySales(ctx context.Context, from, to string) ([]models.MonthlySales, error) {
	return readReport(ctx, r.DB, completedPeriod+`SELECT to_char(CompletedAt::timestamptz AT TIME ZONE 'Asia/Jakarta','YYYY-MM'),SUM(ItemsSubtotalRp-ItemsDiscountRp),COUNT(*) FROM completed GROUP BY 1 ORDER BY 1`, func(rows *sql.Rows, item *models.MonthlySales) error {
		return rows.Scan(&item.YearMonth, &item.TotalSales, &item.Orders)
	}, from, to)
}
func (r *ReportRepository) CompletedTopSuppliers(ctx context.Context, from, to string) ([]models.TopSupplier, error) {
	return readReport(ctx, r.DB, completedPeriod+`SELECT s.SupplierID,s.CompanyName,SUM(i.LineNetRp),SUM(i.Quantity) FROM completed o JOIN SalesOrderItems i USING(SalesOrderID) JOIN Products p USING(ProductID) JOIN Suppliers s USING(SupplierID) GROUP BY s.SupplierID ORDER BY 3 DESC,1 LIMIT 10`, func(rows *sql.Rows, item *models.TopSupplier) error {
		return rows.Scan(&item.SupplierID, &item.CompanyName, &item.TotalSales, &item.TotalQty)
	}, from, to)
}
func (r *ReportRepository) BusinessOrderStatus(ctx context.Context) ([]models.OrderStatusSummary, error) {
	return readReport(ctx, r.DB, `WITH statuses(status) AS (VALUES ('Draft'),('Confirmed'),('Shipped'),('Completed'),('Cancelled'))
 SELECT status,(SELECT COUNT(*) FROM SalesOrders o WHERE o.Status=statuses.status) FROM statuses`, func(rows *sql.Rows, item *models.OrderStatusSummary) error {
		return rows.Scan(&item.Status, &item.Count)
	})
}
func (r *ReportRepository) CompletedCustomerGrowth(ctx context.Context) ([]models.CustomerGrowth, error) {
	return readReport(ctx, r.DB, `WITH first_completion AS (
 SELECT to_char(MIN(CompletedAt::timestamptz) AT TIME ZONE 'Asia/Jakarta','YYYY-MM') AS month FROM SalesOrders WHERE Status='Completed' GROUP BY CustomerID
 ), monthly AS (SELECT month,COUNT(*) AS customers FROM first_completion GROUP BY month)
 SELECT month,customers,SUM(customers) OVER (ORDER BY month) FROM monthly ORDER BY month`, func(rows *sql.Rows, item *models.CustomerGrowth) error {
		return rows.Scan(&item.YearMonth, &item.NewCustomers, &item.CumulativeUnique)
	})
}
