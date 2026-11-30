ALTER TABLE app_certificates
    ADD COLUMN certificate_pem bytea,
    ADD COLUMN private_key_pem bytea,
    ADD COLUMN fingerprint_sha256 text NOT NULL DEFAULT '';

ALTER TABLE listener
    ADD COLUMN created_at timestamptz NOT NULL DEFAULT now(),
    ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now();

DELETE FROM app_pipeline_definitions WHERE id = 'fixture-safe-transform';

INSERT INTO app_pipeline_definitions(id, name, description, definition, enabled)
VALUES (
    'windows-direct',
    'Windows direct executable',
    'Produces a runnable PE and embeds the selected listener configuration.',
    '{"version":2,"steps":[]}'::jsonb,
    true
)
ON CONFLICT (id) DO UPDATE SET
    name = excluded.name,
    description = excluded.description,
    definition = excluded.definition,
    enabled = true,
    updated_at = now();
