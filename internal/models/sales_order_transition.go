package models

type SalesOrderCancel struct {
	Reason string `json:"reason"`
}

type SalesOrderShip struct {
	ShipperID     int64  `json:"shipper_id"`
	ShippedAt     string `json:"shipped_at"`
	ShippingRefNo string `json:"shipping_ref_no,omitempty"`
}

type SalesOrderComplete struct {
	CompletedAt string `json:"completed_at"`
}

type SalesOrderStatusEvent struct {
	FromStatus  *string `json:"from_status"`
	ToStatus    string  `json:"to_status"`
	Action      string  `json:"action"`
	Reason      *string `json:"reason"`
	ActorUserID int64   `json:"actor_user_id"`
	CreatedAt   string  `json:"created_at"`
}

type SalesOrderTransitionResult struct {
	SalesOrderID int64  `json:"sales_order_id"`
	Status       string `json:"status"`
	Version      int64  `json:"version"`
}
