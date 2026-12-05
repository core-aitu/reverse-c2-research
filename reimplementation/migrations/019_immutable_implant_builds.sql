CREATE FUNCTION app_guard_immutable_beacon_build() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' OR OLD.status <> 'building' THEN
        RAISE EXCEPTION 'implant build records are immutable after completion';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER app_beacon_builds_immutable
BEFORE UPDATE OR DELETE ON app_beacon_builds
FOR EACH ROW EXECUTE FUNCTION app_guard_immutable_beacon_build();
