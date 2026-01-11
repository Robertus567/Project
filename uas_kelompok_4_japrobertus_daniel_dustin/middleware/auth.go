package middleware

import (
	"context"
	"hiragana-katakana-app/utils"
	"net/http"
	"strings"
)

type contextKey string

const UserContextKey contextKey = "user"

// AuthMiddleware validates JWT token
func AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			utils.RespondWithError(w, utils.ErrUnauthorized)
			return
		}

		tokenParts := strings.Split(authHeader, " ")
		if len(tokenParts) != 2 || tokenParts[0] != "Bearer" {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusUnauthorized,
				"Invalid authorization header format",
				"INVALID_AUTH_HEADER",
			))
			return
		}

		claims, err := utils.ValidateAccessToken(tokenParts[1])
		if err != nil {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusUnauthorized,
				"Invalid or expired token",
				"INVALID_TOKEN",
			))
			return
		}

		// Add user claims to request context
		ctx := context.WithValue(r.Context(), UserContextKey, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RoleMiddleware checks if user has required role
func RoleMiddleware(allowedRoles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := r.Context().Value(UserContextKey).(*utils.Claims)
			if !ok {
				utils.RespondWithError(w, utils.ErrUnauthorized)
				return
			}

			// Check if user role is in allowed roles
			hasRole := false
			for _, role := range allowedRoles {
				if claims.Role == role {
					hasRole = true
					break
				}
			}

			if !hasRole {
				utils.RespondWithError(w, utils.NewAppError(
					http.StatusForbidden,
					"Insufficient permissions",
					"FORBIDDEN",
				))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// GetUserFromContext retrieves user claims from request context
func GetUserFromContext(r *http.Request) (*utils.Claims, bool) {
	claims, ok := r.Context().Value(UserContextKey).(*utils.Claims)
	return claims, ok
}
