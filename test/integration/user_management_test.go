package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"northwind-api/internal/repositories"
	"northwind-api/internal/routes"
	"northwind-api/internal/server"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

func accountRequest(t *testing.T, r authTestRuntime, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	out := httptest.NewRecorder()
	r.engine.ServeHTTP(out, req)
	return out
}
func expectStatus(t *testing.T, out *httptest.ResponseRecorder, status int) {
	t.Helper()
	if out.Code != status {
		t.Fatalf("status=%d want=%d body=%s", out.Code, status, out.Body.String())
	}
}

func TestUserManagementAuthorizationAndValidation(t *testing.T) {
	r := setupAuthRouter(t)
	seedLoginUser(t, r.db, "admin", "PasswordKuatMin12", true)
	admin := doLogin(t, r.engine, "admin", "PasswordKuatMin12").AccessToken
	for _, role := range []string{"sales", "owner"} {
		seedLoginUser(t, r.db, role, "PasswordKuatMin12", true)
		if _, err := r.db.Exec("UPDATE Users SET Role=$1 WHERE Username=$2", role, role); err != nil {
			t.Fatal(err)
		}
		token := doLogin(t, r.engine, role, "PasswordKuatMin12").AccessToken
		for _, op := range []struct{ method, path, body string }{{"GET", "/api/v1/users", ""}, {"POST", "/api/v1/users", `{"username":"other","password":"PasswordKuatMin12","role":"sales"}`}, {"PATCH", "/api/v1/users/1", `{"role":"owner"}`}} {
			expectStatus(t, accountRequest(t, r, op.method, op.path, token, op.body), 403)
		}
	}
	expectStatus(t, accountRequest(t, r, "GET", "/api/v1/users", "", ""), 401)
	for _, body := range []string{`{}`, `{"username":"ab","password":"PasswordKuatMin12","role":"sales"}`, `{"username":"new","password":"short","role":"sales"}`, `{"username":"new","password":"PasswordKuatMin12","role":"root"}`} {
		expectStatus(t, accountRequest(t, r, "POST", "/api/v1/users", admin, body), 400)
	}
	expectStatus(t, accountRequest(t, r, "PATCH", "/api/v1/users/999", admin, `{"role":"sales"}`), 404)
	expectStatus(t, accountRequest(t, r, "PATCH", "/api/v1/users/1", admin, `{}`), 400)
	expectStatus(t, accountRequest(t, r, "PATCH", "/api/v1/users/1", admin, `{"is_active":false}`), 409)
	expectStatus(t, accountRequest(t, r, "GET", "/api/v1/users?limit=101", admin, ""), 400)
	out := accountRequest(t, r, "POST", "/api/v1/users", admin, `{"username":"new","password":"PasswordKuatMin12","role":"sales"}`)
	expectStatus(t, out, 201)
	if strings.Contains(strings.ToLower(out.Body.String()), "password") {
		t.Fatal("password exposed")
	}
	expectStatus(t, accountRequest(t, r, "POST", "/api/v1/users", admin, `{"username":"NEW","password":"PasswordKuatMin12","role":"sales"}`), 409)
	expectStatus(t, accountRequest(t, r, "GET", "/api/v1/users", admin, ""), 200)
	var hash string
	if err := r.db.QueryRow("SELECT PasswordHash FROM Users WHERE Username='new'").Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("PasswordKuatMin12")); err != nil {
		t.Fatal(err)
	}
	var metadata string
	if err := r.db.QueryRow("SELECT MetadataJSON FROM AuditLogs WHERE Action='user.created'").Scan(&metadata); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(metadata, "PasswordKuatMin12") || strings.Contains(metadata, hash) {
		t.Fatal("audit exposed credential")
	}
}

func TestDisableAccountRevokesAccessAndSessions(t *testing.T) {
	r := setupAuthRouter(t)
	seedLoginUser(t, r.db, "admin", "PasswordKuatMin12", true)
	seedLoginUser(t, r.db, "target", "PasswordKuatMin12", true)
	admin := doLogin(t, r.engine, "admin", "PasswordKuatMin12")
	target := doLogin(t, r.engine, "target", "PasswordKuatMin12")
	expectStatus(t, accountRequest(t, r, "PATCH", "/api/v1/users/2", admin.AccessToken, `{"is_active":false}`), 200)
	for _, path := range []string{"/api/v1/auth/me", "/api/v1/users", "/api/v1/products"} {
		expectStatus(t, accountRequest(t, r, "GET", path, target.AccessToken, ""), 401)
	}
	expectStatus(t, postJSON(t, r.engine, "/api/v1/auth/login", map[string]string{"username": "target", "password": "PasswordKuatMin12"}), 401)
	expectStatus(t, postJSON(t, r.engine, "/api/v1/auth/refresh", map[string]string{"refresh_token": target.RefreshToken}), 401)
	expectStatus(t, accountRequest(t, r, "PATCH", "/api/v1/users/2", admin.AccessToken, `{"is_active":true,"role":"owner"}`), 200)
	expectStatus(t, postJSON(t, r.engine, "/api/v1/auth/refresh", map[string]string{"refresh_token": target.RefreshToken}), 401)
	var count int
	if err := r.db.QueryRow("SELECT COUNT(*) FROM AuditLogs WHERE ActorUserID=1 AND ObjectID='2' AND Action='user.updated'").Scan(&count); err != nil || count != 2 {
		t.Fatalf("audit=%d err=%v", count, err)
	}
}

func TestAccountAuditFailureRollsBack(t *testing.T) {
	r := setupAuthRouter(t)
	seedLoginUser(t, r.db, "admin", "PasswordKuatMin12", true)
	seedLoginUser(t, r.db, "target", "PasswordKuatMin12", true)
	admin := doLogin(t, r.engine, "admin", "PasswordKuatMin12")
	target := doLogin(t, r.engine, "target", "PasswordKuatMin12")
	if _, err := r.db.Exec(`CREATE FUNCTION fail_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'forced audit failure'; END; $$;
 CREATE TRIGGER fail_audit BEFORE INSERT ON AuditLogs FOR EACH ROW EXECUTE FUNCTION fail_audit()`); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, accountRequest(t, r, "PATCH", "/api/v1/users/2", admin.AccessToken, `{"is_active":false}`), 500)
	expectStatus(t, accountRequest(t, r, "GET", "/api/v1/auth/me", target.AccessToken, ""), 200)
	expectStatus(t, postJSON(t, r.engine, "/api/v1/auth/refresh", map[string]string{"refresh_token": target.RefreshToken}), 200)
	expectStatus(t, accountRequest(t, r, "POST", "/api/v1/users", admin.AccessToken, `{"username":"rollback","password":"PasswordKuatMin12","role":"sales"}`), 500)
	var count int
	if err := r.db.QueryRow("SELECT COUNT(*) FROM Users WHERE Username='rollback'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("rollback count=%d err=%v", count, err)
	}
}

func TestRefreshConcurrentSingleWinner(t *testing.T) {
	r := setupAuthRouter(t)
	seedLoginUser(t, r.db, "admin", "PasswordKuatMin12", true)
	login := doLogin(t, r.engine, "admin", "PasswordKuatMin12")
	const n = 8
	start := make(chan struct{})
	codes := make(chan int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			body, _ := json.Marshal(map[string]string{"refresh_token": login.RefreshToken})
			req := httptest.NewRequest("POST", "/api/v1/auth/refresh", strings.NewReader(string(body)))
			req.Header.Set("Content-Type", "application/json")
			out := httptest.NewRecorder()
			r.engine.ServeHTTP(out, req)
			codes <- out.Code
		}()
	}
	close(start)
	wg.Wait()
	close(codes)
	wins := 0
	for code := range codes {
		if code == 200 {
			wins++
		} else if code != 401 {
			t.Fatalf("unexpected concurrent status=%d", code)
		}
	}
	if wins != 1 {
		t.Fatalf("winners=%d", wins)
	}
}

func TestRefreshRejectsExpiredInactiveAndChangedSession(t *testing.T) {
	for _, kind := range []string{"expired", "inactive", "revoked"} {
		t.Run(kind, func(t *testing.T) {
			r := setupAuthRouter(t)
			seedLoginUser(t, r.db, "admin", "PasswordKuatMin12", true)
			login := doLogin(t, r.engine, "admin", "PasswordKuatMin12")
			query := map[string]string{"expired": "UPDATE UserSessions SET ExpiresAt='2000-01-01T00:00:00Z'", "inactive": "UPDATE Users SET IsActive=0", "revoked": "UPDATE UserSessions SET RevokedAt=utc_text_now()"}[kind]
			if _, err := r.db.Exec(query); err != nil {
				t.Fatal(err)
			}
			expectStatus(t, postJSON(t, r.engine, "/api/v1/auth/refresh", map[string]string{"refresh_token": login.RefreshToken}), 401)
			// Simulasi perubahan sesudah lookup: operasi rotasi harus mengecek ulang seluruh kondisi.
			var old string
			if err := r.db.QueryRow("SELECT RefreshTokenHash FROM UserSessions").Scan(&old); err != nil {
				t.Fatal(err)
			}
			var session string
			if err := r.db.QueryRow("SELECT SessionID FROM UserSessions").Scan(&session); err != nil {
				t.Fatal(err)
			}
			repo := repositories.UserRepository{DB: r.db}
			if err := repo.RotateSessionRefreshToken(context.Background(), session, old, strings.Repeat("a", 64), time.Now().Add(time.Hour), "", ""); err == nil {
				t.Fatal("invalid session rotated")
			}
		})
	}
}

func TestInvalidAccessTokens(t *testing.T) {
	r := setupAuthRouter(t)
	seedLoginUser(t, r.db, "admin", "PasswordKuatMin12", true)
	for _, claims := range []jwt.RegisteredClaims{{Subject: "1"}, {Subject: "bad", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}, {Subject: "999", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}, {Subject: "1", ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Hour))}} {
		token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte("test-jwt-secret"))
		if err != nil {
			t.Fatal(err)
		}
		expectStatus(t, accountRequest(t, r, "GET", "/api/v1/auth/me", token, ""), 401)
	}
	expectStatus(t, accountRequest(t, r, "GET", "/api/v1/auth/me", "fake", ""), 401)
	expectStatus(t, postJSON(t, r.engine, "/api/v1/auth/refresh", map[string]string{"refresh_token": "fake"}), 401)
}

func TestConcurrentAccountCreation(t *testing.T) {
	r := setupAuthRouter(t)
	seedLoginUser(t, r.db, "admin", "PasswordKuatMin12", true)
	token := doLogin(t, r.engine, "admin", "PasswordKuatMin12").AccessToken
	start := make(chan struct{})
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			req := httptest.NewRequest("POST", "/api/v1/users", strings.NewReader(`{"username":"same","password":"PasswordKuatMin12","role":"sales"}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+token)
			out := httptest.NewRecorder()
			r.engine.ServeHTTP(out, req)
			codes <- out.Code
		}()
	}
	close(start)
	a, b := <-codes, <-codes
	if !(a == 201 && b == 409 || a == 409 && b == 201) {
		t.Fatal(fmt.Sprintf("statuses=%d,%d", a, b))
	}
	var count int
	if err := r.db.QueryRow("SELECT COUNT(*) FROM AuditLogs").Scan(&count); err != nil || count != 1 {
		t.Fatalf("audits=%d err=%v", count, err)
	}
}

func TestBusinessAuthenticationInEveryEnvironment(t *testing.T) {
	for _, env := range []string{"production", "staging", "development"} {
		t.Run(env, func(t *testing.T) {
			r := setupAuthRouter(t)
			engine := server.NewEngine()
			routes.Register(engine, routes.Deps{DB: r.db, Config: testConfig{environment: env}, JWTSecret: "test-jwt-secret"})
			r.engine = engine
			expectStatus(t, accountRequest(t, r, "GET", "/api/v1/products", "", ""), 401)
		})
	}
}

func TestLoginErrorsDoNotRevealAccountExistence(t *testing.T) {
	r := setupAuthRouter(t)
	seedLoginUser(t, r.db, "inactive", "PasswordKuatMin12", false)
	var previous string
	for _, payload := range []map[string]string{{"username": "missing", "password": "PasswordKuatMin12"}, {"username": "inactive", "password": "wrong"}, {"username": "inactive", "password": "PasswordKuatMin12"}} {
		out := postJSON(t, r.engine, "/api/v1/auth/login", payload)
		expectStatus(t, out, 401)
		if previous != "" && previous != out.Body.String() {
			t.Fatal("different credential errors")
		}
		previous = out.Body.String()
	}
}

func TestConcurrentLastAdminProtection(t *testing.T) {
	r := setupAuthRouter(t)
	seedLoginUser(t, r.db, "first", "PasswordKuatMin12", true)
	seedLoginUser(t, r.db, "second", "PasswordKuatMin12", true)
	tokens := []string{doLogin(t, r.engine, "first", "PasswordKuatMin12").AccessToken, doLogin(t, r.engine, "second", "PasswordKuatMin12").AccessToken}
	start := make(chan struct{})
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		go func(i int) {
			<-start
			req := httptest.NewRequest("PATCH", fmt.Sprintf("/api/v1/users/%d", i+1), strings.NewReader(`{"is_active":false}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+tokens[i])
			out := httptest.NewRecorder()
			r.engine.ServeHTTP(out, req)
			codes <- out.Code
		}(i)
	}
	close(start)
	a, b := <-codes, <-codes
	if !(a == 200 && b == 409 || a == 409 && b == 200) {
		t.Fatalf("statuses=%d,%d", a, b)
	}
	var count int
	if err := r.db.QueryRow("SELECT COUNT(*) FROM Users WHERE Role='admin' AND IsActive=1 AND DisabledAt IS NULL").Scan(&count); err != nil || count != 1 {
		t.Fatalf("active admins=%d err=%v", count, err)
	}
}

func TestRoleAndPasswordChanges(t *testing.T) {
	r := setupAuthRouter(t)
	seedLoginUser(t, r.db, "admin", "PasswordKuatMin12", true)
	seedLoginUser(t, r.db, "target", "PasswordKuatMin12", true)
	admin := doLogin(t, r.engine, "admin", "PasswordKuatMin12")
	target := doLogin(t, r.engine, "target", "PasswordKuatMin12")
	expectStatus(t, accountRequest(t, r, "PATCH", "/api/v1/users/2", admin.AccessToken, `{"role":"sales","password":"NewPasswordMin12"}`), 200)
	expectStatus(t, accountRequest(t, r, "GET", "/api/v1/users", target.AccessToken, ""), 403)
	expectStatus(t, postJSON(t, r.engine, "/api/v1/auth/refresh", map[string]string{"refresh_token": target.RefreshToken}), 401)
	expectStatus(t, postJSON(t, r.engine, "/api/v1/auth/login", map[string]string{"username": "target", "password": "PasswordKuatMin12"}), 401)
	expectStatus(t, postJSON(t, r.engine, "/api/v1/auth/login", map[string]string{"username": "target", "password": "NewPasswordMin12"}), 200)
}
