package handlers

import (
	"encoding/json"
	"net/http"
	"northwind-api/internal/models"
	"northwind-api/internal/repositories"
	"northwind-api/internal/utils"
	"strings"

	"github.com/gin-gonic/gin"
)

type CategoryHandler struct {
	Repo *repositories.CategoryRepository
}

// @Summary Get all categories
// @Description Admin/pemilik melihat semua; sales hanya katalog aktif.
// @Tags Categories
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Success 200 {array} models.Category
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/categories [get]
func (h *CategoryHandler) GetAll(c *gin.Context) {
	categories, err := h.Repo.GetAllCategories(c.Request.Context())
	if err != nil {
		userError(c, err)
		return
	}
	c.JSON(http.StatusOK, categories)
}

// @Summary Get category by ID
// @Description Sales tidak dapat membaca katalog nonaktif melalui ID langsung.
// @Tags Categories
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Param id path int true "Category ID"
// @Success 200 {object} models.Category
// @Failure 404 {object} models.ErrorResponse
// @Router /api/v1/categories/{id} [get]
func (h *CategoryHandler) GetOne(c *gin.Context) {
	id := c.Param("id")
	category, err := h.Repo.GetCategoryByID(c.Request.Context(), utils.ParseInt(id))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "not found or invalid request"})
		return
	}
	c.JSON(http.StatusOK, category)
}

// @Summary Create a new category
// @Description Khusus admin: membuat master data.
// @Tags Categories
// @Accept json
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Param category body models.Category true "Category to create"
// @Success 201 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/categories [post]
func (h *CategoryHandler) Create(c *gin.Context) {
	var category models.Category
	if err := c.ShouldBindJSON(&category); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "not found or invalid request"})
		return
	}
	if category.CategoryName == nil || strings.TrimSpace(*category.CategoryName) == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "name is required"})
		return
	}

	id, err := h.Repo.CreateCategory(c.Request.Context(), &category)
	if err != nil {
		userError(c, err)
		return
	}
	category.CategoryID = id
	c.JSON(http.StatusCreated, gin.H{"message": "Category created successfully"})
}

// @Summary Update a category
// @Description Khusus admin: mengubah master data.
// @Tags Categories
// @Accept json
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Param id path int true "Category ID"
// @Param category body models.Category true "Category to update"
// @Success 200 {object} models.SuccessResponse
// @Failure 500 {object} models.ErrorResponse
// @Description Jika picture tidak dikirim, gambar kategori dipertahankan. Kirim null untuk mengosongkan gambar.
// @Router /api/v1/categories/{id} [put]
func (h *CategoryHandler) Update(c *gin.Context) {
	id := c.Param("id")
	var input struct {
		models.Category
		Picture json.RawMessage `json:"picture"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}
	category := input.Category
	if input.Picture != nil {
		if err := json.Unmarshal(input.Picture, &category.Picture); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid picture"})
			return
		}
	}
	if category.CategoryName == nil || strings.TrimSpace(*category.CategoryName) == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "name is required"})
		return
	}

	category.CategoryID = int64(utils.ParseInt(id))
	if err := h.Repo.UpdateCategory(c.Request.Context(), &category, input.Picture != nil); err != nil {
		userError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Category updated successfully"})
}

// @Summary Deactivate a category
// @Description Khusus admin: menonaktifkan master tanpa menghapus riwayat.
// @Tags Categories
// @Produce json
// @Security BearerAuth
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Param id path int true "Category ID"
// @Success 200 {object} models.SuccessResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/categories/{id} [delete]
func (h *CategoryHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	err := h.Repo.DeleteCategory(c.Request.Context(), utils.ParseInt(id))
	if err != nil {
		userError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Category deactivated successfully"})
}

// @Summary Ubah status aktif category (khusus admin)
// @Tags Categories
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
// @Router /api/v1/categories/{id}/active [patch]
func (h *CategoryHandler) SetActive(c *gin.Context) { setCatalogStatus(c, h.Repo.SetActive) }
