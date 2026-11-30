-- Metadata-only certificates cannot terminate TLS and came from the former
-- placeholder catalog. Keep only usable X.509 key pairs.
DELETE FROM app_certificates
WHERE certificate_pem IS NULL OR private_key_pem IS NULL;

-- License management is not part of the operator console. The compatibility
-- route is retained as an explicit 410 response, but no writable state remains.
DROP TABLE IF EXISTS app_license_state;

ALTER TABLE listener
    ADD COLUMN runtime_status text NOT NULL DEFAULT 'starting',
    ADD COLUMN runtime_error text NOT NULL DEFAULT '';
