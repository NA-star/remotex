package signaling

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/coder/websocket"
)

func (c *Client) ReadPump(ctx context.Context, log *slog.Logger) {
	defer func() {
		c.Hub.Unregister(c)
		c.Conn.Close(websocket.StatusNormalClosure, "read pump ended")
	}()

	for {
		_, data, err := c.Conn.Read(ctx)
		if err != nil {
			log.Info("ws_read_error", "device_id", c.DeviceID, "err", err.Error())
			return
		}

		var env Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			c.SendError("INVALID_PAYLOAD", "Malformed JSON envelope")
			continue
		}

		c.handleMessage(ctx, env, log)
	}
}

func (c *Client) WritePump(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer func() {
		ticker.Stop()
		c.Conn.Close(websocket.StatusNormalClosure, "write pump ended")
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-c.Send:
			if !ok {
				_ = c.Conn.Close(websocket.StatusNormalClosure, "")
				return
			}
			writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := c.Conn.Write(writeCtx, websocket.MessageText, msg)
			cancel()
			if err != nil {
				return
			}
		case <-ticker.C:
			pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := c.Conn.Ping(pingCtx)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

func (c *Client) SendError(code, msg string) {
	env := NewEnvelope("error", ErrorPayload{Code: code, Message: msg})
	b, _ := json.Marshal(env)
	select {
	case c.Send <- b:
	default:
	}
}

func (c *Client) handleMessage(ctx context.Context, env Envelope, log *slog.Logger) {
	log.Debug("ws_msg_received", "device_id", c.DeviceID, "type", env.Type)

	switch env.Type {
	case "device.heartbeat":
		// Acknowledge heartbeat
		pong := NewEnvelope("device.heartbeat_ack", map[string]string{})
		b, _ := json.Marshal(pong)
		c.Send <- b

	case "session.request":
		var payload SessionRequestPayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil {
			c.SendError("INVALID_PAYLOAD", "Invalid session.request payload")
			return
		}

		// NEW: Save who requested this session
		c.Hub.mu.Lock()
		c.Hub.sessionOperators[payload.SessionID] = c.DeviceID
		c.Hub.mu.Unlock()

		// Route the request to the target device
		forwarded := NewEnvelope("session.request", payload)
		b, _ := json.Marshal(forwarded)
		if !c.Hub.SendToDevice(payload.TargetDeviceID, b) {
			c.SendError("TARGET_OFFLINE", "Target device is not connected")
		}

	case "session.approve", "session.reject":
		var payload SessionApprovePayload
		if env.Type == "session.reject" {
			var rej SessionRejectPayload
			_ = json.Unmarshal(env.Payload, &rej)
			payload.SessionID = rej.SessionID
		} else {
			_ = json.Unmarshal(env.Payload, &payload)
		}

		// NEW: Forward the approve/reject to the Operator who requested it!
		c.Hub.mu.RLock()
		opID, exists := c.Hub.sessionOperators[payload.SessionID]
		c.Hub.mu.RUnlock()

		if exists {
			forwarded := NewEnvelope(env.Type, payload)
			b, _ := json.Marshal(forwarded)
			c.Hub.SendToDevice(opID, b) // Send to Operator!
		}

		// In M3, we don't track session ownership yet (we'll do that in M4),
		// so we just acknowledge it for now.
		ack := NewEnvelope(env.Type+"_ack", map[string]string{"session_id": payload.SessionID})
		b, _ := json.Marshal(ack)
		c.Send <- b

	default:
		c.SendError("UNKNOWN_TYPE", "Unsupported message type: "+env.Type)
	}
}
