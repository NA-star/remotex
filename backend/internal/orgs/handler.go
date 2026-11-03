package orgs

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

type createReq struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}
type updateReq struct {
	Name string `json:"name"`
}
type memberReq struct {
	UserID   string `json:"user_id"`
	RoleName string `json:"role_name"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	u, _ := httpx.AuthUserFrom(r.Context())
	orgs, err := h.svc.List(r.Context(), u.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, "Organizations", orgs)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	u, _ := httpx.AuthUserFrom(r.Context())
	var req createReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid JSON body")
		return
	}
	org, err := h.svc.Create(r.Context(), u.UserID, req.Name, req.Slug, httpx.ClientIPFromContext(r.Context()))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.Created(w, "Organization created", org)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	u, _ := httpx.AuthUserFrom(r.Context())
	org, err := h.svc.Get(r.Context(), u.UserID, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, "Organization", org)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	u, _ := httpx.AuthUserFrom(r.Context())
	var req updateReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid JSON body")
		return
	}
	org, err := h.svc.UpdateName(r.Context(), u.UserID, chi.URLParam(r, "id"), req.Name, httpx.ClientIPFromContext(r.Context()))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, "Organization updated", org)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	u, _ := httpx.AuthUserFrom(r.Context())
	if err := h.svc.Delete(r.Context(), u.UserID, chi.URLParam(r, "id"), httpx.ClientIPFromContext(r.Context())); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.NoContent(w)
}

func (h *Handler) Members(w http.ResponseWriter, r *http.Request) {
	u, _ := httpx.AuthUserFrom(r.Context())
	members, err := h.svc.Members(r.Context(), u.UserID, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, "Members", members)
}

func (h *Handler) AddMember(w http.ResponseWriter, r *http.Request) {
	u, _ := httpx.AuthUserFrom(r.Context())
	var req memberReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, "BAD_REQUEST", "Invalid JSON body")
		return
	}
	if err := h.svc.AddMember(r.Context(), u.UserID, chi.URLParam(r, "id"), req.UserID, req.RoleName, httpx.ClientIPFromContext(r.Context())); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.OK(w, "Member added", nil)
}

func (h *Handler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	u, _ := httpx.AuthUserFrom(r.Context())
	if err := h.svc.RemoveMember(r.Context(), u.UserID, chi.URLParam(r, "id"), chi.URLParam(r, "userId"), httpx.ClientIPFromContext(r.Context())); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.NoContent(w)
}
