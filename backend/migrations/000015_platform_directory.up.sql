-- Platform credentials are deliberately unrelated to tenant users/devices/grants.
CREATE TABLE platform_operator_grants (
    id UUID PRIMARY KEY,
    operator_id UUID NOT NULL,
    operator_reference TEXT NOT NULL CHECK (length(trim(operator_reference)) BETWEEN 1 AND 200),
    token_hash BYTEA NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    role TEXT NOT NULL CHECK (role = 'PLATFORM_ADMIN'),
    scope TEXT NOT NULL CHECK (scope = 'platform.tenants.read'),
    issued_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    CHECK (expires_at > issued_at AND expires_at <= issued_at + interval '8 hours'),
    CHECK (revoked_at IS NULL OR revoked_at >= issued_at)
);

CREATE TABLE platform_directory_audit (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    grant_id UUID NOT NULL REFERENCES platform_operator_grants(id),
    action TEXT NOT NULL CHECK (action IN ('issue', 'revoke', 'directory.read')),
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    operator_reference TEXT NOT NULL CHECK (length(trim(operator_reference)) BETWEEN 1 AND 200),
    approval_reference TEXT NOT NULL CHECK (length(trim(approval_reference)) BETWEEN 1 AND 500),
    reason TEXT NOT NULL CHECK (length(trim(reason)) BETWEEN 1 AND 500)
);

CREATE FUNCTION platform_directory_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_TABLE_NAME = 'platform_operator_grants' AND TG_OP = 'UPDATE' THEN
        IF (to_jsonb(NEW) - 'revoked_at') = (to_jsonb(OLD) - 'revoked_at')
           AND OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL THEN
            RETURN NEW;
        END IF;
    END IF;
    RAISE EXCEPTION 'platform authorization history is immutable' USING ERRCODE = '23514';
END $$;
CREATE TRIGGER platform_grant_immutable BEFORE UPDATE OR DELETE ON platform_operator_grants
    FOR EACH ROW EXECUTE FUNCTION platform_directory_immutable();
CREATE TRIGGER platform_audit_immutable BEFORE UPDATE OR DELETE ON platform_directory_audit
    FOR EACH ROW EXECUTE FUNCTION platform_directory_immutable();
CREATE TRIGGER platform_grant_no_truncate BEFORE TRUNCATE ON platform_operator_grants
    FOR EACH STATEMENT EXECUTE FUNCTION platform_directory_immutable();
CREATE TRIGGER platform_audit_no_truncate BEFORE TRUNCATE ON platform_directory_audit
    FOR EACH STATEMENT EXECUTE FUNCTION platform_directory_immutable();
