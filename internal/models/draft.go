package models

type DraftAddress struct {
	Name       string  `json:"name"`
	Address    string  `json:"address"`
	City       string  `json:"city"`
	Country    string  `json:"country"`
	Region     *string `json:"region"`
	PostalCode *string `json:"postal_code"`
}

type DraftItemInput struct {
	ProductID   int64  `json:"product_id"`
	Quantity    int64  `json:"quantity"`
	DiscountBps *int64 `json:"discount_bps,omitempty"`
}

type DraftInput struct {
	CustomerID      string           `json:"customer_id"`
	RequiredDate    string           `json:"required_date"`
	ShippingAddress DraftAddress     `json:"shipping_address"`
	Items           []DraftItemInput `json:"items"`
	ShippingCostRp  *int64           `json:"shipping_cost_rp,omitempty"`
}

type DraftUpdate struct {
	DraftInput
	Version int64 `json:"version"`
}

type DraftItem struct {
	ProductID           int64   `json:"product_id"`
	ProductNameSnapshot string  `json:"product_name_snapshot"`
	UnitNameSnapshot    *string `json:"unit_name_snapshot"`
	UnitPriceRp         int64   `json:"unit_price_rp"`
	Quantity            int64   `json:"quantity"`
	DiscountBps         int64   `json:"discount_bps"`
	DiscountAmountRp    int64   `json:"discount_amount_rp"`
	LineNetRp           int64   `json:"line_net_rp"`
}

type DraftWarning struct {
	ProductID    int64  `json:"product_id"`
	Code         string `json:"code"`
	AvailableQty *int64 `json:"available_qty"`
}

type SalesOrderDetail struct {
	ConfirmedAt          *string                 `json:"confirmed_at"`
	ShippedAt            *string                 `json:"shipped_at"`
	CompletedAt          *string                 `json:"completed_at"`
	CancelledAt          *string                 `json:"cancelled_at"`
	CancelReason         *string                 `json:"cancel_reason"`
	ShipperID            *int64                  `json:"shipper_id"`
	ShippingRefNo        *string                 `json:"shipping_ref_no"`
	StatusHistory        []SalesOrderStatusEvent `json:"status_history,omitempty"`
	ID                   int64                   `json:"sales_order_id"`
	OrderNumber          string                  `json:"order_number"`
	Status               string                  `json:"status"`
	Version              int64                   `json:"version"`
	CustomerID           string                  `json:"customer_id"`
	SalesUserID          int64                   `json:"sales_user_id"`
	OrderDate            string                  `json:"order_date"`
	RequiredDate         string                  `json:"required_date"`
	CustomerNameSnapshot string                  `json:"customer_name_snapshot"`
	ShippingAddress      DraftAddress            `json:"shipping_address"`
	Items                []DraftItem             `json:"items"`
	ItemsSubtotalRp      int64                   `json:"items_subtotal_rp"`
	ItemsDiscountRp      int64                   `json:"items_discount_rp"`
	ShippingCostRp       int64                   `json:"shipping_cost_rp"`
	GrandTotalRp         int64                   `json:"grand_total_rp"`
}

type DraftResult struct {
	SalesOrderDetail
	Warnings []DraftWarning `json:"warnings"`
}
