package repositories

import (
	"context"
	"database/sql"
	"fmt"
	"northwind-api/internal/access"
	"northwind-api/internal/models"

	"github.com/rs/zerolog/log"
)

type SupplierRepository struct {
	DB *sql.DB
}

func (r *SupplierRepository) GetAllSuppliers(ctx context.Context) ([]models.Supplier, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT
			SupplierID,
			CompanyName,
			ContactName,
			ContactTitle,
			Address,
			City,
			Region,
			PostalCode,
			Country,
			Phone,
			Fax,
			HomePage, IsActive
		FROM Suppliers
 WHERE ($1 = 0 OR IsActive=1)
	`, access.SalesScope(ctx))
	if err != nil {
		log.Error().Err(err).Msg("error fetching suppliers")
		return nil, fmt.Errorf("error fetching suppliers: %w", err)
	}
	defer rows.Close()

	var suppliers []models.Supplier
	for rows.Next() {
		var supplier models.Supplier
		if err := rows.Scan(
			&supplier.SupplierID,
			&supplier.CompanyName,
			&supplier.ContactName,
			&supplier.ContactTitle,
			&supplier.Address,
			&supplier.City,
			&supplier.Region,
			&supplier.PostalCode,
			&supplier.Country,
			&supplier.Phone,
			&supplier.Fax,
			&supplier.HomePage, &supplier.IsActive,
		); err != nil {
			log.Error().Err(err).Msg("error scanning supplier")
			return nil, fmt.Errorf("error scanning supplier: %w", err)
		}
		suppliers = append(suppliers, supplier)
	}
	if err := rows.Err(); err != nil {
		log.Error().Err(err).Msg("rows error on suppliers")
		return nil, fmt.Errorf("rows error: %w", err)
	}
	return suppliers, nil
}

func (r *SupplierRepository) GetSupplierByID(ctx context.Context, id int) (models.Supplier, error) {
	var supplier models.Supplier
	err := r.DB.QueryRowContext(ctx, `
		SELECT
			SupplierID,
			CompanyName,
			ContactName,
			ContactTitle,
			Address,
			City,
			Region,
			PostalCode,
			Country,
			Phone,
			Fax,
			HomePage, IsActive
		FROM Suppliers
		WHERE SupplierID = $1 AND ($2=0 OR IsActive=1)
	`, id, access.SalesScope(ctx)).Scan(
		&supplier.SupplierID,
		&supplier.CompanyName,
		&supplier.ContactName,
		&supplier.ContactTitle,
		&supplier.Address,
		&supplier.City,
		&supplier.Region,
		&supplier.PostalCode,
		&supplier.Country,
		&supplier.Phone,
		&supplier.Fax,
		&supplier.HomePage, &supplier.IsActive,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return supplier, fmt.Errorf("supplier with ID %d not found",
				id)
		}
		log.Error().Err(err).Msg("error fetching supplier by ID")
		return supplier, fmt.Errorf("error fetching supplier by ID: %w", err)
	}
	return supplier, nil
}

func (r *SupplierRepository) GetSuppliersByProductID(ctx context.Context, productID int) ([]models.Supplier, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT
			s.SupplierID,
			s.CompanyName,
			s.ContactName,
			s.ContactTitle,
			s.Address,
			s.City,
			s.Region,
			s.PostalCode,
			s.Country,
			s.Phone,
			s.Fax,
			s.HomePage
		FROM Suppliers s
		JOIN Products p ON s.SupplierID = p.SupplierID
		WHERE p.ProductID = $1
	`, productID)
	if err != nil {
		log.Error().Err(err).Msg("error fetching suppliers by product ID")
		return nil, fmt.Errorf("error fetching suppliers by product ID: %w", err)
	}
	defer rows.Close()

	var suppliers []models.Supplier
	for rows.Next() {
		var supplier models.Supplier
		if err := rows.Scan(
			&supplier.SupplierID,
			&supplier.CompanyName,
			&supplier.ContactName,
			&supplier.ContactTitle,
			&supplier.Address,
			&supplier.City,
			&supplier.Region,
			&supplier.PostalCode,
			&supplier.Country,
			&supplier.Phone,
			&supplier.Fax,
			&supplier.HomePage,
		); err != nil {
			log.Error().Err(err).Msg("error scanning supplier by product ID")
			return nil, fmt.Errorf("error scanning supplier: %w", err)
		}
		suppliers = append(suppliers, supplier)
	}
	if err := rows.Err(); err != nil {
		log.Error().Err(err).Msg("rows error on suppliers by product ID")
		return nil, fmt.Errorf("rows error: %w", err)
	}
	return suppliers, nil
}

func (r *SupplierRepository) CreateSupplier(ctx context.Context, s *models.Supplier) error {
	id, err := createMaster(ctx, r.DB, "Suppliers", "SupplierID", `
		INSERT INTO Suppliers (
			CompanyName,
			ContactName,
			ContactTitle,
			Address,
			City,
			Region,
			PostalCode,
			Country,
			Phone,
			Fax,
			HomePage
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		s.CompanyName,
		s.ContactName,
		s.ContactTitle,
		s.Address,
		s.City,
		s.Region,
		s.PostalCode,
		s.Country,
		s.Phone,
		s.Fax,
		s.HomePage)
	if err == nil {
		s.SupplierID = id
	}
	return err
}

func (r *SupplierRepository) UpdateSupplier(ctx context.Context, s *models.Supplier) error {
	return updateMaster(ctx, r.DB, "Suppliers", "SupplierID", int64(s.SupplierID), `
		UPDATE Suppliers SET
			CompanyName = ?,
			ContactName = ?,
			ContactTitle = ?,
			Address = ?,
			City = ?,
			Region = ?,
			PostalCode = ?,
			Country = ?,
			Phone = ?,
			Fax = ?,
			HomePage = ?
		WHERE SupplierID = ?
	`,
		s.CompanyName,
		s.ContactName,
		s.ContactTitle,
		s.Address,
		s.City,
		s.Region,
		s.PostalCode,
		s.Country,
		s.Phone,
		s.Fax,
		s.HomePage,
		s.SupplierID)
}

func (r *SupplierRepository) DeleteSupplier(ctx context.Context, id int) error {
	return r.SetActive(ctx, id, false)
}

func (r *SupplierRepository) SetActive(ctx context.Context, id int, active bool) error {
	return setMasterActive(ctx, r.DB, "Suppliers", "SupplierID", int64(id), active)
}
