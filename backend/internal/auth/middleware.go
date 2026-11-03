package auth

import (
	"net/http"
	"strings"

	"github.com/remotex/remotex/backend/internal/httpx"
)

func AuthMiddleware(j *JWTIssuer) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			if !strings.HasPrefix(header, "Bearer ") {
				httpx.Fail(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing bearer token")
				return
			}
			token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
			claims, err := j.Parse(token)
			if err != nil {
				httpx.Fail(w, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid or expired access token")
				return
			}
			ctx := httpx.WithAuthUser(r.Context(), httpx.AuthUser{
				UserID: claims.Subject,
				Email:  claims.Email,
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
