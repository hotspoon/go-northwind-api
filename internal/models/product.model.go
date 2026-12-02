package models

// Product adalah katalog MVP; field legacy tidak diperlakukan sebagai harga rupiah atau stok aktual.
type Product struct {
	ProductID      int64   `json:"product_id"`
	ProductName    string  `json:"product_name"`
	SupplierID     *int64  `json:"supplier_id"`
	CategoryID     *int64  `json:"category_id"`
	UnitName       *string `json:"unit_name"`
	UnitPriceRp    *int64  `json:"unit_price_rp"`
	MinStockQty    int64   `json:"min_stock_qty"`
	IsActive       bool    `json:"is_active"`
	CatalogReady   bool    `json:"catalog_ready"`
	InventoryReady bool    `json:"inventory_ready"`
	PhysicalQty    *int64  `json:"physical_qty"`
	ReservedQty    *int64  `json:"reserved_qty"`
	AvailableQty   *int64  `json:"available_qty"`
	IsLowStock     *bool   `json:"is_low_stock"`
}

type ProductInput struct {
	ProductName string `json:"product_name"`
	SupplierID  int64  `json:"supplier_id"`
	CategoryID  int64  `json:"category_id"`
	UnitName    string `json:"unit_name"`
	UnitPriceRp int64  `json:"unit_price_rp"`
	MinStockQty int64  `json:"min_stock_qty"`
	IsActive    *bool  `json:"is_active,omitempty"`
}

type ProductSupplier struct {
	SupplierID  int64  `json:"supplier_id"`
	CompanyName string `json:"company_name"`
}
type ProductCategory struct {
	CategoryID   int64  `json:"category_id"`
	CategoryName string `json:"category_name"`
}
