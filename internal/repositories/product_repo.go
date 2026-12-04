package repositories

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"northwind-api/internal/access"
	"northwind-api/internal/models"
)

type ProductRepository struct{ DB *sql.DB }

var (
	ErrInvalidProduct  = errors.New("invalid product fields or inactive/missing category/supplier")
	ErrProductNotReady = errors.New("product configuration incomplete")
)

const productActive = `CAST(COALESCE(p.Discontinued,'0') AS TEXT) IN ('0','false','FALSE','')`
const productSelect = `SELECT p.ProductID,COALESCE(p.ProductName,''),p.SupplierID,p.CategoryID,p.UnitName,p.UnitPriceRp,COALESCE(p.ReorderLevel,0),CASE WHEN ` + productActive + ` THEN 1 ELSE 0 END,b.PhysicalQty,b.ReservedQty,COALESCE(c.IsActive,0),COALESCE(s.IsActive,0) FROM Products p LEFT JOIN InventoryBalances b ON b.ProductID=p.ProductID LEFT JOIN Categories c ON c.CategoryID=p.CategoryID LEFT JOIN Suppliers s ON s.SupplierID=p.SupplierID`

type productScanner interface{ Scan(...any) error }

func scanProduct(row productScanner) (models.Product, error) {
	var p models.Product
	var categoryActive, supplierActive bool
	err := row.Scan(&p.ProductID, &p.ProductName, &p.SupplierID, &p.CategoryID, &p.UnitName, &p.UnitPriceRp, &p.MinStockQty, &p.IsActive, &p.PhysicalQty, &p.ReservedQty, &categoryActive, &supplierActive)
	if err != nil {
		return p, err
	}
	p.CatalogReady = strings.TrimSpace(p.ProductName) != "" && p.UnitName != nil && strings.TrimSpace(*p.UnitName) != "" && p.UnitPriceRp != nil && *p.UnitPriceRp >= 0 && p.MinStockQty >= 0 && p.CategoryID != nil && p.SupplierID != nil && categoryActive && supplierActive
	p.InventoryReady = p.PhysicalQty != nil && p.ReservedQty != nil
	if p.InventoryReady {
		available := *p.PhysicalQty - *p.ReservedQty
		p.AvailableQty = &available
		low := available <= p.MinStockQty
		p.IsLowStock = &low
	}
	return p, nil
}
func (r *ProductRepository) GetAllProducts(ctx context.Context, f CatalogFilter) ([]models.Product, error) {
	rows, err := r.DB.QueryContext(ctx, bindSQL(productSelect+` WHERE (?1::bigint=0 OR `+productActive+`) AND (?2::boolean IS NULL OR (`+productActive+`)=?2) AND (?3='' OR strpos(lower(p.ProductName),lower(?3))>0) AND (?4::bigint=0 OR p.CategoryID=?4) AND (?5::boolean IS NULL OR (b.PhysicalQty-b.ReservedQty<=COALESCE(p.ReorderLevel,0))=?5) ORDER BY p.ProductID LIMIT ?6 OFFSET ?7`), access.SalesScope(ctx), f.Active, f.Search, f.CategoryID, f.LowStock, f.Limit, f.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]models.Product, 0)
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}
func (r *ProductRepository) GetProductByID(ctx context.Context, id int64) (models.Product, error) {
	return scanProduct(r.DB.QueryRowContext(ctx, bindSQL(productSelect+` WHERE p.ProductID=? AND (?=0 OR `+productActive+`)`), id, access.SalesScope(ctx)))
}

func normalizeProduct(input models.ProductInput) (models.ProductInput, error) {
	input.ProductName = strings.TrimSpace(input.ProductName)
	input.UnitName = strings.TrimSpace(input.UnitName)
	if !utf8.ValidString(input.ProductName) || utf8.RuneCountInString(input.ProductName) < 1 || utf8.RuneCountInString(input.ProductName) > 200 || !utf8.ValidString(input.UnitName) || utf8.RuneCountInString(input.UnitName) < 1 || utf8.RuneCountInString(input.UnitName) > 50 || input.CategoryID <= 0 || input.SupplierID <= 0 || input.UnitPriceRp < 0 || input.MinStockQty < 0 {
		return input, ErrInvalidProduct
	}
	return input, nil
}
func validateProductRelations(ctx context.Context, conn *sql.Tx, categoryID, supplierID int64) error {
	var valid bool
	err := conn.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM Categories WHERE CategoryID=$1 AND IsActive=1) AND EXISTS(SELECT 1 FROM Suppliers WHERE SupplierID=$2 AND IsActive=1)`, categoryID, supplierID).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return ErrInvalidProduct
	}
	return nil
}
func (r *ProductRepository) CreateProduct(ctx context.Context, input models.ProductInput) (models.Product, error) {
	var result models.Product
	input, err := normalizeProduct(input)
	if err != nil {
		return result, err
	}
	err = writeBusiness(ctx, r.DB, func(conn *sql.Tx) error {
		if access.FromContext(ctx).Role != "admin" {
			return ErrForbidden
		}
		if err := validateProductRelations(ctx, conn, input.CategoryID, input.SupplierID); err != nil {
			return err
		}
		active := true
		if input.IsActive != nil {
			active = *input.IsActive
		}
		discontinued := "0"
		if !active {
			discontinued = "1"
		}
		// UnitPrice/QuantityPerUnit legacy tidak disalin dari nilai rupiah/satuan MVP.
		var id int64
		err := conn.QueryRowContext(ctx, `INSERT INTO Products(ProductName,SupplierID,CategoryID,UnitName,UnitPriceRp,ReorderLevel,Discontinued,UnitsInStock,UnitsOnOrder)VALUES($1,$2,$3,$4,$5,$6,$7,0,0) RETURNING ProductID`, input.ProductName, input.SupplierID, input.CategoryID, input.UnitName, input.UnitPriceRp, input.MinStockQty, discontinued).Scan(&id)
		if err != nil {
			return err
		}
		if _, err = conn.ExecContext(ctx, `INSERT INTO InventoryBalances(ProductID,PhysicalQty,ReservedQty)VALUES($1,0,0)`, id); err != nil {
			return err
		}
		result, err = scanProduct(conn.QueryRowContext(ctx, bindSQL(productSelect+` WHERE p.ProductID=?`), id))
		if err != nil {
			return err
		}
		return businessAudit(ctx, conn, "product.created", "product", strconv.FormatInt(id, 10), nil, result)
	})
	return result, err
}
func (r *ProductRepository) UpdateProduct(ctx context.Context, id int64, input models.ProductInput) (models.Product, error) {
	var result models.Product
	input, err := normalizeProduct(input)
	if err != nil {
		return result, err
	}
	err = writeBusiness(ctx, r.DB, func(conn *sql.Tx) error {
		if access.FromContext(ctx).Role != "admin" {
			return ErrForbidden
		}
		before, err := scanProduct(conn.QueryRowContext(ctx, bindSQL(productSelect+` WHERE p.ProductID=?`), id))
		if err != nil {
			return err
		}
		if err = validateProductRelations(ctx, conn, input.CategoryID, input.SupplierID); err != nil {
			return err
		}
		active := before.IsActive
		if input.IsActive != nil {
			active = *input.IsActive
		}
		discontinued := "0"
		if !active {
			discontinued = "1"
		}
		_, err = conn.ExecContext(ctx, `UPDATE Products SET ProductName=$1,SupplierID=$2,CategoryID=$3,UnitName=$4,UnitPriceRp=$5,ReorderLevel=$6,Discontinued=$7 WHERE ProductID=$8`, input.ProductName, input.SupplierID, input.CategoryID, input.UnitName, input.UnitPriceRp, input.MinStockQty, discontinued, id)
		if err != nil {
			return err
		}
		result, err = scanProduct(conn.QueryRowContext(ctx, bindSQL(productSelect+` WHERE p.ProductID=?`), id))
		if err != nil {
			return err
		}
		return businessAudit(ctx, conn, "product.updated", "product", strconv.FormatInt(id, 10), before, result)
	})
	return result, err
}
func (r *ProductRepository) SetActive(ctx context.Context, id int64, active bool) (models.Product, error) {
	var result models.Product
	err := writeBusiness(ctx, r.DB, func(conn *sql.Tx) error {
		if access.FromContext(ctx).Role != "admin" {
			return ErrForbidden
		}
		before, err := scanProduct(conn.QueryRowContext(ctx, bindSQL(productSelect+` WHERE p.ProductID=?`), id))
		if err != nil {
			return err
		}
		if active && !before.CatalogReady {
			return ErrProductNotReady
		}
		if before.IsActive == active {
			result = before
			return nil
		}
		value := "0"
		action := "product.activated"
		if !active {
			value = "1"
			action = "product.deactivated"
		}
		if _, err = conn.ExecContext(ctx, `UPDATE Products SET Discontinued=$1 WHERE ProductID=$2`, value, id); err != nil {
			return err
		}
		result, err = scanProduct(conn.QueryRowContext(ctx, bindSQL(productSelect+` WHERE p.ProductID=?`), id))
		if err != nil {
			return err
		}
		return businessAudit(ctx, conn, action, "product", strconv.FormatInt(id, 10), before, result)
	})
	return result, err
}
func (r *ProductRepository) DeleteProduct(ctx context.Context, id int64) error {
	_, err := r.SetActive(ctx, id, false)
	return err
}
func (r *ProductRepository) GetSupplierByProductID(ctx context.Context, id int64) (models.ProductSupplier, error) {
	var result models.ProductSupplier
	scope := access.SalesScope(ctx)
	err := r.DB.QueryRowContext(ctx, bindSQL(`SELECT s.SupplierID,s.CompanyName FROM Products p JOIN Suppliers s ON s.SupplierID=p.SupplierID WHERE p.ProductID=? AND (?=0 OR (`+productActive+` AND s.IsActive=1))`), id, scope).Scan(&result.SupplierID, &result.CompanyName)
	return result, err
}
func (r *ProductRepository) GetCategoryByProductID(ctx context.Context, id int64) (models.ProductCategory, error) {
	var result models.ProductCategory
	scope := access.SalesScope(ctx)
	err := r.DB.QueryRowContext(ctx, bindSQL(`SELECT c.CategoryID,c.CategoryName FROM Products p JOIN Categories c ON c.CategoryID=p.CategoryID WHERE p.ProductID=? AND (?=0 OR (`+productActive+` AND c.IsActive=1))`), id, scope).Scan(&result.CategoryID, &result.CategoryName)
	return result, err
}
