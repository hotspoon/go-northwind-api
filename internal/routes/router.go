// internal/routes/router.go
package routes

import (
	"database/sql"

	"northwind-api/internal/handlers"
	"northwind-api/internal/repositories"
	"northwind-api/internal/utils"

	"github.com/gin-gonic/gin"
)

// Hanya expose yang dibutuhkan layer routes
type ConfigView interface {
	Env() string    // "production" | "staging" | "development"
	APIVer() string // e.g. "v1"
}

type Deps struct {
	DB        *sql.DB
	Config    ConfigView
	JWTSecret string
}

func Register(e *gin.Engine, d Deps) {
	// Build shared repos/handlers here (or inside each sub-registrar)
	customerRepo := &repositories.CustomerRepository{DB: d.DB}
	customerHandler := &handlers.CustomerHandler{Repo: customerRepo}

	employeeRepo := &repositories.EmployeeRepository{DB: d.DB}
	employeeHandler := &handlers.EmployeeHandler{Repo: employeeRepo}

	shipperRepo := &repositories.ShipperRepository{DB: d.DB}
	shipperHandler := &handlers.ShipperHandler{Repo: shipperRepo}

	productRepo := &repositories.ProductRepository{DB: d.DB}
	productHandler := &handlers.ProductHandler{Repo: productRepo}

	categoryRepo := &repositories.CategoryRepository{DB: d.DB}
	categoryHandler := &handlers.CategoryHandler{Repo: categoryRepo}

	supplierRepo := &repositories.SupplierRepository{DB: d.DB}
	supplierHandler := &handlers.SupplierHandler{Repo: supplierRepo}

	orderRepo := &repositories.OrderRepository{DB: d.DB}
	orderHandler := &handlers.OrderHandler{Repo: orderRepo}

	regionRepo := &repositories.RegionRepository{DB: d.DB}
	regionHandler := &handlers.RegionHandler{Repo: regionRepo}

	reportRepo := &repositories.ReportRepository{DB: d.DB}
	reportHandler := &handlers.ReportHandler{Repo: reportRepo}

	// Swagger (only non-prod)
	RegisterSwagger(e, d.Config)

	// Versioned API group
	api := e.Group("/api/" + d.Config.APIVer())
	authHandler := &handlers.AuthHandler{
		Users:     &repositories.UserRepository{DB: d.DB},
		JWTSecret: []byte(d.JWTSecret),
	}

	api.POST("/auth/login", authHandler.Login)
	api.POST("/auth/refresh", authHandler.Refresh)
	api.POST("/auth/logout", authHandler.Logout)
	api.GET("/auth/me", utils.AuthMiddlewareJWT(), authHandler.Me)

	// Protected toggle
	var protected *gin.RouterGroup
	if d.Config.Env() == "production" {
		protected = api.Group("", utils.AuthMiddlewareJWT())
	} else {
		protected = api.Group("")
	}

	// Feature groups
	RegisterCustomerRoutes(protected, customerHandler)
	RegisterEmployeeRoutes(protected, employeeHandler)
	RegisterShipperRoutes(protected, shipperHandler)
	RegisterProductRoutes(protected, productHandler)
	RegisterCategoryRoutes(protected, categoryHandler)
	RegisterSupplierRoutes(protected, supplierHandler)
	RegisterOrderRoutes(protected, orderHandler)
	RegisterRegionRoutes(protected, regionHandler)
	RegisterTeritoryRoutes(protected, regionHandler)
	RegisterReportRoutes(protected, reportHandler)
}
