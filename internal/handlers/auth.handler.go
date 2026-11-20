package handlers

import (
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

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
	accessTokenTTL  = 15 * time.Minute
	refreshTokenTTL = 7 * 24 * time.Hour
)

type AuthHandler struct {
	Users     *repositories.UserRepository
	JWTSecret []byte
}

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
}

type MeResponse struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

// Login godoc
// @Summary Login pengguna
// @Description Login dengan username dan password. Mengembalikan access token dan refresh token.
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body handlers.LoginRequest true "Payload login"
// @Success 200 {object} handlers.TokenResponse
// @Failure 400 {object} models.ErrorResponse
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
	if err != nil {
		log.Error().Err(err).Msg("failed to create user session")
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "internal server error"})
		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    int(accessTokenTTL.Seconds()),
	})
}

// Refresh godoc
// @Summary Perpanjang sesi
// @Description Tukar refresh token valid menjadi access token baru dan refresh token baru.
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body handlers.RefreshRequest true "Payload refresh token"
// @Success 200 {object} handlers.TokenResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 401 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/auth/refresh [post]
func (h *AuthHandler) Refresh(c *gin.Context) {
	var req RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid request"})
		return
	}

	refreshToken := strings.TrimSpace(req.RefreshToken)
	if refreshToken == "" || len(refreshToken) > 512 {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid request"})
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

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: newRefreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    int(accessTokenTTL.Seconds()),
	})
}

// Logout godoc
// @Summary Logout sesi
// @Description Mencabut refresh token sesi saat ini.
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body handlers.RefreshRequest true "Payload refresh token"
// @Success 200 {object} models.SuccessResponse
// @Failure 400 {object} models.ErrorResponse
// @Failure 500 {object} models.ErrorResponse
// @Router /api/v1/auth/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	var req RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid request"})
		return
	}

	refreshToken := strings.TrimSpace(req.RefreshToken)
	if refreshToken == "" || len(refreshToken) > 512 {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid request"})
		return
	}

	err := h.Users.RevokeSessionByRefreshTokenHash(
		c.Request.Context(),
		hashRefreshToken(refreshToken),
		"logout",
	)
	if err != nil {
		log.Error().Err(err).Msg("failed to revoke refresh session")
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "internal server error"})
		return
	}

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
	tokenString := extractBearerToken(c.GetHeader("Authorization"))
	if tokenString == "" {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "invalid token"})
		return
	}

	claims := &jwt.RegisteredClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (any, error) {
		return h.JWTSecret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Name}))
	if err != nil || !token.Valid {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "invalid token"})
		return
	}

	userID, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || userID <= 0 {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "invalid token"})
		return
	}

	profile, err := h.Users.FindProfileByID(c.Request.Context(), userID)
	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "invalid token"})
		return
	}
	if err != nil {
		log.Error().Err(err).Msg("failed to load user profile")
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "internal server error"})
		return
	}
	if !profile.Active {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "account inactive"})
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

func hashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func extractBearerToken(authHeader string) string {
	authHeader = strings.TrimSpace(authHeader)
	if authHeader == "" {
		return ""
	}

	if len(authHeader) > 7 && strings.EqualFold(authHeader[:7], "Bearer ") {
		return strings.TrimSpace(authHeader[7:])
	}

	return authHeader
}
