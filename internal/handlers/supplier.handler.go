package handlers

import (
	"net/http"
	"northwind-api/internal/models"
	"northwind-api/internal/repositories"
	"northwind-api/internal/utils"
	"strings"

	"github.com/gin-gonic/gin"
)

type SupplierHandler struct {
	Repo *repositories.SupplierRepository
}

// @Summary Get all suppliers
// @Description Admin/pemilik melihat semua; sales hanya katalog aktif.
// @Tags Suppliers
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Success 200 {array} models.Supplier
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/suppliers [get]
func (h *SupplierHandler) GetAll(c *gin.Context) {
	suppliers, err := h.Repo.GetAllSuppliers(c.Request.Context())
	if err != nil {
		userError(c, err)
		return
	}
	c.JSON(http.StatusOK, suppliers)
}

// @Summary Get supplier by ID
// @Description Sales tidak dapat membaca katalog nonaktif melalui ID langsung.
// @Tags Suppliers
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Param id path int true "Supplier ID"
// @Success 200 {object} models.Supplier
// @Failure 404 {object} models.ErrorResponse
// @Router /api/v1/suppliers/{id} [get]
func (h *SupplierHandler) GetOne(c *gin.Context) {
	id := c.Param("id")
	supplier, err := h.Repo.GetSupplierByID(c.Request.Context(), utils.ParseInt(id))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "not found or invalid request"})
		return
	}
	c.JSON(http.StatusOK, supplier)
}

// @Summary Create a new supplier
// @Description Khusus admin: membuat master data.
// @Tags Suppliers
// @Accept json
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Param supplier body models.Supplier true "Supplier to create"
// @Success 201 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/suppliers [post]
func (h *SupplierHandler) Create(c *gin.Context) {
	var supplier models.Supplier
	if err := c.ShouldBindJSON(&supplier); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "not found or invalid request"})
		return
	}
	if strings.TrimSpace(supplier.CompanyName) == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "name is required"})
		return
	}

	if err := h.Repo.CreateSupplier(c.Request.Context(), &supplier); err != nil {
		userError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "Supplier created successfully"})
}

// @Summary Update a supplier
// @Description Khusus admin: mengubah master data.
// @Tags Suppliers
// @Accept json
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Param id path int true "Supplier ID"
// @Param supplier body models.Supplier true "Supplier to update"
// @Success 200 {object} models.SuccessResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/suppliers/{id} [put]
func (h *SupplierHandler) Update(c *gin.Context) {
	id := utils.ParseInt(c.Param("id"))
	var supplier models.Supplier
	if err := c.ShouldBindJSON(&supplier); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}
	if strings.TrimSpace(supplier.CompanyName) == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "name is required"})
		return
	}

	supplier.SupplierID = int64(id)
	if err := h.Repo.UpdateSupplier(c.Request.Context(), &supplier); err != nil {
		userError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Supplier updated successfully"})
}

// @Summary Deactivate a supplier
// @Description Khusus admin: menonaktifkan master tanpa menghapus riwayat.
// @Tags Suppliers
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Param id path int true "Supplier ID"
// @Success 200 {object} models.SuccessResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/suppliers/{id} [delete]
func (h *SupplierHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	err := h.Repo.DeleteSupplier(c.Request.Context(), utils.ParseInt(id))
	if err != nil {
		userError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Supplier deactivated successfully"})
}

// @Summary Ubah status aktif supplier (khusus admin)
// @Tags Suppliers
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID master"
// @Param request body handlers.CustomerActiveRequest true "Status tujuan"
// @Success 200 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/suppliers/{id}/active [patch]
func (h *SupplierHandler) SetActive(c *gin.Context) { setCatalogStatus(c, h.Repo.SetActive) }
