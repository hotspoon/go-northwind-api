package models

type Shipper struct {
	IsActive    bool   `json:"is_active"`
	ShipperID   int    `json:"shipper_id,omitempty"`
	CompanyName string `json:"company_name"`
	Phone       string `json:"phone"`
}
