package middleware

import (
	"database/sql"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
	"net/http"
	"strings"
)

// BusinessPolicy memblokir operasi berdasarkan role sebelum handler bisnis dijalankan.
func BusinessPolicy(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := CurrentUser(c)
		if !ok || actor.Role != "admin" && actor.Role != "sales" && actor.Role != "owner" {
			c.AbortWithStatusJSON(403, gin.H{"error": "forbidden"})
			return
		}
		path := strings.TrimPrefix(c.FullPath(), "/api/")
		segments := strings.Split(path, "/")
		if len(segments) < 2 {
			c.AbortWithStatusJSON(403, gin.H{"error": "forbidden"})
			return
		}
		resource := segments[1]
		read := c.Request.Method == http.MethodGet
		if !read {

			if actor.Role == "owner" || actor.Role == "sales" && !(resource == "customers" && (c.Request.Method == http.MethodPost || c.Request.Method == http.MethodPut)) {
				c.AbortWithStatusJSON(403, gin.H{"error": "forbidden"})
				return
			}
			if resource == "orders" && c.Request.Method == http.MethodDelete {
				c.AbortWithStatusJSON(409, gin.H{"error": "permanent order deletion is disabled"})
				return
			}
			// Periksa keberadaan sebelum update master lama yang belum memeriksa RowsAffected.
			if c.Request.Method == http.MethodPut && c.Param("id") != "" {
				keys := map[string][2]string{"products": {"Products", "ProductID"}, "categories": {"Categories", "CategoryID"}, "suppliers": {"Suppliers", "SupplierID"}, "shippers": {"Shippers", "ShipperID"}}
				if target, exists := keys[resource]; exists {
					var found int
					err := db.QueryRowContext(c.Request.Context(), "SELECT 1 FROM "+target[0]+" WHERE "+target[1]+"=?", c.Param("id")).Scan(&found)
					if errors.Is(err, sql.ErrNoRows) {
						c.AbortWithStatusJSON(404, gin.H{"error": "not found"})
						return
					}
					if err != nil {
						log.Error().Err(err).Msg("master existence check failed")
						c.AbortWithStatusJSON(500, gin.H{"error": "internal server error"})
						return
					}
				}
			}
		}
		if actor.Role == "sales" && read {
			switch resource {
			case "products", "categories", "suppliers", "shippers", "customers", "orders":
			case "reports":
				if !strings.HasSuffix(c.FullPath(), "/reports/sales-summary") {
					c.AbortWithStatusJSON(403, gin.H{"error": "forbidden"})
					return
				}
			default:
				c.AbortWithStatusJSON(403, gin.H{"error": "forbidden"})
				return
			}
		}
		// Batasi akses ID katalog aktif termasuk endpoint relasi produk.
		if actor.Role == "sales" && read && c.Param("id") != "" {
			var query string
			switch resource {
			case "products":
				query = `SELECT 1 FROM Products WHERE ProductID=? AND CAST(COALESCE(Discontinued,0) AS TEXT) IN ('0','false','FALSE','')`
			case "categories":
				query = `SELECT 1 FROM Categories WHERE CategoryID=? AND IsActive=1`
			case "suppliers":
				query = `SELECT 1 FROM Suppliers WHERE SupplierID=? AND IsActive=1`
			case "shippers":
				query = `SELECT 1 FROM Shippers WHERE ShipperID=? AND IsActive=1`
			}
			if query != "" {
				var found int
				err := db.QueryRowContext(c.Request.Context(), query, c.Param("id")).Scan(&found)
				if errors.Is(err, sql.ErrNoRows) {
					c.AbortWithStatusJSON(404, gin.H{"error": "not found"})
					return
				}
				if err != nil {
					log.Error().Err(err).Msg("catalog access check failed")
					c.AbortWithStatusJSON(500, gin.H{"error": "internal server error"})
					return
				}
			}
		}
		c.Next()
	}
}
