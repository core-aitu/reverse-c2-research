ALTER TABLE app_agent_identities
    ADD COLUMN session_state text NOT NULL DEFAULT 'pending',
    ADD COLUMN nickname text NOT NULL DEFAULT '',
    ADD COLUMN notes text NOT NULL DEFAULT '',
    ADD COLUMN terminated_at timestamptz,
    ADD COLUMN terminated_by text NOT NULL DEFAULT '';

ALTER TABLE app_agent_identities
    ADD CONSTRAINT app_agent_identities_session_state_check
        CHECK (session_state IN ('pending', 'active', 'terminated')),
    ADD CONSTRAINT app_agent_identities_nickname_length_check
        CHECK (char_length(nickname) <= 128),
    ADD CONSTRAINT app_agent_identities_notes_length_check
        CHECK (char_length(notes) <= 4096),
    ADD CONSTRAINT app_agent_identities_termination_check
        CHECK (
            (session_state <> 'terminated' AND terminated_at IS NULL AND terminated_by = '')
            OR
            (session_state = 'terminated' AND terminated_at IS NOT NULL AND terminated_by <> '')
        );

UPDATE app_agent_identities
SET session_state = CASE
        WHEN revoked_at IS NOT NULL OR enabled = false THEN 'terminated'
        WHEN last_sequence > 0 THEN 'active'
        ELSE 'pending'
    END,
    terminated_at = CASE
        WHEN revoked_at IS NOT NULL OR enabled = false THEN COALESCE(revoked_at, now())
        ELSE NULL
    END,
    terminated_by = CASE
        WHEN revoked_at IS NOT NULL OR enabled = false THEN 'migration'
        ELSE ''
    END;

ALTER TABLE app_agent_identities
    ALTER COLUMN last_checkin DROP NOT NULL,
    ALTER COLUMN last_checkin DROP DEFAULT;

UPDATE app_agent_identities
SET last_checkin = NULL
WHERE last_sequence = 0;

CREATE INDEX app_agent_identities_session_list_idx
    ON app_agent_identities(session_state, last_checkin DESC NULLS LAST, first_seen DESC);

DROP TABLE IF EXISTS app_agent_tasks;
DROP TABLE IF EXISTS app_agent_sessions;
