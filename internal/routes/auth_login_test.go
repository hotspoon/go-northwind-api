package routes_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"northwind-api/internal/routes"
	"northwind-api/internal/server"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

type testConfig struct{}

func (testConfig) Env() string {
	return "production"
}

func (testConfig) APIVer() string {
	return "v1"
}

func TestLoginSuccess(t *testing.T) {
	r := setupAuthRouter(t)
	seedLoginUser(t, r.db, "admin", "PasswordKuatMin12", true)

	resp := postJSON(t, r.engine, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": "PasswordKuatMin12",
	})

	if resp.Code != http.StatusOK {
		t.Fatalf("status login = %d, mau = %d; body=%s", resp.Code, http.StatusOK, resp.Body.String())
	}

	var loginResp tokenResp
	decodeJSON(t, resp.Body.Bytes(), &loginResp)
	if loginResp.AccessToken == "" {
		t.Fatal("access_token kosong")
	}
	if loginResp.RefreshToken == "" {
		t.Fatal("refresh_token kosong")
	}
	if loginResp.TokenType != "Bearer" {
		t.Fatalf("token_type = %q, mau = %q", loginResp.TokenType, "Bearer")
	}
	if loginResp.ExpiresIn <= 0 {
		t.Fatalf("expires_in harus > 0, dapat = %d", loginResp.ExpiresIn)
	}
}

func TestRefreshSuccessAndOldTokenRejected(t *testing.T) {
	r := setupAuthRouter(t)
	seedLoginUser(t, r.db, "admin", "PasswordKuatMin12", true)

	loginResp := doLogin(t, r.engine, "admin", "PasswordKuatMin12")

	refreshResp := postJSON(t, r.engine, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": loginResp.RefreshToken,
	})
	if refreshResp.Code != http.StatusOK {
		t.Fatalf("status refresh = %d, mau = %d; body=%s", refreshResp.Code, http.StatusOK, refreshResp.Body.String())
	}

	var rotated tokenResp
	decodeJSON(t, refreshResp.Body.Bytes(), &rotated)
	if rotated.AccessToken == "" || rotated.RefreshToken == "" {
		t.Fatalf("response refresh tidak lengkap: %+v", rotated)
	}
	if rotated.RefreshToken == loginResp.RefreshToken {
		t.Fatal("refresh token tidak berotasi")
	}

	oldRefreshResp := postJSON(t, r.engine, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": loginResp.RefreshToken,
	})
	if oldRefreshResp.Code != http.StatusUnauthorized {
		t.Fatalf("old refresh status = %d, mau = %d; body=%s", oldRefreshResp.Code, http.StatusUnauthorized, oldRefreshResp.Body.String())
	}
}

func TestLogoutRevokesRefreshToken(t *testing.T) {
	r := setupAuthRouter(t)
	seedLoginUser(t, r.db, "admin", "PasswordKuatMin12", true)

	loginResp := doLogin(t, r.engine, "admin", "PasswordKuatMin12")

	logoutResp := postJSON(t, r.engine, "/api/v1/auth/logout", map[string]string{
		"refresh_token": loginResp.RefreshToken,
	})
	if logoutResp.Code != http.StatusOK {
		t.Fatalf("status logout = %d, mau = %d; body=%s", logoutResp.Code, http.StatusOK, logoutResp.Body.String())
	}

	refreshResp := postJSON(t, r.engine, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": loginResp.RefreshToken,
	})
	if refreshResp.Code != http.StatusUnauthorized {
		t.Fatalf("status refresh setelah logout = %d, mau = %d; body=%s", refreshResp.Code, http.StatusUnauthorized, refreshResp.Body.String())
	}
}

func TestMeReturnsCurrentUser(t *testing.T) {
	r := setupAuthRouter(t)
	seedLoginUser(t, r.db, "admin", "PasswordKuatMin12", true)

	loginResp := doLogin(t, r.engine, "admin", "PasswordKuatMin12")

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+loginResp.AccessToken)
	resp := httptest.NewRecorder()

	r.engine.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("status me = %d, mau = %d; body=%s", resp.Code, http.StatusOK, resp.Body.String())
	}

	var meResp struct {
		UserID   int64  `json:"user_id"`
		Username string `json:"username"`
		Role     string `json:"role"`
	}
	decodeJSON(t, resp.Body.Bytes(), &meResp)
	if meResp.UserID <= 0 {
		t.Fatalf("user_id tidak valid: %d", meResp.UserID)
	}
	if meResp.Username != "admin" {
		t.Fatalf("username = %q, mau = %q", meResp.Username, "admin")
	}
	if meResp.Role != "admin" {
		t.Fatalf("role = %q, mau = %q", meResp.Role, "admin")
	}
}

func TestLoginRejectInvalidCredentials(t *testing.T) {
	r := setupAuthRouter(t)
	seedLoginUser(t, r.db, "admin", "PasswordKuatMin12", true)

	resp := postJSON(t, r.engine, "/api/v1/auth/login", map[string]string{
		"username": "admin",
		"password": "PasswordSalah",
	})

	if resp.Code != http.StatusUnauthorized {
		t.Fatalf("status login = %d, mau = %d; body=%s", resp.Code, http.StatusUnauthorized, resp.Body.String())
	}
}

type authTestRuntime struct {
	engine http.Handler
	db     *sql.DB
}

type tokenResp struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
}

func setupAuthRouter(t *testing.T) authTestRuntime {
	t.Helper()

	secret := "test-jwt-secret"
	if err := os.Setenv("JWT_SECRET", secret); err != nil {
		t.Fatalf("set JWT_SECRET gagal: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Unsetenv("JWT_SECRET")
	})

	db := openAuthTestDB(t)
	r := server.NewEngine()
	routes.Register(r, routes.Deps{
		DB:        db,
		Config:    testConfig{},
		JWTSecret: secret,
	})

	return authTestRuntime{engine: r, db: db}
}

func doLogin(t *testing.T, r http.Handler, username, password string) tokenResp {
	t.Helper()

	resp := postJSON(t, r, "/api/v1/auth/login", map[string]string{
		"username": username,
		"password": password,
	})
	if resp.Code != http.StatusOK {
		t.Fatalf("status login = %d, mau = %d; body=%s", resp.Code, http.StatusOK, resp.Body.String())
	}

	var out tokenResp
	decodeJSON(t, resp.Body.Bytes(), &out)
	return out
}

func postJSON(t *testing.T, r http.Handler, path string, payload any) *httptest.ResponseRecorder {
	t.Helper()

	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload gagal: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, req)
	return resp
}

func decodeJSON(t *testing.T, payload []byte, target any) {
	t.Helper()
	if err := json.Unmarshal(payload, target); err != nil {
		t.Fatalf("unmarshal response gagal: %v", err)
	}
}

func openAuthTestDB(t *testing.T) *sql.DB {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "auth-login-test.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open test db gagal: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})

	_, err = db.Exec(`
		CREATE TABLE Users (
			UserID INTEGER PRIMARY KEY AUTOINCREMENT,
			Username TEXT NOT NULL COLLATE NOCASE UNIQUE,
			PasswordHash TEXT NOT NULL,
			Role TEXT NOT NULL,
			EmployeeID INTEGER,
			IsActive INTEGER NOT NULL DEFAULT 1,
			CreatedAt TEXT,
			UpdatedAt TEXT,
			DisabledAt TEXT
		);
	`)
	if err != nil {
		t.Fatalf("create table Users gagal: %v", err)
	}

	_, err = db.Exec(`
		CREATE TABLE UserSessions (
			SessionID TEXT PRIMARY KEY,
			UserID INTEGER NOT NULL,
			RefreshTokenHash TEXT NOT NULL UNIQUE,
			IssuedAt TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
			ExpiresAt TEXT NOT NULL,
			RevokedAt TEXT,
			RevokedReason TEXT,
			UserAgent TEXT,
			IPAddress TEXT
		);
	`)
	if err != nil {
		t.Fatalf("create table UserSessions gagal: %v", err)
	}

	return db
}

func seedLoginUser(t *testing.T, db *sql.DB, username, password string, isActive bool) {
	t.Helper()

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password gagal: %v", err)
	}

	active := 0
	if isActive {
		active = 1
	}

	_, err = db.Exec(`
		INSERT INTO Users (Username, PasswordHash, Role, IsActive, DisabledAt)
		VALUES (?, ?, 'admin', ?, NULL)
	`, username, string(hash), active)
	if err != nil {
		t.Fatalf("seed user gagal: %v", err)
	}
}
