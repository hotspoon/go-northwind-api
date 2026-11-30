package models

type AdjustmentItem struct {
	ProductID int64 `json:"product_id" binding:"required,gt=0"`
	DeltaQty  int64 `json:"delta_qty" binding:"required"`
}

type AdjustmentRequest struct {
	Reference       string           `json:"adjustment_ref_no" binding:"required"`
	Date            string           `json:"adjustment_date" binding:"required"`
	Reason          string           `json:"reason" binding:"required"`
	SourceReceiptID *int64           `json:"source_receipt_id"`
	Items           []AdjustmentItem `json:"items" binding:"required,min=1,max=100,dive"`
}

type AdjustmentSummary struct {
	ID              int64  `json:"stock_adjustment_id"`
	Reference       string `json:"adjustment_ref_no"`
	Date            string `json:"adjustment_date"`
	Reason          string `json:"reason"`
	SourceReceiptID *int64 `json:"source_receipt_id"`
	ActorID         int64  `json:"created_by_user_id"`
	CreatedAt       string `json:"created_at"`
}

type AdjustmentResult struct {
	AdjustmentSummary
	Items []AdjustmentItem `json:"items"`
}
