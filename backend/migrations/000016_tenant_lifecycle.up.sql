-- A recorded baseline, not approval to operate or activation of any module.
CREATE TABLE tenant_lifecycle_events (
    business_id UUID NOT NULL REFERENCES businesses(id),
    revision BIGINT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('UNSET', 'ACTIVE', 'SUSPENDED', 'CLOSED')),
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    origin TEXT NOT NULL CHECK (origin IN ('MIGRATION_000016', 'BUSINESS_CREATED')),
    PRIMARY KEY (business_id, revision),
    -- M2 deliberately cannot record a transition. A reviewed future migration
    -- must replace this constraint together with authorization and audit rules.
    CONSTRAINT tenant_lifecycle_baseline_only CHECK (revision = 1 AND status = 'UNSET')
);

CREATE FUNCTION tenant_lifecycle_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'tenant lifecycle events are immutable' USING ERRCODE = '23514';
END $$;
CREATE TRIGGER tenant_lifecycle_no_mutation BEFORE UPDATE OR DELETE ON tenant_lifecycle_events
    FOR EACH ROW EXECUTE FUNCTION tenant_lifecycle_immutable();
CREATE TRIGGER tenant_lifecycle_no_truncate BEFORE TRUNCATE ON tenant_lifecycle_events
    FOR EACH STATEMENT EXECUTE FUNCTION tenant_lifecycle_immutable();

-- Serializes baseline backfill and new-business initialization during migration.
LOCK TABLE businesses IN SHARE ROW EXCLUSIVE MODE;
INSERT INTO tenant_lifecycle_events(business_id,revision,status,origin)
    SELECT id,1,'UNSET','MIGRATION_000016' FROM businesses;

CREATE FUNCTION initialize_tenant_lifecycle() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO tenant_lifecycle_events(business_id,revision,status,origin)
        VALUES(NEW.id,1,'UNSET','BUSINESS_CREATED');
    RETURN NEW;
END $$;
CREATE TRIGGER business_lifecycle_initialization AFTER INSERT ON businesses
    FOR EACH ROW EXECUTE FUNCTION initialize_tenant_lifecycle();
