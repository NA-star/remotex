package signaling

import (
	"context"
	"log/slog"
	"sync"

	"github.com/coder/websocket"
)

// Client represents a single connected device or operator.
type Client struct {
	DeviceID string
	UserID   string
	Conn     *websocket.Conn
	Send     chan []byte
	Hub      *Hub
}

// Hub maintains the set of active clients.
type Hub struct {
	// Registered clients by DeviceID
	clients          map[string]*Client
	mu               sync.RWMutex
	log              *slog.Logger
	sessionOperators map[string]string
}

func NewHub(log *slog.Logger) *Hub {
	return &Hub{
		clients:          make(map[string]*Client),
		sessionOperators: make(map[string]string),
		log:              log,
	}
}

func (h *Hub) Register(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	// If an old connection exists for this device, close it.
	if old, ok := h.clients[c.DeviceID]; ok {
		close(old.Send)
		old.Conn.Close(websocket.StatusPolicyViolation, "replaced by new connection")
	}

	h.clients[c.DeviceID] = c
	h.log.Info("client_registered", "device_id", c.DeviceID, "user_id", c.UserID)
}

func (h *Hub) Unregister(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if existing, ok := h.clients[c.DeviceID]; ok && existing == c {
		delete(h.clients, c.DeviceID)
		close(c.Send)
		h.log.Info("client_unregistered", "device_id", c.DeviceID)
	}
}

func (h *Hub) SendToDevice(deviceID string, msg []byte) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if client, ok := h.clients[deviceID]; ok {
		select {
		case client.Send <- msg:
			return true
		default:
			// Buffer full, drop connection to prevent blocking
			return false
		}
	}
	return false
}

func (h *Hub) IsOnline(deviceID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, ok := h.clients[deviceID]
	return ok
}

// Run starts the hub's background tasks (e.g., Redis presence sync).
func (h *Hub) Run(ctx context.Context) {
	// Placeholder for future Redis presence sync
	<-ctx.Done()
}
