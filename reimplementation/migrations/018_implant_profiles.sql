CREATE TABLE app_object_gc_queue (
    object_key text PRIMARY KEY,
    queued_at timestamptz NOT NULL DEFAULT now(),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    last_error text NOT NULL DEFAULT ''
);

INSERT INTO app_object_gc_queue(object_key)
SELECT DISTINCT o.object_key
FROM app_beacon_releases r
JOIN app_objects o ON o.id IN (r.object_id, r.sbom_object_id, r.checksums_object_id, r.signature_object_id)
WHERE NOT (r.version = '7.0.0-lab' AND r.os = 'windows' AND r.architecture = 'amd64')
ON CONFLICT DO NOTHING;

DELETE FROM app_beacon_builds;
DELETE FROM app_beacon_releases
WHERE NOT (version = '7.0.0-lab' AND os = 'windows' AND architecture = 'amd64');

DELETE FROM app_objects o
USING app_object_gc_queue q
WHERE o.object_key = q.object_key
  AND o.kind IN ('beacon-release', 'beacon-sbom', 'beacon-checksums', 'beacon-signature');

DELETE FROM app_pipeline_definitions WHERE id = 'windows-direct';

DROP TABLE app_beacon_builds;

ALTER TABLE app_beacon_releases
    ADD CONSTRAINT app_beacon_releases_single_target_check
    CHECK (version = '7.0.0-lab' AND os = 'windows' AND architecture = 'amd64');

CREATE TABLE app_implant_profiles (
    id text PRIMARY KEY,
    name text NOT NULL CHECK (char_length(name) BETWEEN 3 AND 64),
    listener_prefix text NOT NULL REFERENCES listener(prefix) ON UPDATE CASCADE ON DELETE RESTRICT,
    callback_interval_ms bigint NOT NULL CHECK (callback_interval_ms BETWEEN 1000 AND 86400000),
    jitter_ms bigint NOT NULL CHECK (jitter_ms >= 0 AND jitter_ms * 2 <= callback_interval_ms),
    expires_at timestamptz,
    created_by text NOT NULL CHECK (char_length(created_by) BETWEEN 1 AND 128),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz,
    UNIQUE NULLS NOT DISTINCT (name, deleted_at)
);

CREATE INDEX app_implant_profiles_list_idx
    ON app_implant_profiles(updated_at DESC, id) WHERE deleted_at IS NULL;

CREATE TABLE app_beacon_builds (
    id text PRIMARY KEY,
    implant_id text NOT NULL REFERENCES app_implant_profiles(id) ON DELETE RESTRICT,
    release_id text NOT NULL REFERENCES app_beacon_releases(id) ON DELETE RESTRICT,
    target text NOT NULL CHECK (target = 'windows-amd64-exe'),
    status text NOT NULL CHECK (status IN ('building', 'ready', 'failed')),
    agent_id text REFERENCES app_agent_identities(id) ON DELETE RESTRICT,
    object_id text REFERENCES app_objects(id) ON DELETE RESTRICT,
    template_sha256 text NOT NULL DEFAULT '' CHECK (template_sha256 = '' OR template_sha256 ~ '^[0-9a-f]{64}$'),
    config_sha256 text NOT NULL DEFAULT '' CHECK (config_sha256 = '' OR config_sha256 ~ '^[0-9a-f]{64}$'),
    output_sha256 text NOT NULL DEFAULT '' CHECK (output_sha256 = '' OR output_sha256 ~ '^[0-9a-f]{64}$'),
    output_size bigint NOT NULL DEFAULT 0 CHECK (output_size >= 0),
    profile_snapshot jsonb NOT NULL,
    manifest jsonb NOT NULL DEFAULT '{}'::jsonb,
    error text NOT NULL DEFAULT '',
    created_by text NOT NULL CHECK (char_length(created_by) BETWEEN 1 AND 128),
    created_at timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz,
    CONSTRAINT app_beacon_builds_terminal_check CHECK (
        (status = 'building' AND completed_at IS NULL AND object_id IS NULL AND agent_id IS NULL)
        OR (status = 'ready' AND completed_at IS NOT NULL AND object_id IS NOT NULL AND agent_id IS NOT NULL
            AND template_sha256 <> '' AND config_sha256 <> '' AND output_sha256 <> '' AND output_size > 0 AND error = '')
        OR (status = 'failed' AND completed_at IS NOT NULL AND object_id IS NULL AND agent_id IS NULL AND error <> '')
    )
);

CREATE INDEX app_beacon_builds_implant_idx
    ON app_beacon_builds(implant_id, created_at DESC, id);
