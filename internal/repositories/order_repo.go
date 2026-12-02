package repositories

import (
	"context"
	"database/sql"
	"errors"
	"northwind-api/internal/access"
	"northwind-api/internal/models"
	"strconv"
)

type OrderRepository struct{ DB *sql.DB }

const orderColumns = `OrderID,CustomerID,EmployeeID,OrderDate,RequiredDate,ShippedDate,ShipVia,Freight,ShipName,ShipAddress,ShipCity,ShipRegion,ShipPostalCode,ShipCountry,SalesUserID`
const orderScope = `(?=0 OR SalesUserID=?)`

type orderScanner interface{ Scan(...any) error }

func scanOrder(row orderScanner) (models.Order, error) {
	var o models.Order
	err := row.Scan(&o.OrderID, &o.CustomerID, &o.EmployeeID, &o.OrderDate, &o.RequiredDate, &o.ShippedDate, &o.ShipVia, &o.Freight, &o.ShipName, &o.ShipAddress, &o.ShipCity, &o.ShipRegion, &o.ShipPostalCode, &o.ShipCountry, &o.SalesUserID)
	return o, err
}
func (r *OrderRepository) GetAllOrders(ctx context.Context) ([]models.Order, error) {
	scope := access.SalesScope(ctx)
	rows, err := r.DB.QueryContext(ctx, `SELECT `+orderColumns+` FROM Orders WHERE `+orderScope+` ORDER BY OrderID`, scope, scope)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]models.Order, 0)
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, o)
	}
	return items, rows.Err()
}
func (r *OrderRepository) GetOrdersPage(ctx context.Context, page, pageSize int) (*models.Paginated[models.Order], error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}
	if pageSize > 100 {
		pageSize = 100
	}
	scope := access.SalesScope(ctx)
	// Satu read transaction mempertahankan snapshot total dan baris yang sama.
	tx, err := r.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var total int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM Orders WHERE `+orderScope, scope, scope).Scan(&total); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+orderColumns+` FROM Orders WHERE `+orderScope+` ORDER BY OrderID LIMIT ? OFFSET ?`, scope, scope, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, err
	}
	items := make([]models.Order, 0)
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, o)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	pages := (total + pageSize - 1) / pageSize
	return &models.Paginated[models.Order]{Items: items, Page: page, PageSize: pageSize, TotalItems: total, TotalPages: pages, HasNext: page < pages, HasPrev: page > 1}, nil
}
func (r *OrderRepository) GetOrderByID(ctx context.Context, id int) (models.Order, error) {
	scope := access.SalesScope(ctx)
	return scanOrder(r.DB.QueryRowContext(ctx, `SELECT `+orderColumns+` FROM Orders WHERE OrderID=? AND `+orderScope, id, scope, scope))
}
func (r *OrderRepository) GetOrderDetailsByOrderID(ctx context.Context, id int) ([]models.OrderDetail, error) {
	scope := access.SalesScope(ctx)
	rows, err := r.DB.QueryContext(ctx, `SELECT d.OrderID,d.ProductID,d.UnitPrice,d.Quantity,d.Discount FROM OrderDetails d JOIN Orders o ON o.OrderID=d.OrderID WHERE o.OrderID=? AND (?=0 OR o.SalesUserID=?) ORDER BY d.ProductID`, id, scope, scope)
	if err != nil {
		return nil, err
	}
	items := make([]models.OrderDetail, 0)
	for rows.Next() {
		var d models.OrderDetail
		if err = rows.Scan(&d.OrderID, &d.ProductID, &d.UnitPrice, &d.Quantity, &d.Discount); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, d)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		if _, err = r.GetOrderByID(ctx, id); err != nil {
			return nil, err
		}
	}
	return items, nil
}
func validateOrderRelations(ctx context.Context, conn *sql.Conn, o *models.Order) error {
	if o.CustomerID != nil {
		var found int
		if err := conn.QueryRowContext(ctx, `SELECT 1 FROM Customers WHERE CustomerID=? AND IsActive=1`, *o.CustomerID).Scan(&found); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrInvalidRelation
			}
			return err
		}
	}
	for _, rel := range []struct {
		query string
		id    *int64
	}{{`SELECT 1 FROM Employees WHERE EmployeeID=?`, o.EmployeeID}, {`SELECT 1 FROM Shippers WHERE ShipperID=? AND IsActive=1`, o.ShipVia}} {
		if rel.id != nil {
			var found int
			if err := conn.QueryRowContext(ctx, rel.query, *rel.id).Scan(&found); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return ErrInvalidRelation
				}
				return err
			}
		}
	}
	return nil
}
func (r *OrderRepository) CreateOrder(ctx context.Context, o *models.Order) (int64, error) {
	err := writeBusiness(ctx, r.DB, func(conn *sql.Conn) error {
		actor := access.FromContext(ctx)
		if actor.Role != "admin" {
			return ErrForbidden
		}
		o.SalesUserID = &actor.ID
		if err := validateOrderRelations(ctx, conn, o); err != nil {
			return err
		}
		result, err := conn.ExecContext(ctx, `INSERT INTO Orders(CustomerID,EmployeeID,OrderDate,RequiredDate,ShippedDate,ShipVia,Freight,ShipName,ShipAddress,ShipCity,ShipRegion,ShipPostalCode,ShipCountry,SalesUserID)VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, o.CustomerID, o.EmployeeID, o.OrderDate, o.RequiredDate, o.ShippedDate, o.ShipVia, o.Freight, o.ShipName, o.ShipAddress, o.ShipCity, o.ShipRegion, o.ShipPostalCode, o.ShipCountry, o.SalesUserID)
		if err != nil {
			return err
		}
		o.OrderID, err = result.LastInsertId()
		if err != nil {
			return err
		}
		return businessAudit(ctx, conn, "legacy_order.created", "legacy_order", strconv.FormatInt(o.OrderID, 10), nil, o)
	})
	return o.OrderID, err
}
func (r *OrderRepository) UpdateOrder(ctx context.Context, o *models.Order) error {
	return writeBusiness(ctx, r.DB, func(conn *sql.Conn) error {
		if access.FromContext(ctx).Role != "admin" {
			return ErrForbidden
		}
		before, err := scanOrder(conn.QueryRowContext(ctx, `SELECT `+orderColumns+` FROM Orders WHERE OrderID=?`, o.OrderID))
		if err != nil {
			return err
		}
		if o.SalesUserID != nil && (before.SalesUserID == nil || *before.SalesUserID != *o.SalesUserID) {
			return ErrForbidden
		}
		o.SalesUserID = before.SalesUserID
		if err = validateOrderRelations(ctx, conn, o); err != nil {
			return err
		}
		_, err = conn.ExecContext(ctx, `UPDATE Orders SET CustomerID=?,EmployeeID=?,OrderDate=?,RequiredDate=?,ShippedDate=?,ShipVia=?,Freight=?,ShipName=?,ShipAddress=?,ShipCity=?,ShipRegion=?,ShipPostalCode=?,ShipCountry=? WHERE OrderID=?`, o.CustomerID, o.EmployeeID, o.OrderDate, o.RequiredDate, o.ShippedDate, o.ShipVia, o.Freight, o.ShipName, o.ShipAddress, o.ShipCity, o.ShipRegion, o.ShipPostalCode, o.ShipCountry, o.OrderID)
		if err != nil {
			return err
		}
		return businessAudit(ctx, conn, "legacy_order.updated", "legacy_order", strconv.FormatInt(o.OrderID, 10), before, o)
	})
}
func (r *OrderRepository) DeleteOrder(context.Context, int) error { return ErrForbidden }
func (r *OrderRepository) AssignOwner(ctx context.Context, id, salesID int64) error {
	return writeBusiness(ctx, r.DB, func(conn *sql.Conn) error {
		if access.FromContext(ctx).Role != "admin" {
			return ErrForbidden
		}
		if err := validateSales(ctx, conn, &salesID); err != nil {
			return err
		}
		var before *int64
		if err := conn.QueryRowContext(ctx, `SELECT SalesUserID FROM Orders WHERE OrderID=?`, id).Scan(&before); err != nil {
			return err
		}
		if _, err := conn.ExecContext(ctx, `UPDATE Orders SET SalesUserID=? WHERE OrderID=?`, salesID, id); err != nil {
			return err
		}
		return businessAudit(ctx, conn, "legacy_order.owner_changed", "legacy_order", strconv.FormatInt(id, 10), before, salesID)
	})
}
