package devices

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remotex/remotex/backend/internal/httpx"
)

type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

func (r *Repo) Create(ctx context.Context, orgID, code, name, platform, pVersion, aVersion string) (*Device, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var d Device
	err = tx.QueryRow(ctx, `
		INSERT INTO devices (organization_id, device_code, device_name, platform, platform_version, agent_version)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, organization_id, device_code, device_name, platform, platform_version, agent_version, status, last_seen_at, enrolled_at, revoked_at`,
		orgID, code, name, platform, pVersion, aVersion,
	).Scan(&d.ID, &d.OrganizationID, &d.DeviceCode, &d.DeviceName, &d.Platform, &d.PlatformVersion, &d.AgentVersion, &d.Status, &d.LastSeenAt, &d.EnrolledAt, &d.RevokedAt)

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, httpx.ErrConflict // Device code collision
		}
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *Repo) AddKey(ctx context.Context, deviceID, publicKey, algorithm string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO device_keys (device_id, public_key, key_algorithm)
		VALUES ($1, $2, $3)`, deviceID, publicKey, algorithm)
	return err
}

func (r *Repo) CheckCodeExists(ctx context.Context, code string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM devices WHERE device_code = $1)`, code).Scan(&exists)
	return exists, err
}

func (r *Repo) GetByID(ctx context.Context, id string) (*Device, error) {
	var d Device
	err := r.pool.QueryRow(ctx, `
		SELECT id, organization_id, device_code, device_name, platform, platform_version, agent_version, status, last_seen_at, enrolled_at, revoked_at
		FROM devices WHERE id = $1`, id,
	).Scan(&d.ID, &d.OrganizationID, &d.DeviceCode, &d.DeviceName, &d.Platform, &d.PlatformVersion, &d.AgentVersion, &d.Status, &d.LastSeenAt, &d.EnrolledAt, &d.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	return &d, err
}

func (r *Repo) GetByCode(ctx context.Context, code string) (*Device, error) {
	var d Device
	err := r.pool.QueryRow(ctx, `
		SELECT id, organization_id, device_code, device_name, platform, platform_version, agent_version, status, last_seen_at, enrolled_at, revoked_at
		FROM devices WHERE device_code = $1`, code,
	).Scan(&d.ID, &d.OrganizationID, &d.DeviceCode, &d.DeviceName, &d.Platform, &d.PlatformVersion, &d.AgentVersion, &d.Status, &d.LastSeenAt, &d.EnrolledAt, &d.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	return &d, err
}

func (r *Repo) ListByOrg(ctx context.Context, orgID string) ([]*Device, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, organization_id, device_code, device_name, platform, platform_version, agent_version, status, last_seen_at, enrolled_at, revoked_at
		FROM devices WHERE organization_id = $1 ORDER BY created_at DESC`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var devices []*Device
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.ID, &d.OrganizationID, &d.DeviceCode, &d.DeviceName, &d.Platform, &d.PlatformVersion, &d.AgentVersion, &d.Status, &d.LastSeenAt, &d.EnrolledAt, &d.RevokedAt); err != nil {
			return nil, err
		}
		devices = append(devices, &d)
	}
	return devices, rows.Err()
}

func (r *Repo) Heartbeat(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE devices SET status = 'online', last_seen_at = now(), updated_at = now() WHERE id = $1 AND revoked_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.ErrNotFound
	}
	return nil
}

func (r *Repo) Revoke(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE devices SET status = 'revoked', revoked_at = now(), updated_at = now() WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.ErrNotFound
	}
	return nil
}
