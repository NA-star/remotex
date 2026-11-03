package orgs

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/remotex/remotex/backend/internal/httpx"
)

type Organization struct {
	ID             string
	Name           string
	Slug           string
	Status         string
	DeploymentType string
	CreatedAt      string
	UpdatedAt      string
}

type Member struct {
	UserID    string
	FullName  string
	Email     string
	RoleName  string
	Status    string
	CreatedAt string
}

type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

func (r *Repo) Create(ctx context.Context, name, slug string) (*Organization, error) {
	var o Organization
	err := r.pool.QueryRow(ctx, `
		INSERT INTO organizations (name, slug) VALUES ($1, $2)
		RETURNING id, name, slug, status, deployment_type,
		          to_char(created_at, 'YYYY-MM-DD"T"HH24:MI:SSOF'),
		          to_char(updated_at, 'YYYY-MM-DD"T"HH24:MI:SSOF')`,
		name, slug).Scan(&o.ID, &o.Name, &o.Slug, &o.Status, &o.DeploymentType, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, httpx.ErrConflict
		}
		return nil, err
	}
	return &o, nil
}

func (r *Repo) ByID(ctx context.Context, id string) (*Organization, error) {
	var o Organization
	err := r.pool.QueryRow(ctx, `
		SELECT id, name, slug, status, deployment_type,
		       to_char(created_at, 'YYYY-MM-DD"T"HH24:MI:SSOF'),
		       to_char(updated_at, 'YYYY-MM-DD"T"HH24:MI:SSOF')
		FROM organizations WHERE id = $1`, id,
	).Scan(&o.ID, &o.Name, &o.Slug, &o.Status, &o.DeploymentType, &o.CreatedAt, &o.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	return &o, err
}

func (r *Repo) UpdateName(ctx context.Context, id, name string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE organizations SET name=$1, updated_at=now() WHERE id=$2`, name, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.ErrNotFound
	}
	return nil
}

func (r *Repo) Delete(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.ErrNotFound
	}
	return nil
}

func (r *Repo) ListForUser(ctx context.Context, userID string) ([]*Organization, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT o.id, o.name, o.slug, o.status, o.deployment_type,
		       to_char(o.created_at, 'YYYY-MM-DD"T"HH24:MI:SSOF'),
		       to_char(o.updated_at, 'YYYY-MM-DD"T"HH24:MI:SSOF')
		FROM organizations o
		JOIN organization_members m ON m.organization_id = o.id
		WHERE m.user_id = $1 AND m.status = 'active'
		ORDER BY o.created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Organization
	for rows.Next() {
		var o Organization
		if err := rows.Scan(&o.ID, &o.Name, &o.Slug, &o.Status, &o.DeploymentType, &o.CreatedAt, &o.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, &o)
	}
	return out, rows.Err()
}

func (r *Repo) AddMember(ctx context.Context, orgID, userID, roleID string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO organization_members (organization_id, user_id, role_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (organization_id, user_id) DO UPDATE SET role_id = EXCLUDED.role_id, updated_at = now()`,
		orgID, userID, roleID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return httpx.ErrConflict
		}
		return err
	}
	return nil
}

func (r *Repo) RemoveMember(ctx context.Context, orgID, userID string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM organization_members WHERE organization_id=$1 AND user_id=$2`, orgID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.ErrNotFound
	}
	return nil
}

func (r *Repo) Members(ctx context.Context, orgID string) ([]*Member, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT m.user_id, u.full_name, u.email, r.name, m.status,
		       to_char(m.created_at, 'YYYY-MM-DD"T"HH24:MI:SSOF')
		FROM organization_members m
		JOIN users u ON u.id = m.user_id
		JOIN roles r ON r.id = m.role_id
		WHERE m.organization_id = $1
		ORDER BY m.created_at ASC`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Member
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.FullName, &m.Email, &m.RoleName, &m.Status, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &m)
	}
	return out, rows.Err()
}

func (r *Repo) RoleIDByName(ctx context.Context, name string) (string, error) {
	var id string
	err := r.pool.QueryRow(ctx, `SELECT id FROM roles WHERE name=$1`, name).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", httpx.ErrNotFound
	}
	return id, err
}

func (r *Repo) MemberRole(ctx context.Context, orgID, userID string) (string, error) {
	var name string
	err := r.pool.QueryRow(ctx, `
		SELECT r.name FROM organization_members m
		JOIN roles r ON r.id = m.role_id
		WHERE m.organization_id=$1 AND m.user_id=$2 AND m.status='active'`,
		orgID, userID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", httpx.ErrForbidden
	}
	return name, err
}
