package models

type InventoryItem struct {
	ProductID      int64  `json:"product_id"`
	ProductName    string `json:"product_name"`
	IsActive       bool   `json:"is_active"`
	InventoryReady bool   `json:"inventory_ready"`
	PhysicalQty    *int64 `json:"physical_qty"`
	ReservedQty    *int64 `json:"reserved_qty"`
	AvailableQty   *int64 `json:"available_qty"`
	MinStockQty    int64  `json:"min_stock_qty"`
	IsLowStock     *bool  `json:"is_low_stock"`
}
