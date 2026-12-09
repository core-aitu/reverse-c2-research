ALTER TABLE app_agent_identities
    ADD COLUMN deleted_at timestamptz,
    ADD COLUMN deleted_by text NOT NULL DEFAULT '' CHECK (char_length(deleted_by) <= 128),
    ADD CONSTRAINT app_agent_identities_delete_check
        CHECK (
            (deleted_at IS NULL AND deleted_by = '')
            OR
            (deleted_at IS NOT NULL AND deleted_by <> '' AND session_state = 'terminated')
        );

CREATE INDEX app_agent_identities_active_list_idx
    ON app_agent_identities(session_state, last_checkin DESC NULLS LAST, first_seen DESC)
    WHERE deleted_at IS NULL;
