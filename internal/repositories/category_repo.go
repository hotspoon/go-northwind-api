package repositories

import (
	"context"
	"database/sql"
	"fmt"
	"northwind-api/internal/access"
	"northwind-api/internal/models"

	"github.com/rs/zerolog/log"
)

type CategoryRepository struct {
	DB *sql.DB
}

func (r *CategoryRepository) CreateCategory(ctx context.Context, c *models.Category) (int64, error) {
	return createMaster(ctx, r.DB, "Categories", "CategoryID", `
		INSERT INTO Categories (CategoryName, Description, Picture)
		VALUES (?, ?, ?)
	`, c.CategoryName, c.Description, c.Picture)
}

func (r *CategoryRepository) GetAllCategories(ctx context.Context) ([]models.Category, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT CategoryID, CategoryName, Description, IsActive
		FROM Categories
 WHERE ($1 = 0 OR IsActive=1)
	`, access.SalesScope(ctx))
	if err != nil {
		log.Error().Err(err).Msg("error fetching categories")
		return nil, fmt.Errorf("error fetching categories: %w", err)
	}
	defer rows.Close()

	var categories []models.Category
	for rows.Next() {
		var category models.Category
		if err := rows.Scan(&category.CategoryID, &category.CategoryName, &category.Description, &category.IsActive); err != nil {
			log.Error().Err(err).Msg("error scanning category row")
			return nil, fmt.Errorf("error scanning category row: %w", err)
		}
		categories = append(categories, category)
	}
	if err := rows.Err(); err != nil {
		log.Error().Err(err).Msg("error iterating over category rows")
		return nil, fmt.Errorf("error iterating over category rows: %w", err)
	}
	return categories, nil
}

func (r *CategoryRepository) GetCategoryByID(ctx context.Context, id int) (models.Category, error) {
	var category models.Category
	err := r.DB.QueryRowContext(ctx, `
		SELECT CategoryID, CategoryName, Description, IsActive
		FROM Categories
		WHERE CategoryID = $1 AND ($2=0 OR IsActive=1)
	`, id, access.SalesScope(ctx)).Scan(&category.CategoryID, &category.CategoryName, &category.Description, &category.IsActive)
	if err != nil {
		if err == sql.ErrNoRows {
			log.Warn().Int("id", id).Msg("category not found")
			return category, fmt.Errorf("category not found")
		}
		log.Error().Err(err).Int("id", id).Msg("error fetching category by ID")
		return category, fmt.Errorf("error fetching category by ID: %w", err)
	}
	return category, nil
}

func (r *CategoryRepository) UpdateCategory(ctx context.Context, c *models.Category, replacePicture bool) error {
	return updateMaster(ctx, r.DB, "Categories", "CategoryID", int64(c.CategoryID), `
		UPDATE Categories
		SET CategoryName = ?, Description = ?, Picture = CASE WHEN ? THEN ? ELSE Picture END
		WHERE CategoryID = ?
	`, c.CategoryName, c.Description, replacePicture, c.Picture, c.CategoryID)
}

func (r *CategoryRepository) DeleteCategory(ctx context.Context, id int) error {
	return r.SetActive(ctx, id, false)
}

func (r *CategoryRepository) SetActive(ctx context.Context, id int, active bool) error {
	return setMasterActive(ctx, r.DB, "Categories", "CategoryID", int64(id), active)
}
