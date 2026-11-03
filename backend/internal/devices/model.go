package devices

import "time"

type Device struct {
	ID              string     `json:"id"`
	OrganizationID  string     `json:"organization_id"`
	DeviceCode      string     `json:"device_code"`
	DeviceName      string     `json:"device_name"`
	Platform        string     `json:"platform"`
	PlatformVersion string     `json:"platform_version,omitempty"`
	AgentVersion    string     `json:"agent_version,omitempty"`
	Status          string     `json:"status"`
	LastSeenAt      *time.Time `json:"last_seen_at,omitempty"`
	EnrolledAt      time.Time  `json:"enrolled_at"`
	RevokedAt       *time.Time `json:"revoked_at,omitempty"`
}
