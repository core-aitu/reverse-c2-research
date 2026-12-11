CREATE TABLE IF NOT EXISTS app_telemetry_snapshots (
    id bigserial PRIMARY KEY,
    build_id text NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT now(),
    payload jsonb NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_app_telemetry_snapshots_recorded_at
    ON app_telemetry_snapshots (recorded_at DESC);

CREATE TABLE IF NOT EXISTS app_telemetry_beacon_reports (
    agent_id text PRIMARY KEY REFERENCES app_agent_identities(id) ON DELETE CASCADE,
    sequence bigint NOT NULL,
    reported_at timestamptz NOT NULL DEFAULT now(),
    metrics jsonb NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_app_telemetry_beacon_reports_reported_at
    ON app_telemetry_beacon_reports (reported_at DESC);
