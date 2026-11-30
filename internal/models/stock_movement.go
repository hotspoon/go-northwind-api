package models

type StockMovement struct {
	ID               int64   `json:"mutation_id"`
	ProductID        int64   `json:"product_id"`
	ProductName      string  `json:"product_name"`
	Type             string  `json:"mutation_type"`
	DeltaPhysicalQty int64   `json:"delta_physical_qty"`
	DeltaReservedQty int64   `json:"delta_reserved_qty"`
	PhysicalAfter    int64   `json:"physical_after"`
	ReservedAfter    int64   `json:"reserved_after"`
	ReferenceType    string  `json:"reference_type"`
	ReferenceID      string  `json:"reference_id"`
	Note             *string `json:"note"`
	ActorUserID      *int64  `json:"actor_user_id"`
	CreatedAt        string  `json:"created_at"`
}
