package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRefreshCookie(t *testing.T) {
	for _, tc := range []struct {
		name   string
		url    string
		secure bool
		want   bool
	}{
		{"local HTTP", "http://localhost/api/v2/auth", false, false},
		{"direct HTTPS", "https://localhost/api/v2/auth", false, true},
		{"production behind HTTPS proxy", "http://localhost/api/v2/auth", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler := AuthHandler{CookiePath: "/api/v2/auth", SecureCookie: tc.secure}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, tc.url, nil)
			handler.setRefreshCookie(c, "test-value", 604800)
			handler.Logout(c) // A missing cookie is an idempotent logout.
			cookies := rec.Result().Cookies()
			if len(cookies) != 2 || rec.Code != http.StatusOK {
				t.Fatalf("cookies=%d, status=%d", len(cookies), rec.Code)
			}
			for _, cookie := range cookies {
				if cookie.Name != refreshCookieName || !cookie.HttpOnly || cookie.Secure != tc.want ||
					cookie.SameSite != http.SameSiteStrictMode || cookie.Path != handler.CookiePath || cookie.Domain != "" {
					t.Fatal("incorrect refresh cookie flags")
				}
			}
			if cookies[0].Value != "test-value" || cookies[0].MaxAge != 604800 ||
				cookies[1].Value != "" || cookies[1].MaxAge != -1 {
				t.Fatal("incorrect cookie value or lifespan")
			}
		})
	}
}
