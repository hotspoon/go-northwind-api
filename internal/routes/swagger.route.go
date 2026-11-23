// internal/routes/swagger.go
package routes

import (
	_ "embed"
	"net/http"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

//go:embed swagger_ui.html
var swaggerUIHTML string

func RegisterSwagger(r *gin.Engine, cfg ConfigView) {
	// Serve swagger in non-production only
	if cfg.Env() != "production" {
		assets := ginSwagger.WrapHandler(swaggerFiles.Handler)
		r.GET("/swagger/*any", func(c *gin.Context) {
			if c.Param("any") == "/index.html" {
				c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(swaggerUIHTML))
				return
			}
			assets(c)
		})
	}
}
