package middleware

import (
	"context"
	"excalidraw-complete/handlers/auth"
	"net/http"
	"strings"

	"github.com/go-chi/render"
)

type contextKey string

const (
	ClaimsContextKey = contextKey("claims")
	UserIDContextKey = contextKey("user_id")
)

// AuthJWT validates incoming Supabase (or legacy) Bearer JWTs and injects the
// parsed claims and authenticated user_id (sub claim) into the request context.
func AuthJWT(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			render.Status(r, http.StatusUnauthorized)
			render.JSON(w, r, map[string]string{"error": "Authorization header is required"})
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" || strings.TrimSpace(parts[1]) == "" {
			render.Status(r, http.StatusUnauthorized)
			render.JSON(w, r, map[string]string{"error": "Authorization header format must be Bearer {token}"})
			return
		}

		tokenString := strings.TrimSpace(parts[1])
		claims, err := auth.ParseJWT(tokenString)
		if err != nil {
			render.Status(r, http.StatusUnauthorized)
			render.JSON(w, r, map[string]string{"error": "Invalid or expired token"})
			return
		}

		ctx := context.WithValue(r.Context(), ClaimsContextKey, claims)
		ctx = context.WithValue(ctx, UserIDContextKey, claims.Subject)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// GetUserID extracts the authenticated user's ID (sub claim) from context.
func GetUserID(ctx context.Context) (string, bool) {
	if uid, ok := ctx.Value(UserIDContextKey).(string); ok && uid != "" {
		return uid, true
	}
	if claims, ok := ctx.Value(ClaimsContextKey).(*auth.AppClaims); ok && claims != nil && claims.Subject != "" {
		return claims.Subject, true
	}
	return "", false
}
