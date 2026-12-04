package handlers

import (
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"northwind-api/internal/middleware"
	"northwind-api/internal/models"
	"northwind-api/internal/repositories"
	"northwind-api/internal/utils"

	"crypto/sha256"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"
)

const (
	accessTokenTTL    = 15 * time.Minute
	refreshTokenTTL   = 7 * 24 * time.Hour
	refreshCookieName = "alur_refresh"
)

type AuthHandler struct {
	Users        *repositories.UserRepository
	JWTSecret    []byte
	CookiePath   string
	SecureCookie bool
}

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type TokenResponse struct {
	AccessToken string `json:"access_token"`

	TokenType string `json:"token_type"`
	ExpiresIn int    `json:"expires_in"`
}

type MeResponse struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

// Login godoc
// @Summary Login pengguna
// @Description Login dengan username dan password. Mengembalikan access token dan mengatur cookie refresh HttpOnly.
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body handlers.LoginRequest true "Payload login"
// @Param X-Session-Request header string false "Wajib untuk browser, gunakan nilai 1"
// @Success 200 {object} handlers.TokenResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/auth/login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid request"})
		return
	}

	username := strings.TrimSpace(req.Username)
	if username == "" || len(username) > 100 ||
		len(req.Password) == 0 || len(req.Password) > 72 {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid request"})
		return
	}

	user, err := h.Users.FindForLogin(c.Request.Context(), username)
	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "invalid credentials"})
		return
	}
	if err != nil {
		log.Error().Err(err).Msg("failed to look up login account")
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "internal server error"})
		return
	}

	passwordErr := bcrypt.CompareHashAndPassword(
		[]byte(user.PasswordHash),
		[]byte(req.Password),
	)
	if passwordErr != nil || !user.Active {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "invalid credentials"})
		return
	}

	accessToken, err := h.signAccessToken(user.ID, time.Now())
	if err != nil {
		log.Error().Err(err).Msg("failed to sign access token")
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "internal server error"})
		return
	}

	refreshToken, err := utils.GenerateRefreshToken()
	if err != nil {
		log.Error().Err(err).Msg("failed to generate refresh token")
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "internal server error"})
		return
	}

	err = h.Users.CreateSession(
		c.Request.Context(),
		uuid.NewString(),
		user.ID,
		hashRefreshToken(refreshToken),
		time.Now().Add(refreshTokenTTL),
		c.Request.UserAgent(),
		c.ClientIP(),
	)
	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "invalid credentials"})
		return
	}
	if err != nil {
		log.Error().Err(err).Msg("failed to create user session")
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "internal server error"})
		return
	}

	h.setRefreshCookie(c, refreshToken, int(refreshTokenTTL.Seconds()))
	c.JSON(http.StatusOK, TokenResponse{
		AccessToken: accessToken,

		TokenType: "Bearer",
		ExpiresIn: int(accessTokenTTL.Seconds()),
	})
}

// Refresh godoc
// @Summary Perpanjang sesi
// @Description Rotasi cookie refresh HttpOnly dan kembalikan access token baru.
// @Tags Auth
// @Produce json
// @Param X-Session-Request header string true "Gunakan nilai 1"
// @Success 200 {object} handlers.TokenResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/auth/refresh [post]
func (h *AuthHandler) Refresh(c *gin.Context) {
	refreshToken, err := c.Cookie(refreshCookieName)
	if err != nil || refreshToken == "" || len(refreshToken) > 512 {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "invalid refresh token"})
		return
	}

	oldHash := hashRefreshToken(refreshToken)
	session, err := h.Users.FindSessionForRefresh(c.Request.Context(), oldHash, time.Now())
	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "invalid refresh token"})
		return
	}
	if err != nil {
		log.Error().Err(err).Msg("failed to look up refresh session")
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "internal server error"})
		return
	}
	if !session.Active {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "invalid refresh token"})
		return
	}

	accessToken, err := h.signAccessToken(session.UserID, time.Now())
	if err != nil {
		log.Error().Err(err).Msg("failed to sign refreshed access token")
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "internal server error"})
		return
	}

	newRefreshToken, err := utils.GenerateRefreshToken()
	if err != nil {
		log.Error().Err(err).Msg("failed to generate refreshed token")
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "internal server error"})
		return
	}

	err = h.Users.RotateSessionRefreshToken(
		c.Request.Context(),
		session.SessionID,
		oldHash,
		hashRefreshToken(newRefreshToken),
		time.Now().Add(refreshTokenTTL),
		c.Request.UserAgent(),
		c.ClientIP(),
	)
	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "invalid refresh token"})
		return
	}
	if err != nil {
		log.Error().Err(err).Msg("failed to rotate refresh session")
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "internal server error"})
		return
	}

	h.setRefreshCookie(c, newRefreshToken, int(refreshTokenTTL.Seconds()))
	c.JSON(http.StatusOK, TokenResponse{
		AccessToken: accessToken,

		TokenType: "Bearer",
		ExpiresIn: int(accessTokenTTL.Seconds()),
	})
}

// Logout godoc
// @Summary Logout sesi
// @Description Mencabut refresh token sesi saat ini dan menghapus cookie.
// @Tags Auth
// @Produce json
// @Param X-Session-Request header string true "Gunakan nilai 1"
// @Success 200 {object} models.SuccessResponse
// @Failure 403 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/auth/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	refreshToken, err := c.Cookie(refreshCookieName)
	if err != nil || refreshToken == "" || len(refreshToken) > 512 {
		h.setRefreshCookie(c, "", -1)
		c.JSON(http.StatusOK, models.SuccessResponse{Message: "logged out"})
		return
	}

	err = h.Users.RevokeSessionByRefreshTokenHash(
		c.Request.Context(),
		hashRefreshToken(refreshToken),
		"logout",
	)
	if err != nil {
		log.Error().Err(err).Msg("failed to revoke refresh session")
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "internal server error"})
		return
	}

	h.setRefreshCookie(c, "", -1)
	c.JSON(http.StatusOK, models.SuccessResponse{Message: "logged out"})
}

// Me godoc
// @Summary Profil user aktif
// @Description Mengembalikan profil user dari access token.
// @Tags Auth
// @Produce json
// @Security BearerAuth
// @Success 200 {object} handlers.MeResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/auth/me [get]
func (h *AuthHandler) Me(c *gin.Context) {
	profile, ok := middleware.CurrentUser(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "invalid token"})
		return
	}

	c.JSON(http.StatusOK, MeResponse{
		UserID:   profile.ID,
		Username: profile.Username,
		Role:     profile.Role,
	})
}

func (h *AuthHandler) signAccessToken(userID int64, now time.Time) (string, error) {
	claims := jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(userID, 10),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(accessTokenTTL)),
	}

	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(h.JWTSecret)
}

func (h *AuthHandler) setRefreshCookie(c *gin.Context, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: refreshCookieName, Value: value, Path: h.CookiePath,
		MaxAge: maxAge, HttpOnly: true, Secure: h.SecureCookie || c.Request.TLS != nil,
		SameSite: http.SameSiteStrictMode,
	})
}

func hashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
