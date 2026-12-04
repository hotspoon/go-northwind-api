package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSessionRequest(t *testing.T) {
	for _, tc := range []struct {
		name, site, origin, header string
		requireHeader              bool
		want                       int
	}{
		{name: "CLI login", want: 204},
		{name: "browser login without header", origin: "https://app.example", want: 403},
		{name: "same-origin refresh", site: "same-origin", header: "1", requireHeader: true, want: 204},
		{name: "refresh without header", requireHeader: true, want: 403},
		{name: "cross-site", site: "cross-site", header: "1", requireHeader: true, want: 403},
		{name: "same-site different origin", site: "same-site", header: "1", requireHeader: true, want: 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			router.POST("/auth", SessionRequest(tc.requireHeader), func(c *gin.Context) {
				c.Status(http.StatusNoContent)
			})
			req := httptest.NewRequest(http.MethodPost, "/auth", nil)
			req.Header.Set("Sec-Fetch-Site", tc.site)
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("X-Session-Request", tc.header)
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, req)
			if resp.Code != tc.want || resp.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status=%d, cache-control=%q", resp.Code, resp.Header().Get("Cache-Control"))
			}
		})
	}
}
