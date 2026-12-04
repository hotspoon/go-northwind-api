package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// SessionRequest protects cookie-based auth actions from cross-origin browser requests.
func SessionRequest(requireHeader bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		site := c.GetHeader("Sec-Fetch-Site")
		crossOrigin := site != "" && site != "same-origin" && site != "none"
		needsHeader := requireHeader || c.GetHeader("Origin") != "" || site != ""
		if crossOrigin || (needsHeader && c.GetHeader("X-Session-Request") != "1") {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "invalid session request"})
			return
		}
		c.Next()
	}
}
