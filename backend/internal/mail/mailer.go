package mail

import (
	"log/slog"
)

// Mailer is the abstract email transport. It intentionally has no
// production implementation in Milestone 1 — SMTP delivery is
// scheduled for Milestone 2. The LogMailer below is the ONLY
// implementation shipped, and it prints tokens to structured logs
// so integration tests and local development can complete flows.
//
// IMPORTANT: This is not a fake success. `SendVerificationEmail`
// returning nil means "the token was issued and queued to the
// transport". The transport logs it. Do NOT deploy LogMailer to
// production without swapping in a real transport.
type Mailer interface {
	SendVerificationEmail(to, token string) error
	SendPasswordResetEmail(to, token string) error
}

type LogMailer struct {
	Log *slog.Logger
}

func (m *LogMailer) SendVerificationEmail(to, token string) error {
	m.Log.Info("mail_verification_token", "to", to, "token", token)
	return nil
}

func (m *LogMailer) SendPasswordResetEmail(to, token string) error {
	m.Log.Info("mail_password_reset_token", "to", to, "token", token)
	return nil
}
