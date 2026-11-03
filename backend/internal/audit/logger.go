package audit

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Logger struct {
	pool *pgxpool.Pool
	log  *slog.Logger
}

func New(pool *pgxpool.Pool, log *slog.Logger) *Logger {
	return &Logger{pool: pool, log: log}
}

type Event struct {
	OrganizationID string
	ActorUserID    string
	Action         string
	ResourceType   string
	ResourceID     string
	IPAddress      string
	Metadata       map[string]interface{}
}

// Record writes an audit entry. Audit failures are logged but never
// fail the caller's request — the primary operation has already
// happened by the time we reach here.
func (l *Logger) Record(ctx context.Context, e Event) {
	if l == nil || l.pool == nil {
		return
	}
	meta := e.Metadata
	if meta == nil {
		meta = map[string]interface{}{}
	}
	b, _ := json.Marshal(meta)

	_, err := l.pool.Exec(ctx, `
		INSERT INTO audit_logs
			(organization_id, actor_user_id, action, resource_type, resource_id, ip_address, metadata_json)
		VALUES
			(NULLIF($1,'')::uuid, NULLIF($2,'')::uuid, $3, NULLIF($4,''), NULLIF($5,''), NULLIF($6,'')::inet, $7::jsonb)`,
		e.OrganizationID, e.ActorUserID, e.Action, e.ResourceType, e.ResourceID, e.IPAddress, string(b),
	)
	if err != nil {
		l.log.Warn("audit_write_failed", "action", e.Action, "err", err.Error())
	}
}
