package middleware

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"northwind-api/internal/access"
	"northwind-api/internal/repositories"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/rs/zerolog/log"
)

// AuthMiddlewareJWT memverifikasi token dan akun aktif pada setiap request.
func AuthMiddlewareJWT(users *repositories.UserRepository, secret []byte) gin.HandlerFunc {
	return func(c *gin.Context) {
		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			c.AbortWithStatusJSON(401, gin.H{"error": "invalid token"})
			return
		}
		claims := &jwt.RegisteredClaims{}
		token, err := jwt.ParseWithClaims(parts[1], claims, func(*jwt.Token) (any, error) {
			return secret, nil
		}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
		if err != nil || !token.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}
		id, err := strconv.ParseInt(claims.Subject, 10, 64)
		if err != nil || id <= 0 {
			c.AbortWithStatusJSON(401, gin.H{"error": "invalid token"})
			return
		}
		profile, err := users.FindProfileByID(c.Request.Context(), id)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !profile.Active) {
			c.AbortWithStatusJSON(401, gin.H{"error": "invalid token"})
			return
		}
		if err != nil {
			log.Error().Err(err).Msg("failed to authenticate account")
			c.AbortWithStatusJSON(500, gin.H{"error": "internal server error"})
			return
		}
		c.Set("user", profile)
		c.Request = c.Request.WithContext(access.WithPrincipal(c.Request.Context(), access.Principal{ID: profile.ID, Role: profile.Role}))
		c.Next()
	}
}

func CurrentUser(c *gin.Context) (repositories.UserProfile, bool) {
	v, exists := c.Get("user")
	u, ok := v.(repositories.UserProfile)
	return u, exists && ok
}

func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := CurrentUser(c)
		if !ok || u.Role != "admin" {
			c.AbortWithStatusJSON(403, gin.H{"error": "forbidden"})
			return
		}
		c.Next()
	}
}
