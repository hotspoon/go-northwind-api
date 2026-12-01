package models

import "encoding/json"

type AuditEntry struct {
	ID            int64           `json:"audit_log_id"`
	ActorUserID   *int64          `json:"actor_user_id"`
	Action        string          `json:"action"`
	ObjectType    string          `json:"object_type"`
	ObjectID      string          `json:"object_id"`
	CorrelationID *string         `json:"correlation_id"`
	Metadata      json.RawMessage `json:"metadata" swaggertype:"object"`
	CreatedAt     string          `json:"created_at"`
}

type SalesOrderListItem struct {
	ID           int64  `json:"sales_order_id"`
	OrderNumber  string `json:"order_number"`
	Status       string `json:"status"`
	Version      int64  `json:"version"`
	CustomerID   string `json:"customer_id"`
	CustomerName string `json:"customer_name_snapshot"`
	SalesUserID  int64  `json:"sales_user_id"`
	OrderDate    string `json:"order_date"`
	RequiredDate string `json:"required_date"`
	GrandTotalRp int64  `json:"grand_total_rp"`
}
