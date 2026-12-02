package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"northwind-api/internal/middleware"
	"northwind-api/internal/models"
	"northwind-api/internal/repositories"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"
)

type UserHandler struct{ Users *repositories.UserRepository }

type UserRequest struct {
	Username *string `json:"username"`
	Password *string `json:"password"`
	Role     *string `json:"role"`
	IsActive *bool   `json:"is_active"`
}

// List godoc
// @Summary Daftar akun internal (khusus admin)
// @Tags Users
// @Produce json
// @Security BearerAuth
// @Param limit query int false "Batas 1–100, default 50"
// @Param offset query int false "Offset, default 0"
// @Success 200 {array} repositories.UserProfile
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/users [get]
func (h *UserHandler) List(c *gin.Context) {
	limit, e1 := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, e2 := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if e1 != nil || e2 != nil || limit < 1 || limit > 100 || offset < 0 {
		c.JSON(400, models.ErrorResponse{Error: "invalid pagination"})
		return
	}
	users, err := h.Users.ListUsers(c.Request.Context(), limit, offset)
	if err != nil {
		userError(c, err)
		return
	}
	c.JSON(200, users)
}

// Create godoc
// @Summary Buat akun internal (khusus admin)
// @Description Username, password, dan role wajib. Role admin/sales/owner; password 12–72 byte; is_active default true.
// @Tags Users
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body handlers.UserRequest true "Akun baru"
// @Success 201 {object} repositories.UserProfile
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 409 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/users [post]
func (h *UserHandler) Create(c *gin.Context) { h.save(c, true) }

// Update godoc
// @Summary Ubah akun internal (khusus admin)
// @Description Ubah field yang dikirim. Penonaktifan mencabut refresh session; admin aktif terakhir tidak boleh dinonaktifkan/diturunkan rolenya.
// @Tags Users
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "ID akun"
// @Param request body handlers.UserRequest true "Perubahan akun"
// @Success 200 {object} repositories.UserProfile
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 404 {object} models.ErrorResponse
// @Failure 409 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/users/{id} [patch]
func (h *UserHandler) Update(c *gin.Context) { h.save(c, false) }

func (h *UserHandler) save(c *gin.Context, create bool) {
	var req UserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, models.ErrorResponse{Error: "invalid request"})
		return
	}
	var id int64
	if !create {
		var err error
		id, err = strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			c.JSON(400, models.ErrorResponse{Error: "invalid user id"})
			return
		}
	}
	if create && (req.Username == nil || req.Password == nil || req.Role == nil) || req.Username == nil && req.Password == nil && req.Role == nil && req.IsActive == nil {
		c.JSON(400, models.ErrorResponse{Error: "invalid request"})
		return
	}
	if req.Username != nil {
		*req.Username = strings.TrimSpace(*req.Username)
		if !utf8.ValidString(*req.Username) || utf8.RuneCountInString(*req.Username) < 3 || len(*req.Username) > 100 {
			c.JSON(400, models.ErrorResponse{Error: "invalid username"})
			return
		}
	}
	if req.Role != nil && *req.Role != "admin" && *req.Role != "sales" && *req.Role != "owner" {
		c.JSON(400, models.ErrorResponse{Error: "invalid role"})
		return
	}
	change := repositories.UserChange{Username: req.Username, Role: req.Role, Active: req.IsActive}
	if req.Password != nil {
		if len(*req.Password) < 12 || len(*req.Password) > 72 {
			c.JSON(400, models.ErrorResponse{Error: "password must be 12–72 bytes"})
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(*req.Password), bcrypt.DefaultCost)
		if err != nil {
			userError(c, err)
			return
		}
		value := string(hash)
		change.PasswordHash = &value
	}
	actor, _ := middleware.CurrentUser(c)
	user, err := h.Users.SaveUser(c.Request.Context(), actor.ID, id, change)
	if err != nil {
		userError(c, err)
		return
	}
	code := http.StatusOK
	if create {
		code = http.StatusCreated
	}
	c.JSON(code, user)
}

func userError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repositories.ErrInvalidRelation):
		c.JSON(400, models.ErrorResponse{Error: "invalid relation: account must be active sales; customer/shipper must be active"})
	case errors.Is(err, sql.ErrNoRows):
		c.JSON(404, models.ErrorResponse{Error: "not found"})
	case errors.Is(err, repositories.ErrForbidden):
		c.JSON(403, models.ErrorResponse{Error: "forbidden"})
	case errors.Is(err, repositories.ErrUserConflict):
		c.JSON(409, models.ErrorResponse{Error: "username exists or last active admin would be removed"})
	default:
		log.Error().Err(err).Msg("business operation failed")
		c.JSON(500, models.ErrorResponse{Error: "internal server error"})
	}
}
