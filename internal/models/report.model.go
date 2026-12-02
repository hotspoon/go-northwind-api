package models

type TopCustomer struct {
	CustomerID    string `json:"customer_id"`
	CompanyName   string `json:"company_name"`
	TotalPurchase int64  `json:"total_purchase"`
}

type TopProduct struct {
	ProductID   int    `json:"product_id"`
	ProductName string `json:"product_name"`
	NetSalesRp  int64  `json:"net_sales_rp"`
	TotalSold   int64  `json:"total_sold"`
}

type SalesByCategory struct {
	CategoryID   int    `json:"category_id"`
	CategoryName string `json:"category_name"`
	TotalSales   int64  `json:"total_sales"`
}

type SalesByEmployee struct {
	EmployeeID   int    `json:"employee_id"`
	EmployeeName string `json:"employee_name"`
	TotalSales   int64  `json:"total_sales"`
}

type MonthlySales struct {
	YearMonth  string `json:"year_month"` // e.g. 1997-01
	TotalSales int64  `json:"total_sales"`
	Orders     int64  `json:"orders"`
}

type TopSupplier struct {
	SupplierID  int64  `json:"supplier_id"`
	CompanyName string `json:"company_name"`
	TotalSales  int64  `json:"total_sales"`
	TotalQty    int64  `json:"total_qty"`
}

type CustomerGrowth struct {
	YearMonth        string `json:"year_month"`
	NewCustomers     int64  `json:"new_customers"`     // first completion in that month
	CumulativeUnique int64  `json:"cumulative_unique"` // running total
}

type OrderStatusSummary struct {
	Status string `json:"status"` // Status pesanan MVP
	Count  int64  `json:"count"`
}

type AverageOrderValue struct {
	Average int64 `json:"average_rp"`
}

type CompletedSalesSummary struct {
	TotalShippingRp   int64   `json:"total_shipping_rp"`
	TotalOrderValueRp int64   `json:"total_order_value_rp"`
	TotalRevenueRp    int64   `json:"total_revenue_rp"`
	TotalOrders       int64   `json:"total_orders"`
	TotalCustomers    int64   `json:"total_customers"`
	FirstCompletedAt  *string `json:"first_completed_at"`
	LastCompletedAt   *string `json:"last_completed_at"`
}

type BusinessDashboard struct {
	CompletedSales CompletedSalesSummary `json:"completed_sales"`
	ActiveOrders   []OrderStatusSummary  `json:"active_orders"`
	LowStock       []InventoryItem       `json:"low_stock"`
}
