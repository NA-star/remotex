package signaling

import (
	"context"
	"encoding/json"
	"net/http"

	"log/slog"

	"github.com/coder/websocket"

	"github.com/remotex/remotex/backend/internal/auth"
	"github.com/remotex/remotex/backend/internal/devices"
	"github.com/remotex/remotex/backend/internal/httpx"
)

type Handler struct {
	hub     *Hub
	jwt     *auth.JWTIssuer
	devRepo *devices.Repo
	log     *slog.Logger
}

func NewHandler(hub *Hub, jwt *auth.JWTIssuer, devRepo *devices.Repo, log *slog.Logger) *Handler {
	return &Handler{hub: hub, jwt: jwt, devRepo: devRepo, log: log}
}

func (h *Handler) ServeWS(w http.ResponseWriter, r *http.Request) {
	// 1. Authenticate the connection using the token from query param
	tokenStr := r.URL.Query().Get("token")
	if tokenStr == "" {
		httpx.Fail(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing token query parameter")
		return
	}
	claims, err := h.jwt.Parse(tokenStr)
	if err != nil {
		httpx.Fail(w, http.StatusUnauthorized, "UNAUTHORIZED", "Invalid or expired token")
		return
	}

	// 2. Identify the device. The operator will connect with user JWT.
	// A device connects with its User's JWT + ?device_id=... for now.
	// (In M4, devices will authenticate with their device public keys).
	deviceID := r.URL.Query().Get("device_id")
	role := r.URL.Query().Get("role")

	if deviceID == "" {
		httpx.Fail(w, http.StatusBadRequest, "BAD_REQUEST", "Missing device_id query parameter")
		return
	}

	finalDeviceID := deviceID

	if role != "operator" {
		dev, err := h.devRepo.GetByCode(r.Context(), deviceID)
		if err != nil || dev.RevokedAt != nil {
			httpx.Fail(w, http.StatusForbidden, "FORBIDDEN", "Device not found or revoked")
			return
		}
		finalDeviceID = dev.DeviceCode
	}

	// 3. Upgrade to WebSocket
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // Dev only: allow CORS from any origin
	})
	if err != nil {
		h.log.Error("ws_upgrade_failed", "err", err.Error())
		return
	}

	// 4. Create client and register with Hub
	client := &Client{
		DeviceID: finalDeviceID,
		UserID:   claims.Subject,
		Conn:     conn,
		Send:     make(chan []byte, 256),
		Hub:      h.hub,
	}

	h.hub.Register(client)

	// Start read/write pumps
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	go client.WritePump(ctx)

	// Send a welcome message
	welcome := NewEnvelope("device.registered", DeviceRegisterPayload{DeviceID: finalDeviceID})
	wb, _ := json.Marshal(welcome)
	client.Send <- wb

	client.ReadPump(ctx, h.log)
}
