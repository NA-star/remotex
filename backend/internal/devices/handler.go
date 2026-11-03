package devices

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/remotex/remotex/backend/internal/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

type enrollReq struct {
	OrganizationID  string `json:"organization_id"`
	DeviceName      string `json:"device_name"`
	Platform        string `json:"platform"`
	PlatformVersion string `json:"platform_version"`
	AgentVersion    string `json:"agent_version"`
	PublicKey       string `json:"public_key"`
	KeyAlgorithm    string `json:"key_algorithm"`
}

func (h *Handler) Enroll(w http.ResponseWriter, r *http.Request) {
	u, _ := httpx.AuthUserFrom(r.Context())
	var req enrollReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid JSON body")
		return
	}

	d, err := h.svc.Enroll(r.Context(), u.UserID, EnrollInput{
		OrgID:           req.OrganizationID,
		DeviceName:      req.DeviceName,
		Platform:        req.Platform,
		PlatformVersion: req.PlatformVersion,
		AgentVersion:    req.AgentVersion,
		PublicKey:       req.PublicKey,
		KeyAlgorithm:    req.KeyAlgorithm,
		IP:              httpx.ClientIPFromContext(r.Context()),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.Created(w, "Device enrolled successfully", d)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	orgID := r.URL.Query().Get("organization_id")
	if orgID == "" {
		httpx.Fail(w, http.StatusBadRequest, "BAD_REQUEST", "Missing organization_id query parameter")
		return
	}
	devices, err := h.svc.List(r.Context(), orgID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, "Devices", devices)
}

func (h *Handler) Heartbeat(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "id")
	if err := h.svc.Heartbeat(r.Context(), deviceID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, "Heartbeat recorded", nil)
}

func (h *Handler) Revoke(w http.ResponseWriter, r *http.Request) {
	u, _ := httpx.AuthUserFrom(r.Context())
	orgID := r.URL.Query().Get("organization_id")
	deviceID := chi.URLParam(r, "id")

	if err := h.svc.Revoke(r.Context(), u.UserID, orgID, deviceID, httpx.ClientIPFromContext(r.Context())); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, "Device revoked", nil)
}
