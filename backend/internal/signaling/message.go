package signaling

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Envelope is the standard message format for all WebSocket traffic.
type Envelope struct {
	Version   int             `json:"version"`
	MessageID string          `json:"messageId"`
	Type      string          `json:"type"`
	Timestamp string          `json:"timestamp"`
	Payload   json.RawMessage `json:"payload"`
}

func NewEnvelope(msgType string, payload interface{}) Envelope {
	pBytes, _ := json.Marshal(payload)
	return Envelope{
		Version:   1,
		MessageID: uuid.NewString(),
		Type:      msgType,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Payload:   pBytes,
	}
}

// --- Payload Definitions ---

type DeviceRegisterPayload struct {
	DeviceID string `json:"device_id"`
}

type SessionRequestPayload struct {
	SessionID      string `json:"session_id"`
	TargetDeviceID string `json:"target_device_id"`
	OperatorID     string `json:"operator_id"`
	OperatorName   string `json:"operator_name"`
}

type SessionApprovePayload struct {
	SessionID string `json:"session_id"`
}

type SessionRejectPayload struct {
	SessionID string `json:"session_id"`
	Reason    string `json:"reason"`
}

type ErrorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
