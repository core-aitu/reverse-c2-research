ALTER TABLE app_implant_profiles
    DROP CONSTRAINT app_implant_profiles_listener_prefix_fkey,
    ALTER COLUMN listener_prefix DROP NOT NULL,
    ADD CONSTRAINT app_implant_profiles_listener_prefix_fkey
        FOREIGN KEY (listener_prefix) REFERENCES listener(prefix)
        ON UPDATE CASCADE ON DELETE SET NULL,
    ADD CONSTRAINT app_implant_profiles_active_listener_check
        CHECK (deleted_at IS NOT NULL OR listener_prefix IS NOT NULL);
