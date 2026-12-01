package repositories

import "database/sql"

type ReportRepository struct {
	DB *sql.DB
}
