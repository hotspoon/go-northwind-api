package handlers

import (
	"github.com/gin-gonic/gin"
	"net/http"
	"northwind-api/internal/models"
	"northwind-api/internal/repositories"
	"time"
)

type ReportHandler struct {
	Repo *repositories.ReportRepository
}

func reportPeriod(c *gin.Context) (string, string, bool) {
	from, to := c.Query("from"), c.Query("to")
	dateFrom, dateTo := c.Query("date_from"), c.Query("date_to")
	if dateFrom != "" || dateTo != "" {
		if from != "" || to != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "use date_from/date_to or from/to"})
			return "", "", false
		}
		zone := time.FixedZone("Asia/Jakarta", 7*60*60)
		if dateFrom != "" {
			start, err := time.ParseInLocation(time.DateOnly, dateFrom, zone)
			if err != nil {
				c.JSON(400, gin.H{"error": "invalid date_from"})
				return "", "", false
			}
			from = start.Format(time.RFC3339)
		}
		if dateTo != "" {
			end, err := time.ParseInLocation(time.DateOnly, dateTo, zone)
			if err != nil {
				c.JSON(400, gin.H{"error": "invalid date_to"})
				return "", "", false
			}
			to = end.AddDate(0, 0, 1).Format(time.RFC3339)
		}
	}
	var start, end time.Time
	var err error
	if from != "" {
		start, err = time.Parse(time.RFC3339, from)
		if err != nil {
			c.JSON(400, gin.H{"error": "invalid from"})
			return "", "", false
		}
	}
	if to != "" {
		end, err = time.Parse(time.RFC3339, to)
		if err != nil {
			c.JSON(400, gin.H{"error": "invalid to"})
			return "", "", false
		}
	}
	if from != "" && to != "" && !start.Before(end) {
		c.JSON(400, gin.H{"error": "invalid report period"})
		return "", "", false
	}
	return from, to, true
}

func reportResponse(c *gin.Context, result any, err error) {
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	c.JSON(http.StatusOK, result)
}

// @Summary Pelanggan teratas berdasarkan penjualan neto
// @Tags Reports
// @Produce json
// @Security BearerAuth
// @Param date_from query string false "Tanggal mulai Jakarta, inklusif (YYYY-MM-DD)"
// @Param date_to query string false "Tanggal akhir Jakarta, inklusif (YYYY-MM-DD)"
// @Param from query string false "Alternatif waktu mulai inklusif (RFC3339)"
// @Param to query string false "Alternatif waktu akhir eksklusif (RFC3339)"
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Success 200 {array} models.TopCustomer
// @Router /api/v1/reports/top-customers [get]
func (h *ReportHandler) GetTopCustomers(c *gin.Context) {
	from, to, ok := reportPeriod(c)
	if !ok {
		return
	}
	result, err := h.Repo.CompletedTopCustomers(c.Request.Context(), from, to)
	reportResponse(c, result, err)
}

// @Summary Produk terlaris berdasarkan jumlah terjual
// @Tags Reports
// @Produce json
// @Security BearerAuth
// @Param date_from query string false "Tanggal mulai Jakarta, inklusif (YYYY-MM-DD)"
// @Param date_to query string false "Tanggal akhir Jakarta, inklusif (YYYY-MM-DD)"
// @Param from query string false "Alternatif waktu mulai inklusif (RFC3339)"
// @Param to query string false "Alternatif waktu akhir eksklusif (RFC3339)"
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Success 200 {array} models.TopProduct
// @Router /api/v1/reports/top-products [get]
func (h *ReportHandler) GetTopProducts(c *gin.Context) {
	from, to, ok := reportPeriod(c)
	if !ok {
		return
	}
	result, err := h.Repo.CompletedTopProducts(c.Request.Context(), from, to)
	reportResponse(c, result, err)
}

// @Summary Penjualan neto berdasarkan kategori produk saat ini
// @Tags Reports
// @Produce json
// @Security BearerAuth
// @Param date_from query string false "Tanggal mulai Jakarta, inklusif (YYYY-MM-DD)"
// @Param date_to query string false "Tanggal akhir Jakarta, inklusif (YYYY-MM-DD)"
// @Param from query string false "Alternatif waktu mulai inklusif (RFC3339)"
// @Param to query string false "Alternatif waktu akhir eksklusif (RFC3339)"
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Success 200 {array} models.SalesByCategory
// @Router /api/v1/reports/sales-by-category [get]
func (h *ReportHandler) GetSalesByCategory(c *gin.Context) {
	from, to, ok := reportPeriod(c)
	if !ok {
		return
	}
	result, err := h.Repo.CompletedSalesByCategory(c.Request.Context(), from, to)
	reportResponse(c, result, err)
}

// @Summary Penjualan neto berdasarkan pengguna sales
// @Tags Reports
// @Produce json
// @Security BearerAuth
// @Param date_from query string false "Tanggal mulai Jakarta, inklusif (YYYY-MM-DD)"
// @Param date_to query string false "Tanggal akhir Jakarta, inklusif (YYYY-MM-DD)"
// @Param from query string false "Alternatif waktu mulai inklusif (RFC3339)"
// @Param to query string false "Alternatif waktu akhir eksklusif (RFC3339)"
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Success 200 {array} models.SalesByEmployee
// @Router /api/v1/reports/sales-by-employee [get]
func (h *ReportHandler) GetSalesByEmployee(c *gin.Context) {
	from, to, ok := reportPeriod(c)
	if !ok {
		return
	}
	result, err := h.Repo.CompletedSalesByEmployee(c.Request.Context(), from, to)
	reportResponse(c, result, err)
}

// @Summary Penjualan neto per bulan Jakarta
// @Tags Reports
// @Produce json
// @Security BearerAuth
// @Param date_from query string false "Tanggal mulai Jakarta, inklusif (YYYY-MM-DD)"
// @Param date_to query string false "Tanggal akhir Jakarta, inklusif (YYYY-MM-DD)"
// @Param from query string false "Alternatif waktu mulai inklusif (RFC3339)"
// @Param to query string false "Alternatif waktu akhir eksklusif (RFC3339)"
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Success 200 {array} models.MonthlySales
// @Router /api/v1/reports/monthly-sales [get]
func (h *ReportHandler) GetMonthlySales(c *gin.Context) {
	from, to, ok := reportPeriod(c)
	if !ok {
		return
	}
	result, err := h.Repo.CompletedMonthlySales(c.Request.Context(), from, to)
	reportResponse(c, result, err)
}

// @Summary Penjualan neto berdasarkan supplier produk saat ini
// @Tags Reports
// @Produce json
// @Security BearerAuth
// @Param date_from query string false "Tanggal mulai Jakarta, inklusif (YYYY-MM-DD)"
// @Param date_to query string false "Tanggal akhir Jakarta, inklusif (YYYY-MM-DD)"
// @Param from query string false "Alternatif waktu mulai inklusif (RFC3339)"
// @Param to query string false "Alternatif waktu akhir eksklusif (RFC3339)"
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Success 200 {array} models.TopSupplier
// @Router /api/v1/reports/top-suppliers [get]
func (h *ReportHandler) GetTopSuppliers(c *gin.Context) {
	from, to, ok := reportPeriod(c)
	if !ok {
		return
	}
	result, err := h.Repo.CompletedTopSuppliers(c.Request.Context(), from, to)
	reportResponse(c, result, err)
}

// @Summary Ringkasan Completed setelah diskon dengan ongkos kirim terpisah
// @Tags Reports
// @Produce json
// @Security BearerAuth
// @Param date_from query string false "Tanggal mulai Jakarta, inklusif (YYYY-MM-DD)"
// @Param date_to query string false "Tanggal akhir Jakarta, inklusif (YYYY-MM-DD)"
// @Param from query string false "Alternatif waktu mulai inklusif (RFC3339)"
// @Param to query string false "Alternatif waktu akhir eksklusif (RFC3339)"
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Success 200 {object} models.CompletedSalesSummary
// @Router /api/v1/reports/sales-summary [get]
func (h *ReportHandler) GetSalesSummary(c *gin.Context) {
	from, to, ok := reportPeriod(c)
	if !ok {
		return
	}
	result, err := h.Repo.GetCompletedSalesSummary(c.Request.Context(), from, to)
	reportResponse(c, result, err)
}

// @Summary Jumlah pelanggan baru berdasarkan penyelesaian pertama
// @Tags Reports
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Success 200 {array} models.CustomerGrowth
// @Router /api/v1/reports/customer-growth [get]
func (h *ReportHandler) GetCustomerGrowth(c *gin.Context) {

	result, err := h.Repo.CompletedCustomerGrowth(c.Request.Context())
	reportResponse(c, result, err)
}

// @Summary Jumlah pesanan MVP per status
// @Tags Reports
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Success 200 {array} models.OrderStatusSummary
// @Router /api/v1/reports/order-status-summary [get]
func (h *ReportHandler) GetOrderStatusSummary(c *gin.Context) {

	result, err := h.Repo.BusinessOrderStatus(c.Request.Context())
	reportResponse(c, result, err)
}

// @Summary Rata-rata nilai item neto per pesanan Completed dalam rupiah bulat
// @Tags Reports
// @Produce json
// @Security BearerAuth
// @Param date_from query string false "Tanggal mulai Jakarta, inklusif (YYYY-MM-DD)"
// @Param date_to query string false "Tanggal akhir Jakarta, inklusif (YYYY-MM-DD)"
// @Param from query string false "Alternatif waktu mulai inklusif (RFC3339)"
// @Param to query string false "Alternatif waktu akhir eksklusif (RFC3339)"
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Success 200 {object} models.AverageOrderValue
// @Router /api/v1/reports/average-order-value [get]
func (h *ReportHandler) GetAverageOrderValue(c *gin.Context) {
	from, to, ok := reportPeriod(c)
	if !ok {
		return
	}
	result, err := h.Repo.GetCompletedSalesSummary(c.Request.Context(), from, to)
	var average models.AverageOrderValue
	if result.TotalOrders > 0 {
		average.Average = result.TotalRevenueRp / result.TotalOrders
	}
	reportResponse(c, average, err)
}

// @Summary Dashboard operasional perusahaan
// @Description Periode berlaku untuk penjualan Completed. Pesanan aktif dan stok rendah mencerminkan kondisi saat ini. Daftar stok rendah berisi maksimal 20 produk aktif pertama berdasarkan ID.
// @Tags Reports
// @Produce json
// @Security BearerAuth
// @Param date_from query string false "Tanggal mulai Jakarta inklusif"
// @Param date_to query string false "Tanggal akhir Jakarta inklusif"
// @Param from query string false "Alternatif RFC3339 inklusif"
// @Param to query string false "Alternatif RFC3339 eksklusif"
// @Success 200 {object} models.BusinessDashboard
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Router /api/v1/reports/dashboard [get]
func (h *ReportHandler) Dashboard(c *gin.Context) {
	from, to, ok := reportPeriod(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	summary, err := h.Repo.GetCompletedSalesSummary(ctx, from, to)
	if err != nil {
		reportResponse(c, nil, err)
		return
	}
	statuses, err := h.Repo.BusinessOrderStatus(ctx)
	if err != nil {
		reportResponse(c, nil, err)
		return
	}
	activeOrders := make([]models.OrderStatusSummary, 0, 3)
	for _, status := range statuses {
		switch status.Status {
		case "Draft", "Confirmed", "Shipped":
			activeOrders = append(activeOrders, status)
		}
	}
	flag := true
	inventory := repositories.InventoryRepository{DB: h.Repo.DB}
	low, err := inventory.List(ctx, &flag, &flag, 20, 0)
	reportResponse(c, models.BusinessDashboard{CompletedSales: summary, ActiveOrders: activeOrders, LowStock: low}, err)
}
