package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"northwind-api/internal/models"
	"northwind-api/internal/repositories"
)

type AdjustmentHandler struct {
	Repo *repositories.AdjustmentRepository
}

// @Summary Daftar penyesuaian stok untuk admin dan pemilik
// @Tags StockAdjustments
// @Produce json
// @Security BearerAuth
// @Param limit query int false "Jumlah hasil 1 sampai 100" default(20)
// @Param offset query int false "Jumlah hasil yang dilewati" default(0)
// @Success 200 {array} models.AdjustmentSummary
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/stock-adjustments [get]
func (h *AdjustmentHandler) List(c *gin.Context) {
	limit, limitErr := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, offsetErr := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if limitErr != nil || offsetErr != nil || limit < 1 || limit > 100 || offset < 0 {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid pagination"})
		return
	}
	result, err := h.Repo.List(c.Request.Context(), limit, offset)
	if err != nil {
		userError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// @Summary Catat penyesuaian stok (khusus admin)
// @Description Mengubah stok fisik sesuai delta tanpa mengubah reservasi. Replay dalam akun yang sama mengembalikan respons 201 yang tersimpan.
// @Tags StockAdjustments
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param Idempotency-Key header string true "Kunci per akun dan operasi, maksimal 128 byte"
// @Param request body models.AdjustmentRequest true "Data penyesuaian. Tanggal YYYY-MM-DD"
// @Success 201 {object} models.AdjustmentResult
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 409 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/stock-adjustments [post]
func (h *AdjustmentHandler) Create(c *gin.Context) {
	key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if key == "" || len(key) > 128 {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid Idempotency-Key"})
		return
	}
	var input models.AdjustmentRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid adjustment payload"})
		return
	}
	input.Reference = strings.TrimSpace(input.Reference)
	input.Reason = strings.TrimSpace(input.Reason)
	if input.Reason == "" || (input.SourceReceiptID != nil && *input.SourceReceiptID <= 0) {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid reason or source receipt"})
		return
	}
	date, err := time.Parse(time.DateOnly, input.Date)
	if input.Reference == "" || len(input.Reference) > 128 || err != nil || date.Format(time.DateOnly) != input.Date || date.Year() == 0 {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid adjustment reference or date"})
		return
	}
	seen := make(map[int64]bool, len(input.Items))
	for _, item := range input.Items {
		if seen[item.ProductID] {
			c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "duplicate product"})
			return
		}
		seen[item.ProductID] = true
	}
	body, err := h.Repo.Create(c.Request.Context(), key, input)
	switch {
	case err == nil:
		c.Data(http.StatusCreated, "application/json; charset=utf-8", body)
	case errors.Is(err, repositories.ErrAdjustmentConflict), errors.Is(err, repositories.ErrAdjustmentStock):
		c.JSON(http.StatusConflict, models.ErrorResponse{Error: err.Error()})
	case errors.Is(err, repositories.ErrAdjustmentRelation):
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: err.Error()})
	default:
		userError(c, err)
	}
}
