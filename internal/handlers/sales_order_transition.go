package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"northwind-api/internal/models"
	"northwind-api/internal/repositories"
)

func (h *DraftHandler) runTransition(c *gin.Context, input repositories.OrderTransition) {
	id, ok := salesOrderID(c)
	if !ok {
		return
	}
	values := c.Request.Header.Values("Idempotency-Key")
	key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if len(values) != 1 || key == "" || len(key) > 128 {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid Idempotency-Key"})
		return
	}
	result, err := h.Repo.Transition(c.Request.Context(), id, key, input)
	switch {
	case err == nil:
		c.Data(http.StatusOK, "application/json; charset=utf-8", result)
	case errors.Is(err, repositories.ErrOrderTransitionInput):
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: err.Error()})
	case errors.Is(err, repositories.ErrOrderTransitionConflict):
		c.JSON(http.StatusConflict, models.ErrorResponse{Error: err.Error()})
	default:
		userError(c, err)
	}
}

func transitionBody(c *gin.Context, destination any, optional bool) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20))
	decoder.DisallowUnknownFields()
	var extra json.RawMessage
	err := decoder.Decode(destination)
	return (optional && err == io.EOF) || (err == nil && decoder.Decode(&extra) == io.EOF)
}

func invalidTransition(c *gin.Context) {
	c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid transition payload"})
}

// @Summary Konfirmasi dan reservasi pesanan (khusus admin)
// @Tags SalesOrders
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID pesanan MVP"
// @Param Idempotency-Key header string true "Kunci per akun, pesanan, dan aksi, maksimal 128 byte"
// @Success 200 {object} models.SalesOrderTransitionResult
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Failure 409 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/sales-orders/{id}/confirm [post]
func (h *DraftHandler) Confirm(c *gin.Context) {
	body := &struct{}{}
	if !transitionBody(c, &body, true) || body == nil {
		invalidTransition(c)
		return
	}
	h.runTransition(c, repositories.OrderTransition{Action: "confirm"})
}

// @Summary Batalkan pesanan dengan alasan (khusus admin)
// @Tags SalesOrders
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID pesanan MVP"
// @Param Idempotency-Key header string true "Kunci per akun, pesanan, dan aksi, maksimal 128 byte"
// @Param request body models.SalesOrderCancel true "Data aksi"
// @Success 200 {object} models.SalesOrderTransitionResult
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Failure 409 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/sales-orders/{id}/cancel [post]
func (h *DraftHandler) Cancel(c *gin.Context) {
	var body models.SalesOrderCancel
	if !transitionBody(c, &body, false) {
		invalidTransition(c)
		return
	}
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		invalidTransition(c)
		return
	}
	h.runTransition(c, repositories.OrderTransition{Action: "cancel", Reason: reason})
}

// @Summary Kirim pesanan dan keluarkan stok (khusus admin)
// @Tags SalesOrders
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID pesanan MVP"
// @Param Idempotency-Key header string true "Kunci per akun, pesanan, dan aksi, maksimal 128 byte"
// @Param request body models.SalesOrderShip true "Data aksi"
// @Success 200 {object} models.SalesOrderTransitionResult
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Failure 409 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/sales-orders/{id}/ship [post]
func (h *DraftHandler) Ship(c *gin.Context) {
	var body models.SalesOrderShip
	if !transitionBody(c, &body, false) || body.ShipperID <= 0 {
		invalidTransition(c)
		return
	}
	event, err := time.Parse(time.RFC3339Nano, body.ShippedAt)
	if err != nil {
		invalidTransition(c)
		return
	}
	h.runTransition(c, repositories.OrderTransition{Action: "ship", ShipperID: body.ShipperID, EventAt: event.UTC(), ShippingRefNo: strings.TrimSpace(body.ShippingRefNo)})
}

// @Summary Catat penerimaan pelanggan (khusus admin)
// @Tags SalesOrders
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID pesanan MVP"
// @Param Idempotency-Key header string true "Kunci per akun, pesanan, dan aksi, maksimal 128 byte"
// @Param request body models.SalesOrderComplete true "Data aksi"
// @Success 200 {object} models.SalesOrderTransitionResult
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Failure 409 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/sales-orders/{id}/complete [post]
func (h *DraftHandler) Complete(c *gin.Context) {
	var body models.SalesOrderComplete
	if !transitionBody(c, &body, false) {
		invalidTransition(c)
		return
	}
	event, err := time.Parse(time.RFC3339Nano, body.CompletedAt)
	if err != nil {
		invalidTransition(c)
		return
	}
	h.runTransition(c, repositories.OrderTransition{Action: "complete", EventAt: event.UTC()})
}
