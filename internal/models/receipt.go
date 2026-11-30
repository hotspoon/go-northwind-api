package models

type ReceiptItem struct {
	ProductID int64 `json:"product_id" binding:"required,gt=0"`
	Quantity  int64 `json:"quantity" binding:"required,gt=0"`
}

type ReceiptRequest struct {
	Reference  string        `json:"receipt_ref_no" binding:"required"`
	SupplierID int64         `json:"supplier_id" binding:"required,gt=0"`
	Date       string        `json:"receipt_date" binding:"required"`
	Note       string        `json:"note"`
	Items      []ReceiptItem `json:"items" binding:"required,min=1,max=100,dive"`
}

type ReceiptSummary struct {
	ID         int64  `json:"stock_receipt_id"`
	Reference  string `json:"receipt_ref_no"`
	SupplierID int64  `json:"supplier_id"`
	Date       string `json:"receipt_date"`
	Note       string `json:"note"`
	ActorID    int64  `json:"created_by_user_id"`
	CreatedAt  string `json:"created_at"`
}

type ReceiptResult struct {
	ReceiptSummary
	Items []ReceiptItem `json:"items"`
}
