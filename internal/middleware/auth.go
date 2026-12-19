package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"auth-go/internal/model"
	"auth-go/internal/repository"
	"auth-go/internal/utils"
)

type contextKey string

const claimsKey contextKey = "auth_claims"

type AuthMiddleware struct {
	jwtManager  *utils.JWTManager
	tokenStore  *repository.RedisTokenStore
}

func NewAuthMiddleware(jwtManager *utils.JWTManager, tokenStore *repository.RedisTokenStore) *AuthMiddleware {
	return &AuthMiddleware{jwtManager: jwtManager, tokenStore: tokenStore}
}

func (m *AuthMiddleware) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			utils.RespondError(w, http.StatusUnauthorized, "Header Authorization: Bearer <token> tidak ditemukan", model.ErrorTokenMissing)
			return
		}

		claims, err := m.jwtManager.ValidateToken(token, "access")
		if err != nil {
			if errors.Is(err, utils.ErrTokenExpired) {
				utils.RespondError(w, http.StatusUnauthorized, "Access token kedaluwarsa", model.ErrorTokenExpired)
				return
			}
			utils.RespondError(w, http.StatusUnauthorized, "Format atau signature token tidak valid", model.ErrorTokenInvalid)
			return
		}

		ok, err := m.tokenStore.HasAccessToken(r.Context(), claims.UserID, claims.JTI)
		if err != nil {
			utils.RespondError(w, http.StatusInternalServerError, "gagal memverifikasi token", model.ErrorInternalServerError)
			return
		}
		if !ok {
			utils.RespondError(w, http.StatusUnauthorized, "Token valid secara signature, tetapi tidak ada di Redis (sudah logout)", model.ErrorTokenRevoked)
			return
		}

		ctx := context.WithValue(r.Context(), claimsKey, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func GetClaims(r *http.Request) *utils.Claims {
	c, _ := r.Context().Value(claimsKey).(*utils.Claims)
	return c
}

func bearerToken(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if auth == "" {
		return ""
	}
	parts := strings.SplitN(auth, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return parts[1]
}
