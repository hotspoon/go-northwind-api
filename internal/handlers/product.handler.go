package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"northwind-api/internal/models"
	"northwind-api/internal/repositories"
)

type ProductHandler struct {
	Repo *repositories.ProductRepository
}
type ProductWriteRequest struct {
	ProductName *string `json:"product_name" binding:"required"`
	CategoryID  *int64  `json:"category_id" binding:"required"`
	SupplierID  *int64  `json:"supplier_id" binding:"required"`
	UnitName    *string `json:"unit_name" binding:"required"`
	UnitPriceRp *int64  `json:"unit_price_rp" binding:"required"`
	MinStockQty *int64  `json:"min_stock_qty" binding:"required"`
	IsActive    *bool   `json:"is_active"`
}
type ProductActiveRequest struct {
	IsActive *bool `json:"is_active" binding:"required"`
}

func decodeProductBody(c *gin.Context, destination any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		c.JSON(400, models.ErrorResponse{Error: "invalid product payload; unknown fields, legacy price and stock fields are not accepted"})
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		c.JSON(400, models.ErrorResponse{Error: "request must contain one JSON object"})
		return false
	}
	return true
}
func productID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(400, models.ErrorResponse{Error: "invalid product id"})
		return 0, false
	}
	return id, true
}
func productInput(c *gin.Context) (models.ProductInput, bool) {
	var request ProductWriteRequest
	if !decodeProductBody(c, &request) {
		return models.ProductInput{}, false
	}
	if request.ProductName == nil || request.CategoryID == nil || request.SupplierID == nil || request.UnitName == nil || request.UnitPriceRp == nil || request.MinStockQty == nil {
		c.JSON(400, models.ErrorResponse{Error: "product_name, category_id, supplier_id, unit_name, unit_price_rp and min_stock_qty are required"})
		return models.ProductInput{}, false
	}
	return models.ProductInput{ProductName: *request.ProductName, CategoryID: *request.CategoryID, SupplierID: *request.SupplierID, UnitName: *request.UnitName, UnitPriceRp: *request.UnitPriceRp, MinStockQty: *request.MinStockQty, IsActive: request.IsActive}, true
}
func productError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repositories.ErrInvalidProduct):
		c.JSON(400, models.ErrorResponse{Error: "invalid product fields or category/supplier missing or inactive"})
	case errors.Is(err, repositories.ErrProductNotReady):
		c.JSON(409, models.ErrorResponse{Error: "complete product configuration and active category/supplier before activation"})
	default:
		userError(c, err)
	}
}

// GetAll godoc
// @Summary Daftar produk MVP
// @Description Admin/pemilik melihat semua; sales hanya aktif. Harga legacy tidak dikonversi: unit_price_rp/unit_name dapat null dan catalog_ready=false. Stok hanya baca dari InventoryBalances.
// @Tags Products
// @Produce json
// @Security BearerAuth
// @Param q query string false "Pencarian nama"
// @Param is_active query boolean false "Status aktif"
// @Param category_id query int false "Kategori"
// @Param low_stock query boolean false "Stok tersedia mencapai batas minimum"
// @Param limit query int false "Ukuran halaman" default(20)
// @Param offset query int false "Jumlah hasil dilewati" default(0)
// @Failure 400 {object} models.ErrorResponse
// @Success 200 {array} models.Product
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/products [get]
func (h *ProductHandler) GetAll(c *gin.Context) {
	filter, ok := catalogFilter(c, true)
	if !ok {
		return
	}
	result, err := h.Repo.GetAllProducts(c.Request.Context(), filter)
	if err != nil {
		productError(c, err)
		return
	}
	c.JSON(200, result)
}

// GetOne godoc
// @Summary Detail produk MVP
// @Description Sales tidak dapat membaca produk nonaktif. physical_qty/reserved_qty/available_qty null jika saldo belum diinisialisasi; tidak menebak dari stok legacy.
// @Tags Products
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID produk positif"
// @Success 200 {object} models.Product
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/products/{id} [get]
func (h *ProductHandler) GetOne(c *gin.Context) {
	id, ok := productID(c)
	if !ok {
		return
	}
	result, err := h.Repo.GetProductByID(c.Request.Context(), id)
	if err != nil {
		productError(c, err)
		return
	}
	c.JSON(200, result)
}

// Create godoc
// @Summary Buat produk (khusus admin)
// @Description Field inti wajib. Harga rupiah dan minimum stok integer nonnegatif; kategori/supplier wajib aktif. is_active default true. Field stok, unit_price, quantity_per_unit, discontinued, dan field tak dikenal ditolak. Saldo produk baru nol; create/saldo/audit atomik.
// @Tags Products
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body handlers.ProductWriteRequest true "Produk MVP; nama 1–200 karakter, satuan 1–50 karakter"
// @Success 201 {object} models.Product
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/products [post]
func (h *ProductHandler) Create(c *gin.Context) {
	input, ok := productInput(c)
	if !ok {
		return
	}
	result, err := h.Repo.CreateProduct(c.Request.Context(), input)
	if err != nil {
		productError(c, err)
		return
	}
	c.JSON(201, result)
}

// Update godoc
// @Summary Ganti profil produk (khusus admin)
// @Description PUT mewajibkan semua field inti; is_active yang tidak dikirim dipertahankan. Harga lama dan stok tidak diubah. Relasi wajib aktif. Perubahan dan audit disimpan dalam satu transaksi.
// @Tags Products
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID produk positif"
// @Param request body handlers.ProductWriteRequest true "Profil produk lengkap"
// @Success 200 {object} models.Product
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/products/{id} [put]
func (h *ProductHandler) Update(c *gin.Context) {
	id, ok := productID(c)
	if !ok {
		return
	}
	input, ok := productInput(c)
	if !ok {
		return
	}
	result, err := h.Repo.UpdateProduct(c.Request.Context(), id, input)
	if err != nil {
		productError(c, err)
		return
	}
	c.JSON(200, result)
}

// SetActive godoc
// @Summary Aktifkan/nonaktifkan produk (khusus admin)
// @Description Aktivasi memerlukan seluruh field MVP dan relasi aktif. Nonaktivasi tidak menghapus riwayat/stok. Mengirim status yang sama tidak menambah audit ulang. Payload hanya is_active boolean.
// @Tags Products
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID produk positif"
// @Param request body handlers.ProductActiveRequest true "Status tujuan"
// @Success 200 {object} models.Product
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Failure 409 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/products/{id}/active [patch]
func (h *ProductHandler) SetActive(c *gin.Context) {
	id, ok := productID(c)
	if !ok {
		return
	}
	var request ProductActiveRequest
	if !decodeProductBody(c, &request) {
		return
	}
	if request.IsActive == nil {
		c.JSON(400, models.ErrorResponse{Error: "is_active boolean is required"})
		return
	}
	result, err := h.Repo.SetActive(c.Request.Context(), id, *request.IsActive)
	if err != nil {
		productError(c, err)
		return
	}
	c.JSON(200, result)
}

// Delete godoc
// @Summary Nonaktifkan produk (alias kompatibilitas)
// @Description Khusus admin; tidak menghapus produk, stok, atau riwayat. Pengulangan tidak menambah audit jika sudah nonaktif.
// @Tags Products
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID produk positif"
// @Success 200 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/products/{id} [delete]
func (h *ProductHandler) Delete(c *gin.Context) {
	id, ok := productID(c)
	if !ok {
		return
	}
	if err := h.Repo.DeleteProduct(c.Request.Context(), id); err != nil {
		productError(c, err)
		return
	}
	c.JSON(200, models.SuccessResponse{Message: "product deactivated successfully"})
}

// GetSupplier godoc
// @Summary Supplier produk
// @Description Sales hanya dapat membaca relasi aktif dari produk aktif.
// @Tags Products
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID produk positif"
// @Success 200 {object} models.ProductSupplier
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/products/{id}/supplier [get]
func (h *ProductHandler) GetSupplier(c *gin.Context) {
	id, ok := productID(c)
	if !ok {
		return
	}
	result, err := h.Repo.GetSupplierByProductID(c.Request.Context(), id)
	if err != nil {
		productError(c, err)
		return
	}
	c.JSON(200, result)
}

// GetCategory godoc
// @Summary Kategori produk
// @Description Sales hanya dapat membaca relasi aktif dari produk aktif.
// @Tags Products
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID produk positif"
// @Success 200 {object} models.ProductCategory
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/products/{id}/category [get]
func (h *ProductHandler) GetCategory(c *gin.Context) {
	id, ok := productID(c)
	if !ok {
		return
	}
	result, err := h.Repo.GetCategoryByProductID(c.Request.Context(), id)
	if err != nil {
		productError(c, err)
		return
	}
	c.JSON(200, result)
}
