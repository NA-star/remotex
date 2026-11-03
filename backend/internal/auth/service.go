package auth

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remotex/remotex/backend/internal/audit"
	"github.com/remotex/remotex/backend/internal/httpx"
	"github.com/remotex/remotex/backend/internal/mail"
	"github.com/remotex/remotex/backend/internal/users"
)

type Service struct {
	users      *users.Repo
	tokens     *tokenRepo
	jwt        *JWTIssuer
	audit      *audit.Logger
	mailer     mail.Mailer
	accessTTL  time.Duration
	refreshTTL time.Duration
	verifyTTL  time.Duration
	resetTTL   time.Duration
	baseURL    string
}

func NewService(
	pool *pgxpool.Pool,
	usersRepo *users.Repo,
	jwt *JWTIssuer,
	auditLog *audit.Logger,
	mailer mail.Mailer,
	accessTTL, refreshTTL, verifyTTL, resetTTL time.Duration,
	baseURL string,
) *Service {
	return &Service{
		users:      usersRepo,
		tokens:     newTokenRepo(pool),
		jwt:        jwt,
		audit:      auditLog,
		mailer:     mailer,
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		verifyTTL:  verifyTTL,
		resetTTL:   resetTTL,
		baseURL:    baseURL,
	}
}

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

type TokenPair struct {
	AccessToken      string    `json:"access_token"`
	AccessExpiresAt  time.Time `json:"access_token_expires_at"`
	RefreshToken     string    `json:"refresh_token"`
	RefreshExpiresAt time.Time `json:"refresh_token_expires_at"`
}

type RegisterInput struct {
	FullName  string
	Email     string
	Password  string
	UserAgent string
	IP        string
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (*users.User, *TokenPair, error) {
	in.FullName = strings.TrimSpace(in.FullName)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))

	if len(in.FullName) < 2 || len(in.FullName) > 120 {
		return nil, nil, httpx.ErrValidation
	}
	if !emailRe.MatchString(in.Email) || len(in.Email) > 254 {
		return nil, nil, httpx.ErrValidation
	}
	if len(in.Password) < 10 || len(in.Password) > 128 {
		return nil, nil, httpx.ErrValidation
	}

	hash, err := HashPassword(in.Password)
	if err != nil {
		return nil, nil, err
	}
	u, err := s.users.Create(ctx, in.FullName, in.Email, hash)
	if err != nil {
		return nil, nil, err
	}

	// Issue verification token and hand to mailer.
	if token, err := newRandomToken(); err == nil {
		_ = s.tokens.createVerify(ctx, u.ID, token, time.Now().Add(s.verifyTTL))
		_ = s.mailer.SendVerificationEmail(u.Email, token)
	}

	pair, err := s.issueTokens(ctx, u, in.UserAgent, in.IP)
	if err != nil {
		return nil, nil, err
	}

	s.audit.Record(ctx, audit.Event{
		ActorUserID:  u.ID,
		Action:       "auth.register",
		ResourceType: "user",
		ResourceID:   u.ID,
		IPAddress:    in.IP,
	})
	return u, pair, nil
}

type LoginInput struct {
	Email     string
	Password  string
	UserAgent string
	IP        string
}

func (s *Service) Login(ctx context.Context, in LoginInput) (*users.User, *TokenPair, error) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	u, err := s.users.ByEmail(ctx, in.Email)
	if err != nil {
		// Do not leak whether the email exists.
		s.audit.Record(ctx, audit.Event{
			Action:     "auth.login.failed",
			ResourceID: in.Email,
			IPAddress:  in.IP,
		})
		return nil, nil, ErrInvalidCredentials
	}
	if u.Status != "active" {
		return nil, nil, httpx.ErrForbidden
	}
	ok, err := VerifyPassword(u.PasswordHash, in.Password)
	if err != nil || !ok {
		s.audit.Record(ctx, audit.Event{
			ActorUserID: u.ID,
			Action:      "auth.login.failed",
			IPAddress:   in.IP,
		})
		return nil, nil, ErrInvalidCredentials
	}

	_ = s.users.UpdateLastLogin(ctx, u.ID)
	pair, err := s.issueTokens(ctx, u, in.UserAgent, in.IP)
	if err != nil {
		return nil, nil, err
	}
	s.audit.Record(ctx, audit.Event{
		ActorUserID: u.ID,
		Action:      "auth.login.success",
		IPAddress:   in.IP,
	})
	return u, pair, nil
}

func (s *Service) Refresh(ctx context.Context, refreshToken, userAgent, ip string) (*users.User, *TokenPair, error) {
	userID, err := s.tokens.consumeRefresh(ctx, refreshToken)
	if err != nil {
		return nil, nil, ErrInvalidToken
	}
	u, err := s.users.ByID(ctx, userID)
	if err != nil {
		return nil, nil, ErrInvalidToken
	}
	pair, err := s.issueTokens(ctx, u, userAgent, ip)
	if err != nil {
		return nil, nil, err
	}
	return u, pair, nil
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	// Best-effort revoke. We don't care whether the token existed.
	_, _ = s.tokens.consumeRefresh(ctx, refreshToken)
	return nil
}

func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	u, err := s.users.ByEmail(ctx, email)
	if err != nil {
		// Return nil to prevent account enumeration.
		return nil
	}
	token, err := newRandomToken()
	if err != nil {
		return err
	}
	if err := s.tokens.createReset(ctx, u.ID, token, time.Now().Add(s.resetTTL)); err != nil {
		return err
	}
	return s.mailer.SendPasswordResetEmail(u.Email, token)
}

func (s *Service) ResetPassword(ctx context.Context, token, newPassword string) error {
	if len(newPassword) < 10 || len(newPassword) > 128 {
		return httpx.ErrValidation
	}
	userID, err := s.tokens.consumeReset(ctx, token)
	if err != nil {
		return ErrInvalidToken
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	if err := s.users.UpdatePassword(ctx, userID, hash); err != nil {
		return err
	}
	_ = s.tokens.revokeAllForUser(ctx, userID)
	s.audit.Record(ctx, audit.Event{
		ActorUserID: userID,
		Action:      "auth.password.reset",
	})
	return nil
}

func (s *Service) VerifyEmail(ctx context.Context, token string) error {
	userID, err := s.tokens.consumeVerify(ctx, token)
	if err != nil {
		return ErrInvalidToken
	}
	if err := s.users.MarkEmailVerified(ctx, userID); err != nil {
		return err
	}
	s.audit.Record(ctx, audit.Event{
		ActorUserID: userID,
		Action:      "auth.email.verified",
	})
	return nil
}

func (s *Service) Me(ctx context.Context, userID string) (*users.User, error) {
	return s.users.ByID(ctx, userID)
}

func (s *Service) issueTokens(ctx context.Context, u *users.User, ua, ip string) (*TokenPair, error) {
	access, accessExp, err := s.jwt.IssueAccess(u.ID, u.Email)
	if err != nil {
		return nil, err
	}
	refresh, err := newRandomToken()
	if err != nil {
		return nil, err
	}
	refreshExp := time.Now().Add(s.refreshTTL)
	if err := s.tokens.createRefresh(ctx, u.ID, refresh, ua, ip, refreshExp); err != nil {
		return nil, err
	}
	return &TokenPair{
		AccessToken:      access,
		AccessExpiresAt:  accessExp,
		RefreshToken:     refresh,
		RefreshExpiresAt: refreshExp,
	}, nil
}
