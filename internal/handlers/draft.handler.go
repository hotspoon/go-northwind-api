package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"northwind-api/internal/access"
	"northwind-api/internal/models"
	"northwind-api/internal/repositories"
)

type DraftHandler struct{ Repo *repositories.DraftRepository }

// @Summary Buat draft pesanan MVP
// @Description Admin dan sales membuat draft dengan snapshot harga dan peringatan stok tanpa reservasi.
// @Tags SalesOrders
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param Idempotency-Key header string true "Kunci per akun dan operasi, maksimal 128 byte"
// @Param request body models.DraftInput true "Data draft"
// @Success 201 {object} models.DraftResult
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 409 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/sales-orders [post]
func (h *DraftHandler) Create(c *gin.Context) {
	key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if key == "" || len(key) > 128 {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid Idempotency-Key"})
		return
	}
	var input models.DraftInput
	if !readDraft(c, &input, &input) {
		return
	}
	body, err := h.Repo.Create(c.Request.Context(), key, input)
	if err != nil {
		draftError(c, err)
		return
	}
	c.Data(http.StatusCreated, "application/json; charset=utf-8", body)
}

func readDraft(c *gin.Context, destination any, input *models.DraftInput) bool {
	body := http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	decoder := json.NewDecoder(body)
	var payload, extra json.RawMessage
	if err := decoder.Decode(&payload); err != nil || decoder.Decode(&extra) != io.EOF {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid draft payload"})
		return false
	}
	strict := json.NewDecoder(bytes.NewReader(payload))
	strict.DisallowUnknownFields()
	if err := strict.Decode(destination); err != nil || !validDraft(input) {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid draft payload"})
		return false
	}
	if access.FromContext(c.Request.Context()).Role == "sales" && hasDraftPriceOverrides(payload) {
		draftError(c, repositories.ErrForbidden)
		return false
	}
	return true
}

// Periksa kehadiran field, termasuk null yang dibaca sebagai nil oleh decoder.
func hasDraftPriceOverrides(payload json.RawMessage) bool {
	var fields struct {
		ShippingCostRp json.RawMessage `json:"shipping_cost_rp"`
		Items          []struct {
			DiscountBps json.RawMessage `json:"discount_bps"`
		} `json:"items"`
	}
	if err := json.Unmarshal(payload, &fields); err != nil {
		return true
	}
	if len(fields.ShippingCostRp) != 0 {
		return true
	}
	for _, item := range fields.Items {
		if len(item.DiscountBps) != 0 {
			return true
		}
	}
	return false
}

func validDraft(input *models.DraftInput) bool {
	address := &input.ShippingAddress
	for _, value := range []*string{&input.CustomerID, &address.Name, &address.Address, &address.City, &address.Country} {
		*value = strings.TrimSpace(*value)
		if *value == "" {
			return false
		}
	}
	date, err := time.Parse(time.DateOnly, input.RequiredDate)
	if err != nil || date.Year() == 0 || date.Format(time.DateOnly) != input.RequiredDate {
		return false
	}
	if len(input.Items) == 0 || len(input.Items) > 100 || input.ShippingCostRp != nil && *input.ShippingCostRp < 0 {
		return false
	}
	seen := make(map[int64]bool, len(input.Items))
	for _, item := range input.Items {
		if item.ProductID <= 0 || item.Quantity <= 0 || seen[item.ProductID] || item.DiscountBps != nil && (*item.DiscountBps < 0 || *item.DiscountBps > 10000) {
			return false
		}
		seen[item.ProductID] = true
	}
	return true
}

func draftError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repositories.ErrDraftInput):
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: err.Error()})
	case errors.Is(err, repositories.ErrDraftConflict):
		c.JSON(http.StatusConflict, models.ErrorResponse{Error: err.Error()})
	default:
		userError(c, err)
	}
}

// @Summary Detail pesanan MVP
// @Description Sales hanya dapat membaca pesanan sendiri. Admin dan pemilik dapat membaca semua pesanan MVP.
// @Tags SalesOrders
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID pesanan MVP"
// @Success 200 {object} models.SalesOrderDetail
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/sales-orders/{id} [get]
func (h *DraftHandler) Get(c *gin.Context) {
	id, ok := salesOrderID(c)
	if !ok {
		return
	}
	order, err := h.Repo.Get(c.Request.Context(), id)
	if err != nil {
		draftError(c, err)
		return
	}
	c.JSON(http.StatusOK, order)
}

func salesOrderID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid sales order id"})
		return 0, false
	}
	return id, true
}

// @Summary Ubah draft pesanan MVP
// @Description Ganti isi draft menggunakan versi terakhir. Konflik versi atau status menghasilkan 409.
// @Tags SalesOrders
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID pesanan MVP"
// @Param request body models.DraftUpdate true "Isi draft lengkap dan versi terakhir"
// @Success 200 {object} models.DraftResult
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Failure 409 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/sales-orders/{id} [put]
func (h *DraftHandler) Update(c *gin.Context) {
	id, ok := salesOrderID(c)
	if !ok {
		return
	}
	var input models.DraftUpdate
	if !readDraft(c, &input, &input.DraftInput) {
		return
	}
	if input.Version <= 0 {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "positive version is required"})
		return
	}
	result, err := h.Repo.Update(c.Request.Context(), id, input)
	if err != nil {
		draftError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
