package main

import (
	"encoding/json"
	"excalidraw-complete/handlers/auth"
	"excalidraw-complete/stores"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestResolveListenAddress(t *testing.T) {
	t.Setenv("PORT", "")
	if got := resolveListenAddress(""); got != ":3002" {
		t.Fatalf("expected :3002, got %s", got)
	}

	t.Setenv("PORT", "10000")
	if got := resolveListenAddress(""); got != ":10000" {
		t.Fatalf("expected :10000, got %s", got)
	}

	if got := resolveListenAddress(":8080"); got != ":8080" {
		t.Fatalf("expected :8080, got %s", got)
	}
}

func TestRouterEndpointsAndAuthScoping(t *testing.T) {
	t.Setenv("STORAGE_TYPE", "memory")
	t.Setenv("SUPABASE_URL", "https://demo.supabase.co")
	t.Setenv("SUPABASE_ANON_KEY", "public-anon-key")
	t.Setenv("SUPABASE_SERVICE_ROLE_KEY", "super-secret-service-role")
	t.Setenv("SUPABASE_JWT_SECRET", "test-jwt-secret-must-stay-private-32b")
	auth.InitAuth()

	store := stores.GetStore()
	r := setupRouter(store)
	r.NotFound(handleUI())

	// 1. /healthz
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", rec.Code)
	}

	// 2. /api/config must return public config and NEVER secrets
	req = httptest.NewRequest(http.MethodGet, "/api/config", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/config, got %d", rec.Code)
	}
	bodyStr := rec.Body.String()
	if strings.Contains(bodyStr, "super-secret-service-role") || strings.Contains(bodyStr, "test-jwt-secret") {
		t.Fatalf("secrets leaked in /api/config response: %s", bodyStr)
	}
	var cfg PublicConfig
	if err := json.Unmarshal(rec.Body.Bytes(), &cfg); err != nil {
		t.Fatalf("failed to decode /api/config: %v", err)
	}
	if cfg.SupabaseURL != "https://demo.supabase.co" || cfg.SupabaseAnonKey != "public-anon-key" {
		t.Fatalf("unexpected public config: %+v", cfg)
	}

	// 3. Embedded UI index.html injects runtime config
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "window.__EXCALIDRAW_CONFIG__") {
		t.Fatalf("expected window.__EXCALIDRAW_CONFIG__ in index.html")
	}

	// 4. Protected /api/v2/kv rejects unauthenticated requests
	req = httptest.NewRequest(http.MethodGet, "/api/v2/kv", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated /api/v2/kv, got %d", rec.Code)
	}

	// 5. Protected /api/v2/kv accepts valid Supabase JWT
	claims := auth.AppClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "00000000-0000-0000-0000-000000000001",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
		Email: "user@example.com",
		Role:  "authenticated",
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte("test-jwt-secret-must-stay-private-32b"))
	if err != nil {
		t.Fatalf("failed to sign test JWT: %v", err)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v2/kv", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on authenticated /api/v2/kv, got %d: %s", rec.Code, rec.Body.String())
	}
}
