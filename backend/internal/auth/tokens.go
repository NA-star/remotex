package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remotex/remotex/backend/internal/httpx"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidToken       = errors.New("invalid or expired token")
)

type tokenRepo struct {
	pool *pgxpool.Pool
}

func newTokenRepo(pool *pgxpool.Pool) *tokenRepo { return &tokenRepo{pool: pool} }

func newRandomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func hashToken(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}

func (r *tokenRepo) createRefresh(ctx context.Context, userID, token, ua, ip string, expires time.Time) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at, user_agent, ip_address)
		VALUES ($1, $2, $3, NULLIF($4,''), NULLIF($5,'')::inet)`,
		userID, hashToken(token), expires, ua, ip)
	return err
}

// consumeRefresh validates and revokes in one shot (rotation).
func (r *tokenRepo) consumeRefresh(ctx context.Context, token string) (string, error) {
	var userID string
	var revoked *time.Time
	var expires time.Time
	err := r.pool.QueryRow(ctx,
		`SELECT user_id, revoked_at, expires_at FROM refresh_tokens WHERE token_hash=$1`,
		hashToken(token),
	).Scan(&userID, &revoked, &expires)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrInvalidToken
		}
		return "", err
	}
	if revoked != nil || time.Now().After(expires) {
		return "", ErrInvalidToken
	}
	if _, err := r.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at=now() WHERE token_hash=$1`, hashToken(token),
	); err != nil {
		return "", err
	}
	return userID, nil
}

func (r *tokenRepo) revokeAllForUser(ctx context.Context, userID string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, userID)
	return err
}

func (r *tokenRepo) createVerify(ctx context.Context, userID, token string, expires time.Time) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO email_verification_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)`, userID, hashToken(token), expires)
	return err
}

func (r *tokenRepo) consumeVerify(ctx context.Context, token string) (string, error) {
	var userID string
	var consumed *time.Time
	var expires time.Time
	err := r.pool.QueryRow(ctx,
		`SELECT user_id, consumed_at, expires_at FROM email_verification_tokens WHERE token_hash=$1`,
		hashToken(token),
	).Scan(&userID, &consumed, &expires)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrInvalidToken
		}
		return "", err
	}
	if consumed != nil || time.Now().After(expires) {
		return "", ErrInvalidToken
	}
	_, err = r.pool.Exec(ctx,
		`UPDATE email_verification_tokens SET consumed_at=now() WHERE token_hash=$1`, hashToken(token))
	return userID, err
}

func (r *tokenRepo) createReset(ctx context.Context, userID, token string, expires time.Time) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO password_reset_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)`, userID, hashToken(token), expires)
	return err
}

func (r *tokenRepo) consumeReset(ctx context.Context, token string) (string, error) {
	var userID string
	var consumed *time.Time
	var expires time.Time
	err := r.pool.QueryRow(ctx,
		`SELECT user_id, consumed_at, expires_at FROM password_reset_tokens WHERE token_hash=$1`,
		hashToken(token),
	).Scan(&userID, &consumed, &expires)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrInvalidToken
		}
		return "", err
	}
	if consumed != nil || time.Now().After(expires) {
		return "", ErrInvalidToken
	}
	_, err = r.pool.Exec(ctx,
		`UPDATE password_reset_tokens SET consumed_at=now() WHERE token_hash=$1`, hashToken(token))
	return userID, err
}

// ensure httpx is referenced so imports remain honest in this file
var _ = httpx.ErrNotFound
