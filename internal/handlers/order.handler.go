package handlers

import (
	"net/http"
	"northwind-api/internal/models"
	"northwind-api/internal/repositories"
	"northwind-api/internal/utils"
	"strconv"

	"github.com/gin-gonic/gin"
)

type OrderHandler struct {
	Repo *repositories.OrderRepository
}

// @Summary Get all orders
// @Description Admin/pemilik melihat semua pesanan legacy; sales hanya pesanan dengan sales_user_id miliknya.
// @Tags Orders
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Success 200 {array} models.Order
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/orders [get]
func (h *OrderHandler) GetAll(c *gin.Context) {
	orders, err := h.Repo.GetAllOrders(c.Request.Context())
	if err != nil {
		userError(c, err)
		return
	}
	c.JSON(http.StatusOK, orders)
}

// @Summary Get paginated orders
// @Description Daftar dan total pagination mengikuti scope sales. Maksimum page_size 100.
// @Tags Orders
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Param page query int false "Page number" default(1)
// @Param page_size query int false "Page size" default(10)
// @Success 200 {object} models.Paginated[models.Order]
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/orders/paginated [get]
func (h *OrderHandler) GetPaginated(c *gin.Context) {
	// Parse query parameters with defaults
	page := 1
	pageSize := 10

	if p := c.Query("page"); p != "" {
		if v, err := strconv.Atoi(p); err == nil && v > 0 {
			page = v
		}
	}
	if ps := c.Query("page_size"); ps != "" {
		if v, err := strconv.Atoi(ps); err == nil && v > 0 {
			pageSize = v
		}
	}

	// Fetch paginated orders
	paginatedOrders, err := h.Repo.GetOrdersPage(c.Request.Context(), page, pageSize)
	if err != nil {
		userError(c, err)
		return
	}
	c.JSON(http.StatusOK, paginatedOrders)
}

// @Summary Get order by ID
// @Description Returns a single order by ID
// @Tags Orders
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Param id path int true "Order ID"
// @Success 200 {object} models.Order
// @Failure 404 {object} models.ErrorResponse
// @Router /api/v1/orders/{id} [get]
func (h *OrderHandler) GetOne(c *gin.Context) {
	id := c.Param("id")
	order, err := h.Repo.GetOrderByID(c.Request.Context(), utils.ParseInt(id))
	if err != nil {
		userError(c, err)
		return
	}
	c.JSON(http.StatusOK, order)
}

// @Summary Create a new order
// @Description Khusus admin: membuat header legacy, bukan Draft MVP. sales_user_id diambil dari akun admin; EmployeeID bukan identitas pemilik.
// @Tags Orders
// @Accept json
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Param order body models.Order true "Order to create"
// @Success 201 {object} models.SuccessResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/orders [post]
func (h *OrderHandler) Create(c *gin.Context) {
	var order models.Order
	if err := c.ShouldBindJSON(&order); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	id, err := h.Repo.CreateOrder(c.Request.Context(), &order)
	if err != nil {
		userError(c, err)
		return
	}

	order.OrderID = id

	c.JSON(http.StatusCreated, gin.H{"message": "Order created successfully", "order_id": order.OrderID})
}

// @Summary Update an order
// @Description Khusus admin: ubah header legacy. Gunakan PATCH owner untuk perubahan penanggung jawab.
// @Tags Orders
// @Accept json
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Param id path int true "Order ID"
// @Param order body models.Order true "Order to update"
// @Success 200 {object} models.SuccessResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/orders/{id} [put]
func (h *OrderHandler) Update(c *gin.Context) {
	id := utils.ParseInt(c.Param("id"))
	var order models.Order
	if err := c.ShouldBindJSON(&order); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}
	order.OrderID = int64(id)
	if err := h.Repo.UpdateOrder(c.Request.Context(), &order); err != nil {
		userError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Order updated successfully"})
}

// @Summary Tolak penghapusan permanen pesanan
// @Description Penghapusan permanen pesanan ditolak dengan 409. Pembatalan MVP belum tersedia.
// @Tags Orders
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Param id path int true "Order ID"
// @Failure 409 {object} models.ErrorResponse
// @Router /api/v1/orders/{id} [delete]
func (h *OrderHandler) Delete(c *gin.Context) {
	c.JSON(http.StatusConflict, gin.H{"error": "permanent order deletion is disabled"})
}

// GET /orders/{id}/details → detail item yang dipesan
// @Summary Get order details by Order ID
// @Description Returns order details for a specific order by Order ID
// @Tags Orders
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Param id path int true "Order ID"
// @Success 200 {array} models.OrderDetail
// @Failure 404 {object} models.ErrorResponse
// @Router /api/v1/orders/{id}/details [get]
func (h *OrderHandler) GetOrderDetails(c *gin.Context) {
	id := c.Param("id")
	details, err := h.Repo.GetOrderDetailsByOrderID(c.Request.Context(), utils.ParseInt(id))
	if err != nil {
		userError(c, err)
		return
	}
	c.JSON(http.StatusOK, details)
}

// AssignOwner godoc
// @Summary Tetapkan penanggung jawab pesanan legacy (khusus admin)
// @Description Tidak menebak akun dari EmployeeID. Perubahan pemilik dicatat atomik dalam audit.
// @Tags Orders
// @Accept json
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Param id path int true "ID pesanan legacy"
// @Param request body handlers.OrderOwnerRequest true "Akun sales aktif"
// @Success 200 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/orders/{id}/owner [patch]
func (h *OrderHandler) AssignOwner(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(400, gin.H{"error": "invalid order id"})
		return
	}
	var req OrderOwnerRequest
	if err = c.ShouldBindJSON(&req); err != nil || req.SalesUserID <= 0 {
		c.JSON(400, gin.H{"error": "sales_user_id is required"})
		return
	}
	if err = h.Repo.AssignOwner(c.Request.Context(), id, req.SalesUserID); err != nil {
		userError(c, err)
		return
	}
	c.JSON(200, models.SuccessResponse{Message: "order owner updated"})
}

type OrderOwnerRequest struct {
	SalesUserID int64 `json:"sales_user_id" binding:"required"`
}
