package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestParseJWTHS256Supabase(t *testing.T) {
	t.Setenv("SUPABASE_JWT_SECRET", "test-super-secret-jwt-key-32-chars!!")
	t.Setenv("SUPABASE_URL", "https://example.supabase.co")
	InitAuth()

	claims := AppClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "user-uuid-123",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
		Email: "alice@example.com",
		Role:  "authenticated",
		UserMetadata: map[string]interface{}{
			"full_name": "Alice",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenStr, err := token.SignedString([]byte("test-super-secret-jwt-key-32-chars!!"))
	if err != nil {
		t.Fatalf("failed to sign token: %v", err)
	}

	parsed, err := ParseJWT(tokenStr)
	if err != nil {
		t.Fatalf("ParseJWT failed: %v", err)
	}
	if parsed.Subject != "user-uuid-123" {
		t.Fatalf("expected subject user-uuid-123, got %s", parsed.Subject)
	}
	if parsed.Name != "Alice" {
		t.Fatalf("expected name Alice, got %s", parsed.Name)
	}

	// Reject anon role
	anonClaims := claims
	anonClaims.Role = "anon"
	anonToken, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, anonClaims).SignedString([]byte("test-super-secret-jwt-key-32-chars!!"))
	if _, err := ParseJWT(anonToken); err == nil {
		t.Fatalf("expected ParseJWT to reject anon role token")
	}
}

func TestParseJWTES256JWKS(t *testing.T) {
	privKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate EC key: %v", err)
	}

	kid := "test-es256-kid"
	jwksServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/.well-known/jwks.json" {
			http.NotFound(w, r)
			return
		}
		resp := jwksResponse{
			Keys: []jwkKey{{
				Kid: kid,
				Kty: "EC",
				Crv: "P-256",
				Alg: "ES256",
				Use: "sig",
				X:   base64.RawURLEncoding.EncodeToString(privKey.PublicKey.X.Bytes()),
				Y:   base64.RawURLEncoding.EncodeToString(privKey.PublicKey.Y.Bytes()),
			}},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer jwksServer.Close()

	// Reset JWKS cache
	jwksCacheMu.Lock()
	jwksCacheKeys = make(map[string]any)
	jwksCacheExpires = time.Time{}
	jwksCacheMu.Unlock()

	t.Setenv("SUPABASE_URL", jwksServer.URL)
	t.Setenv("SUPABASE_JWT_SECRET", "")
	InitAuth()

	claims := AppClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "user-uuid-es256",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
		Email: "bob@example.com",
		Role:  "authenticated",
	}

	token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	token.Header["kid"] = kid
	tokenStr, err := token.SignedString(privKey)
	if err != nil {
		t.Fatalf("failed to sign ES256 token: %v", err)
	}

	parsed, err := ParseJWT(tokenStr)
	if err != nil {
		t.Fatalf("ParseJWT ES256 failed: %v", err)
	}
	if parsed.Subject != "user-uuid-es256" {
		t.Fatalf("expected subject user-uuid-es256, got %s", parsed.Subject)
	}
}
