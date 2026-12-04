package repositories

import (
	"context"
	"database/sql"
	"github.com/google/uuid"
	"northwind-api/internal/access"
	"northwind-api/internal/models"
)

type CustomerRepository struct{ DB *sql.DB }

const customerColumns = `CustomerID,COALESCE(CompanyName,''),COALESCE(ContactName,''),COALESCE(ContactTitle,''),COALESCE(Address,''),COALESCE(City,''),COALESCE(Region,''),COALESCE(PostalCode,''),COALESCE(Country,''),COALESCE(Phone,''),COALESCE(Fax,''),SalesUserID,IsActive`

type customerScanner interface{ Scan(...any) error }

func scanCustomer(row customerScanner) (models.Customer, error) {
	var c models.Customer
	err := row.Scan(&c.CustomerID, &c.CompanyName, &c.ContactName, &c.ContactTitle, &c.Address, &c.City, &c.Region, &c.PostalCode, &c.Country, &c.Phone, &c.Fax, &c.SalesUserID, &c.IsActive)
	return c, err
}
func (r *CustomerRepository) GetAllCustomers(ctx context.Context, f CatalogFilter) ([]models.Customer, error) {
	rows, err := r.DB.QueryContext(ctx, bindSQL(`SELECT `+customerColumns+` FROM Customers WHERE (?1::bigint=0 OR IsActive=1) AND (?2::boolean IS NULL OR (IsActive=1)=?2) AND (?3='' OR strpos(lower(CustomerID),lower(?3))>0 OR strpos(lower(CompanyName),lower(?3))>0 OR strpos(lower(ContactName),lower(?3))>0) ORDER BY CustomerID LIMIT ?4 OFFSET ?5`), access.SalesScope(ctx), f.Active, f.Search, f.Limit, f.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]models.Customer, 0)
	for rows.Next() {
		c, err := scanCustomer(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	return result, rows.Err()
}
func (r *CustomerRepository) GetCustomerByID(ctx context.Context, id string) (models.Customer, error) {
	return scanCustomer(r.DB.QueryRowContext(ctx, bindSQL(`SELECT `+customerColumns+` FROM Customers WHERE CustomerID=? AND (?=0 OR IsActive=1)`), id, access.SalesScope(ctx)))
}
func (r *CustomerRepository) CreateCustomer(ctx context.Context, c *models.Customer) (string, error) {
	c.CustomerID = uuid.NewString()
	c.IsActive = true
	err := writeBusiness(ctx, r.DB, func(conn *sql.Tx) error {
		p := access.FromContext(ctx)
		if p.Role != "admin" && p.Role != "sales" {
			return ErrForbidden
		}
		if p.Role == "sales" {
			id := p.ID
			c.SalesUserID = &id
		}
		if err := validateSales(ctx, conn, c.SalesUserID); err != nil {
			return err
		}
		_, err := conn.ExecContext(ctx, `INSERT INTO Customers(CustomerID,CompanyName,ContactName,ContactTitle,Address,City,Region,PostalCode,Country,Phone,Fax,SalesUserID) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, c.CustomerID, c.CompanyName, c.ContactName, c.ContactTitle, c.Address, c.City, c.Region, c.PostalCode, c.Country, c.Phone, c.Fax, c.SalesUserID)
		if err != nil {
			return err
		}
		return businessAudit(ctx, conn, "customer.created", "customer", c.CustomerID, nil, c)
	})
	return c.CustomerID, err
}
func (r *CustomerRepository) UpdateCustomer(ctx context.Context, c *models.Customer) error {
	return writeBusiness(ctx, r.DB, func(conn *sql.Tx) error {
		before, err := scanCustomer(conn.QueryRowContext(ctx, bindSQL(`SELECT `+customerColumns+` FROM Customers WHERE CustomerID=?`), c.CustomerID))
		if err != nil {
			return err
		}
		p := access.FromContext(ctx)
		if p.Role != "admin" && (p.Role != "sales" || before.SalesUserID == nil || *before.SalesUserID != p.ID || !before.IsActive) {
			return ErrForbidden
		}
		if p.Role == "sales" && c.SalesUserID != nil && (before.SalesUserID == nil || *c.SalesUserID != *before.SalesUserID) {
			return ErrForbidden
		}
		if c.SalesUserID == nil {
			c.SalesUserID = before.SalesUserID
		}
		if err = validateSales(ctx, conn, c.SalesUserID); err != nil {
			return err
		}
		c.IsActive = before.IsActive
		_, err = conn.ExecContext(ctx, `UPDATE Customers SET CompanyName=$1,ContactName=$2,ContactTitle=$3,Address=$4,City=$5,Region=$6,PostalCode=$7,Country=$8,Phone=$9,Fax=$10,SalesUserID=$11 WHERE CustomerID=$12`, c.CompanyName, c.ContactName, c.ContactTitle, c.Address, c.City, c.Region, c.PostalCode, c.Country, c.Phone, c.Fax, c.SalesUserID, c.CustomerID)
		if err != nil {
			return err
		}
		return businessAudit(ctx, conn, "customer.updated", "customer", c.CustomerID, before, c)
	})
}
func (r *CustomerRepository) DeleteCustomer(ctx context.Context, id string) error {
	return r.SetActive(ctx, id, false)
}

func (r *CustomerRepository) SetActive(ctx context.Context, id string, active bool) error {
	return writeBusiness(ctx, r.DB, func(conn *sql.Tx) error {
		if access.FromContext(ctx).Role != "admin" {
			return ErrForbidden
		}
		before, err := scanCustomer(conn.QueryRowContext(ctx, bindSQL(`SELECT `+customerColumns+` FROM Customers WHERE CustomerID=?`), id))
		if err != nil {
			return err
		}
		if before.IsActive == active {
			return nil
		}
		if _, err = conn.ExecContext(ctx, `UPDATE Customers SET IsActive=$1 WHERE CustomerID=$2`, flagValue(active), id); err != nil {
			return err
		}
		after := before
		after.IsActive = active
		action := "customer.deactivated"
		if active {
			action = "customer.activated"
		}
		return businessAudit(ctx, conn, action, "customer", id, before, after)
	})
}
