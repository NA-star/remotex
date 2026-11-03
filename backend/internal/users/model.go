package users

import "time"

type User struct {
	ID              string
	FullName        string
	Email           string
	PasswordHash    string
	EmailVerifiedAt *time.Time
	Status          string
	MFAEnabled      bool
	LastLoginAt     *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// Public returns the fields safe to send to a client.
func (u *User) Public() map[string]interface{} {
	return map[string]interface{}{
		"id":             u.ID,
		"full_name":      u.FullName,
		"email":          u.Email,
		"email_verified": u.EmailVerifiedAt != nil,
		"status":         u.Status,
		"mfa_enabled":    u.MFAEnabled,
		"last_login_at":  u.LastLoginAt,
		"created_at":     u.CreatedAt,
	}
}
