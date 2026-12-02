package handlers

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"northwind-api/internal/models"
)

func setCatalogStatus(c *gin.Context, setActive func(context.Context, int, bool) error) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid id"})
		return
	}
	var request CustomerActiveRequest
	if err := c.ShouldBindJSON(&request); err != nil || request.IsActive == nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "is_active boolean is required"})
		return
	}
	if err := setActive(c.Request.Context(), id, *request.IsActive); err != nil {
		userError(c, err)
		return
	}
	c.JSON(http.StatusOK, models.SuccessResponse{Message: "status updated"})
}
