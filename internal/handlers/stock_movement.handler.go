package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"northwind-api/internal/models"
	"northwind-api/internal/repositories"
)

type StockMovementHandler struct {
	Repo *repositories.StockMovementRepository
}

// @Summary Riwayat mutasi stok untuk admin dan pemilik
// @Description Urut dari waktu terbaru lalu ID terbesar. Periode inklusif dalam tanggal bisnis Asia/Jakarta. actor_user_id dapat null untuk saldo pembukaan.
// @Tags StockMovements
// @Produce json
// @Security BearerAuth
// @Param product_id query int false "ID produk positif"
// @Param mutation_type query string false "Jenis mutasi" Enums(OPENING, RECEIPT, ADJUSTMENT_PLUS, ADJUSTMENT_MINUS, ORDER_RESERVE, ORDER_RELEASE, ORDER_SHIP)
// @Param date_from query string false "Tanggal awal YYYY-MM-DD (inklusif)"
// @Param date_to query string false "Tanggal akhir YYYY-MM-DD (inklusif)"
// @Param limit query int false "Jumlah hasil 1 sampai 100" default(20)
// @Param offset query int false "Jumlah hasil yang dilewati" default(0)
// @Success 200 {array} models.StockMovement
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/stock-movements [get]
func (h *StockMovementHandler) List(c *gin.Context) {
	filter, ok := movementFilter(c)
	if !ok {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid stock movement filter or pagination"})
		return
	}
	items, err := h.Repo.List(c.Request.Context(), filter)
	if err != nil {
		userError(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

func movementFilter(c *gin.Context) (repositories.StockMovementFilter, bool) {
	var filter repositories.StockMovementFilter
	limit, limitErr := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, offsetErr := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if limitErr != nil || offsetErr != nil || limit < 1 || limit > 100 || offset < 0 {
		return filter, false
	}
	filter.Limit, filter.Offset = limit, offset
	if raw, ok := c.GetQuery("product_id"); ok {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			return filter, false
		}
		filter.ProductID = &id
	}
	if kind, ok := c.GetQuery("mutation_type"); ok {
		switch kind {
		case "OPENING", "RECEIPT", "ADJUSTMENT_PLUS", "ADJUSTMENT_MINUS", "ORDER_RESERVE", "ORDER_RELEASE", "ORDER_SHIP":
			filter.Type = kind
		default:
			return filter, false
		}
	}
	from, fromOK := movementDate(c, "date_from")
	to, toOK := movementDate(c, "date_to")
	if !fromOK || !toOK || (from != "" && to != "" && from > to) {
		return filter, false
	}
	filter.DateFrom, filter.DateTo = from, to
	return filter, true
}

func movementDate(c *gin.Context, key string) (string, bool) {
	raw, exists := c.GetQuery(key)
	if !exists {
		return "", true
	}
	date, err := time.Parse(time.DateOnly, raw)
	return raw, err == nil && date.Year() > 0 && date.Format(time.DateOnly) == raw
}
