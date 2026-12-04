// internal/routes/router.go
package routes

import (
	"database/sql"

	"northwind-api/internal/handlers"
	"northwind-api/internal/middleware"
	"northwind-api/internal/repositories"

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

	reportRepo := &repositories.ReportRepository{DB: d.DB}
	reportHandler := &handlers.ReportHandler{Repo: reportRepo}

	// Swagger (only non-prod)
	RegisterSwagger(e, d.Config)

	// Versioned API group
	api := e.Group("/api/" + d.Config.APIVer())
	authHandler := &handlers.AuthHandler{
		Users:        &repositories.UserRepository{DB: d.DB},
		JWTSecret:    []byte(d.JWTSecret),
		CookiePath:   api.BasePath() + "/auth",
		SecureCookie: d.Config.Env() != "development",
	}

	api.POST("/auth/login", middleware.SessionRequest(false), authHandler.Login)
	api.POST("/auth/refresh", middleware.SessionRequest(true), authHandler.Refresh)
	api.POST("/auth/logout", middleware.SessionRequest(true), authHandler.Logout)
	authenticated := middleware.AuthMiddlewareJWT(authHandler.Users, []byte(d.JWTSecret))
	api.GET("/auth/me", authenticated, authHandler.Me)
	protected := api.Group("", authenticated, middleware.BusinessPolicy(d.DB))
	userHandler := &handlers.UserHandler{Users: authHandler.Users}
	users := protected.Group("/users", middleware.RequireAdmin())
	users.GET("", userHandler.List)
	users.POST("", userHandler.Create)
	users.PATCH("/:id", userHandler.Update)

	// Feature groups
	RegisterCustomerRoutes(protected, customerHandler)
	RegisterEmployeeRoutes(protected, employeeHandler)
	RegisterShipperRoutes(protected, shipperHandler)
	RegisterProductRoutes(protected, productHandler)
	RegisterCategoryRoutes(protected, categoryHandler)
	RegisterSupplierRoutes(protected, supplierHandler)
	RegisterOrderRoutes(protected, orderHandler)
	RegisterReportRoutes(protected, reportHandler)
	inventoryHandler := &handlers.InventoryHandler{Repo: &repositories.InventoryRepository{DB: d.DB}}
	protected.GET("/inventory", inventoryHandler.List)
	protected.GET("/reports/inventory-status", inventoryHandler.List)
	receiptHandler := &handlers.ReceiptHandler{Repo: &repositories.ReceiptRepository{DB: d.DB}}
	protected.GET("/stock-receipts", receiptHandler.List)
	protected.POST("/stock-receipts", middleware.RequireAdmin(), receiptHandler.Create)
	adjustmentHandler := &handlers.AdjustmentHandler{Repo: &repositories.AdjustmentRepository{DB: d.DB}}
	protected.GET("/stock-adjustments", adjustmentHandler.List)
	protected.POST("/stock-adjustments", middleware.RequireAdmin(), adjustmentHandler.Create)
	movementHandler := &handlers.StockMovementHandler{Repo: &repositories.StockMovementRepository{DB: d.DB}}
	protected.GET("/stock-movements", movementHandler.List)
	draftHandler := &handlers.DraftHandler{Repo: &repositories.DraftRepository{DB: d.DB}}
	protected.GET("/sales-orders", draftHandler.List)
	auditHandler := &handlers.AuditHandler{Repo: &repositories.AuditRepository{DB: d.DB}}
	protected.GET("/audit-logs", auditHandler.List)
	protected.POST("/sales-orders", draftHandler.Create)
	protected.GET("/sales-orders/:id", draftHandler.Get)
	protected.PUT("/sales-orders/:id", draftHandler.Update)
	transitions := protected.Group("/sales-orders/:id", middleware.RequireAdmin())
	transitions.POST("/confirm", draftHandler.Confirm)
	transitions.POST("/cancel", draftHandler.Cancel)
	transitions.POST("/ship", draftHandler.Ship)
	transitions.POST("/complete", draftHandler.Complete)
}
