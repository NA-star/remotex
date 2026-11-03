package auth

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/remotex/remotex/backend/internal/httpx"
)

type Handler struct {
	svc *Service
	log *slog.Logger
}

func NewHandler(svc *Service, log *slog.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

type registerReq struct {
	FullName string `json:"full_name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type refreshReq struct {
	RefreshToken string `json:"refresh_token"`
}
type forgotReq struct {
	Email string `json:"email"`
}
type resetReq struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}
type verifyReq struct {
	Token string `json:"token"`
}

type authResponse struct {
	User  map[string]interface{} `json:"user"`
	Token *TokenPair             `json:"token"`
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid JSON body")
		return
	}
	u, pair, err := h.svc.Register(r.Context(), RegisterInput{
		FullName:  req.FullName,
		Email:     req.Email,
		Password:  req.Password,
		UserAgent: r.UserAgent(),
		IP:        httpx.ClientIPFromContext(r.Context()),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.Created(w, "Registration successful", authResponse{User: u.Public(), Token: pair})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid JSON body")
		return
	}
	u, pair, err := h.svc.Login(r.Context(), LoginInput{
		Email:     req.Email,
		Password:  req.Password,
		UserAgent: r.UserAgent(),
		IP:        httpx.ClientIPFromContext(r.Context()),
	})
	if err != nil {
		if err == ErrInvalidCredentials {
			httpx.Fail(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password")
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, "Login successful", authResponse{User: u.Public(), Token: pair})
}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req refreshReq
	if err := decode(r, &req); err != nil || req.RefreshToken == "" {
		httpx.Fail(w, http.StatusBadRequest, "BAD_REQUEST", "Missing refresh_token")
		return
	}
	u, pair, err := h.svc.Refresh(r.Context(), req.RefreshToken, r.UserAgent(), httpx.ClientIPFromContext(r.Context()))
	if err != nil {
		httpx.Fail(w, http.StatusUnauthorized, "INVALID_REFRESH_TOKEN", "Invalid or expired refresh token")
		return
	}
	httpx.OK(w, "Refreshed", authResponse{User: u.Public(), Token: pair})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	var req refreshReq
	_ = decode(r, &req)
	_ = h.svc.Logout(r.Context(), req.RefreshToken)
	httpx.OK(w, "Logged out", nil)
}

func (h *Handler) Forgot(w http.ResponseWriter, r *http.Request) {
	var req forgotReq
	_ = decode(r, &req)
	_ = h.svc.ForgotPassword(r.Context(), req.Email)
	// Always respond with the same message to prevent enumeration.
	httpx.OK(w, "If the account exists, a reset email will be sent", nil)
}

func (h *Handler) Reset(w http.ResponseWriter, r *http.Request) {
	var req resetReq
	if err := decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid JSON body")
		return
	}
	if err := h.svc.ResetPassword(r.Context(), req.Token, req.NewPassword); err != nil {
		if err == ErrInvalidToken {
			httpx.Fail(w, http.StatusBadRequest, "INVALID_TOKEN", "Token is invalid or expired")
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, "Password reset successful", nil)
}

func (h *Handler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	var req verifyReq
	if err := decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid JSON body")
		return
	}
	if err := h.svc.VerifyEmail(r.Context(), req.Token); err != nil {
		if err == ErrInvalidToken {
			httpx.Fail(w, http.StatusBadRequest, "INVALID_TOKEN", "Token is invalid or expired")
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, "Email verified", nil)
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	u, _ := httpx.AuthUserFrom(r.Context())
	user, err := h.svc.Me(r.Context(), u.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, "Current user", user.Public())
}

func decode(r *http.Request, dst interface{}) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

// keep imports honest even if we later add helpers here
var _ = time.Second
