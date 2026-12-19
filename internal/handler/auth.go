package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"auth-go/internal/model"
	"auth-go/internal/service"
	"auth-go/internal/utils"

	"github.com/go-chi/chi/v5"
)

type AuthHandler struct {
	svc *service.AuthService
}

func NewAuthHandler(svc *service.AuthService) *AuthHandler {
	return &AuthHandler{svc: svc}
}

func (h *AuthHandler) RegisterRoutes(r chi.Router) {
	r.Route("/api/v1/auth", func(r chi.Router) {
		r.Post("/register", h.Register)
		r.Post("/login", h.Login)
		r.Post("/refresh", h.Refresh)
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v interface{}) error {
	return json.NewDecoder(r.Body).Decode(v)
}

func (h *AuthHandler) RespondAppError(w http.ResponseWriter, appErr *service.AppError) {
	utils.RespondError(w, appErr.Code, appErr.Message, appErr.ErrorCode)
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req model.RegisterRequest
	if err := decodeJSON(w, r, &req); err != nil {
		utils.RespondError(w, http.StatusBadRequest, "payload tidak valid", model.ErrorValidation)
		return
	}
	if req.FullName == "" || req.Email == "" || req.Password == "" {
		utils.RespondError(w, http.StatusBadRequest, "full_name, email, dan password wajib diisi", model.ErrorValidation)
		return
	}
	if len(req.Password) < 8 {
		utils.RespondError(w, http.StatusBadRequest, "password minimal 8 karakter", model.ErrorValidation)
		return
	}

	resp, appErr := h.svc.Register(r.Context(), req.FullName, req.Email, req.Password)
	if appErr != nil {
		h.RespondAppError(w, appErr)
		return
	}
	utils.RespondSuccess(w, http.StatusCreated, "Registrasi berhasil", resp)
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req model.LoginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		utils.RespondError(w, http.StatusBadRequest, "payload tidak valid", model.ErrorValidation)
		return
	}
	if req.Email == "" || req.Password == "" {
		utils.RespondError(w, http.StatusBadRequest, "email dan password wajib diisi", model.ErrorValidation)
		return
	}

	ip := clientIP(r)
	resp, appErr := h.svc.Login(r.Context(), req.Email, req.Password, ip, 5)
	if appErr != nil {
		h.RespondAppError(w, appErr)
		return
	}

	utils.RespondSuccess(w, http.StatusOK, "Login berhasil", model.LoginResponse{
		AccessToken:  resp.AccessToken,
		RefreshToken: resp.RefreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    resp.ExpiresIn,
	})
}

func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req model.RefreshRequest
	if err := decodeJSON(w, r, &req); err != nil {
		utils.RespondError(w, http.StatusBadRequest, "payload tidak valid", model.ErrorValidation)
		return
	}
	if req.RefreshToken == "" {
		utils.RespondError(w, http.StatusBadRequest, "refresh_token wajib diisi", model.ErrorValidation)
		return
	}

	resp, appErr := h.svc.Refresh(r.Context(), req.RefreshToken)
	if appErr != nil {
		h.RespondAppError(w, appErr)
		return
	}

	utils.RespondSuccess(w, http.StatusOK, "Token berhasil diperbarui", model.LoginResponse{
		AccessToken:  resp.AccessToken,
		RefreshToken: resp.RefreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    resp.ExpiresIn,
	})
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	accessToken := bearerToken(r)
	if accessToken == "" {
		utils.RespondError(w, http.StatusUnauthorized, "Header Authorization: Bearer <token> tidak ditemukan", model.ErrorTokenMissing)
		return
	}

	var req model.LogoutRequest
	if err := decodeJSON(w, r, &req); err != nil {
		utils.RespondError(w, http.StatusBadRequest, "payload tidak valid", model.ErrorValidation)
		return
	}

	if appErr := h.svc.Logout(r.Context(), accessToken, req.RefreshToken); appErr != nil {
		h.RespondAppError(w, appErr)
		return
	}

	utils.RespondSuccess(w, http.StatusOK, "Logout berhasil", nil)
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	accessToken := bearerToken(r)
	if accessToken == "" {
		utils.RespondError(w, http.StatusUnauthorized, "Header Authorization: Bearer <token> tidak ditemukan", model.ErrorTokenMissing)
		return
	}

	resp, appErr := h.svc.Me(r.Context(), accessToken)
	if appErr != nil {
		h.RespondAppError(w, appErr)
		return
	}

	utils.RespondSuccess(w, http.StatusOK, "Data pengguna ditemukan", resp)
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

func clientIP(r *http.Request) string {
	ip := r.Header.Get("X-Forwarded-For")
	if ip == "" {
		ip = r.Header.Get("X-Real-Ip")
	}
	if ip == "" {
		ip = r.RemoteAddr
	}
	if ip != "" {
		if idx := strings.LastIndex(ip, ":"); idx >= 0 {
			ip = ip[:idx]
		}
	}
	return ip
}
