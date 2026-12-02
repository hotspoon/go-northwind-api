package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"northwind-api/internal/models"
	"northwind-api/internal/repositories"
)

type AuditHandler struct{ Repo *repositories.AuditRepository }

func businessPage(c *gin.Context) (repositories.PageFilter, bool) {
	from, fromOK := movementDate(c, "date_from")
	to, toOK := movementDate(c, "date_to")
	limit, limitErr := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, offsetErr := strconv.Atoi(c.DefaultQuery("offset", "0"))
	return repositories.PageFilter{From: from, To: to, Limit: limit, Offset: offset},
		fromOK && toOK && (from == "" || to == "" || from <= to) && limitErr == nil && offsetErr == nil && limit >= 1 && limit <= 100 && offset >= 0
}

func optionalBusinessID(c *gin.Context, key string) (int64, bool) {
	raw, exists := c.GetQuery(key)
	if !exists {
		return 0, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	return id, err == nil && id > 0
}

func invalidBusinessFilter(c *gin.Context) {
	c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid filter or pagination"})
}

// @Summary Riwayat audit untuk admin dan pemilik
// @Tags Audit
// @Produce json
// @Security BearerAuth
// @Param action query string false "Aksi persis"
// @Param object_type query string false "Jenis objek"
// @Param object_id query string false "ID objek"
// @Param actor_user_id query int false "ID pelaku"
// @Param date_from query string false "Tanggal awal Jakarta, inklusif"
// @Param date_to query string false "Tanggal akhir Jakarta, inklusif"
// @Param limit query int false "Ukuran halaman 1–100" default(20)
// @Param offset query int false "Offset" default(0)
// @Success 200 {array} models.AuditEntry
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/audit-logs [get]
func (h *AuditHandler) List(c *gin.Context) {
	page, ok := businessPage(c)
	actor, actorOK := optionalBusinessID(c, "actor_user_id")
	if !ok || !actorOK {
		invalidBusinessFilter(c)
		return
	}
	result, err := h.Repo.List(c.Request.Context(), repositories.AuditFilter{PageFilter: page, ActorID: actor, Action: c.Query("action"), ObjectType: c.Query("object_type"), ObjectID: c.Query("object_id")})
	if err != nil {
		userError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// @Summary Daftar pesanan MVP sesuai cakupan akun
// @Tags SalesOrders
// @Produce json
// @Security BearerAuth
// @Param q query string false "Cari nomor pesanan, referensi kirim, atau nama pelanggan"
// @Param status query string false "Status" Enums(Draft, Confirmed, Shipped, Completed, Cancelled)
// @Param sales_user_id query int false "Filter ID penanggung jawab"
// @Param customer_id query string false "Filter ID pelanggan secara persis"
// @Param date_from query string false "Tanggal pesanan awal, inklusif"
// @Param date_to query string false "Tanggal pesanan akhir, inklusif"
// @Param limit query int false "Ukuran halaman 1–100" default(20)
// @Param offset query int false "Offset" default(0)
// @Success 200 {array} models.SalesOrderListItem
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/sales-orders [get]
func (h *DraftHandler) List(c *gin.Context) {
	page, ok := businessPage(c)
	sales, salesOK := optionalBusinessID(c, "sales_user_id")
	status := c.Query("status")
	switch status {
	case "", "Draft", "Confirmed", "Shipped", "Completed", "Cancelled":
	default:
		ok = false
	}
	if !ok || !salesOK {
		invalidBusinessFilter(c)
		return
	}
	result, err := h.Repo.List(c.Request.Context(), repositories.SalesOrderListFilter{PageFilter: page, SalesID: sales, CustomerID: strings.TrimSpace(c.Query("customer_id")), Status: status, Search: strings.TrimSpace(c.Query("q"))})
	if err != nil {
		userError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func catalogFilter(c *gin.Context, products bool) (repositories.CatalogFilter, bool) {
	page, ok := businessPage(c)
	if !ok {
		invalidBusinessFilter(c)
		return repositories.CatalogFilter{}, false
	}
	active, ok := inventoryBool(c, "is_active")
	filter := repositories.CatalogFilter{PageFilter: page, Search: c.Query("q"), Active: active}
	if products && ok {
		var categoryOK bool
		filter.CategoryID, categoryOK = optionalBusinessID(c, "category_id")
		filter.LowStock, ok = inventoryBool(c, "low_stock")
		ok = ok && categoryOK
	}
	if !ok {
		c.JSON(400, models.ErrorResponse{Error: "invalid catalog filter"})
	}
	return filter, ok
}
