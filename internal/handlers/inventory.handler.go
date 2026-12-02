package handlers

import (
	"net/http"
	"strconv"

	"northwind-api/internal/models"
	"northwind-api/internal/repositories"

	"github.com/gin-gonic/gin"
)

type InventoryHandler struct {
	Repo *repositories.InventoryRepository
}

func inventoryBool(c *gin.Context, key string) (*bool, bool) {
	values, exists := c.GetQueryArray(key)
	if !exists {
		return nil, true
	}
	if len(values) != 1 {
		return nil, false
	}
	raw := values[0]
	if raw != "true" && raw != "false" {
		return nil, false
	}
	value := raw == "true"
	return &value, true
}

// @Summary Daftar saldo persediaan untuk admin dan pemilik
// @Description Urut berdasarkan ID produk. Saldo dan indikator bernilai null jika saldo belum tersedia. Filter low_stock mengabaikan produk tanpa saldo.
// @Tags Inventory
// @Produce json
// @Security BearerAuth
// @Param is_active query boolean false "Filter status produk"
// @Param low_stock query boolean false "Filter stok tersedia kurang dari atau sama dengan batas minimum"
// @Param limit query int false "Jumlah hasil 1 sampai 100" default(50)
// @Param offset query int false "Jumlah hasil yang dilewati" default(0)
// @Success 200 {array} models.InventoryItem
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/inventory [get]
// @Router /api/v1/reports/inventory-status [get]
func (h *InventoryHandler) List(c *gin.Context) {
	active, activeOK := inventoryBool(c, "is_active")
	low, lowOK := inventoryBool(c, "low_stock")
	limit, limitErr := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, offsetErr := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if !activeOK || !lowOK || limitErr != nil || offsetErr != nil || limit < 1 || limit > 100 || offset < 0 {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid filter or pagination"})
		return
	}
	items, err := h.Repo.List(c.Request.Context(), active, low, limit, offset)
	if err != nil {
		userError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}
