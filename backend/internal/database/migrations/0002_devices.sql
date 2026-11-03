-- 0002_devices.sql

CREATE TABLE IF NOT EXISTS devices (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id  UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    device_code      TEXT NOT NULL UNIQUE,
    device_name      TEXT NOT NULL,
    platform         TEXT NOT NULL,
    platform_version TEXT,
    agent_version    TEXT,
    status           TEXT NOT NULL DEFAULT 'offline',
    last_seen_at     TIMESTAMPTZ,
    enrolled_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at       TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS devices_org_idx ON devices(organization_id);
CREATE INDEX IF NOT EXISTS devices_code_idx ON devices(device_code);

CREATE TABLE IF NOT EXISTS device_keys (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    device_id     UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    public_key    TEXT NOT NULL,
    key_algorithm TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at    TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS device_keys_device_idx ON device_keys(device_id);