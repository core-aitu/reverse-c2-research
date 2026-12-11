INSERT INTO app_settings(key, value) VALUES
    ('telemetry.enabled', 'false'),
    ('telemetry.consentAnswered', 'false')
ON CONFLICT (key) DO NOTHING;
