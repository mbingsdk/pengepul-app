-- Preview authority/audit only. No effective entitlement, counter or tenant gate.
CREATE TABLE platform_entitlement_grants (
 id UUID PRIMARY KEY, principal_id UUID NOT NULL REFERENCES platform_approval_principals(id),
 scope TEXT NOT NULL CHECK(scope='platform.entitlements.read'),
 token_hash BYTEA NOT NULL UNIQUE CHECK(octet_length(token_hash)=32),
 issued_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(), expires_at TIMESTAMPTZ NOT NULL, revoked_at TIMESTAMPTZ,
 UNIQUE(id,principal_id), CHECK(expires_at>issued_at AND expires_at<=issued_at+interval '8 hours'),
 CHECK(revoked_at IS NULL OR revoked_at>=issued_at)
);
CREATE TABLE platform_entitlement_audit (
 id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 action TEXT NOT NULL CHECK(action IN ('grant.issue','grant.revoke','preview.read')),
 principal_id UUID NOT NULL, grant_id UUID NOT NULL, business_id UUID REFERENCES businesses(id),
 recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(), reference TEXT NOT NULL CHECK(length(trim(reference)) BETWEEN 1 AND 500),
 FOREIGN KEY(grant_id,principal_id) REFERENCES platform_entitlement_grants(id,principal_id),
 CHECK((action='preview.read' AND business_id IS NOT NULL) OR (action IN ('grant.issue','grant.revoke') AND business_id IS NULL))
);
CREATE FUNCTION platform_entitlement_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF TG_TABLE_NAME='platform_entitlement_grants' AND TG_OP='UPDATE'
 AND (to_jsonb(NEW)-'revoked_at')=(to_jsonb(OLD)-'revoked_at')
 AND OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL THEN RETURN NEW; END IF;
 RAISE EXCEPTION 'entitlement preview evidence is immutable' USING ERRCODE='23514';
END $$;
DO $$ DECLARE relation TEXT; BEGIN
 FOREACH relation IN ARRAY ARRAY['platform_entitlement_grants','platform_entitlement_audit'] LOOP
 EXECUTE format('CREATE TRIGGER entitlement_immutable BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION platform_entitlement_immutable()',relation);
 EXECUTE format('CREATE TRIGGER entitlement_no_truncate BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION platform_entitlement_immutable()',relation);
 END LOOP;
END $$;
