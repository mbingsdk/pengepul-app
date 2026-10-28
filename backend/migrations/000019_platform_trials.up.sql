-- Trial facts never grant operational access or alter lifecycle/cutovers.
CREATE TABLE platform_trial_grants (
 id UUID PRIMARY KEY,
 principal_id UUID NOT NULL REFERENCES platform_approval_principals(id),
 scope TEXT NOT NULL CHECK (scope='platform.trials.start'),
 token_hash BYTEA NOT NULL UNIQUE CHECK (octet_length(token_hash)=32),
 issued_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 expires_at TIMESTAMPTZ NOT NULL,
 revoked_at TIMESTAMPTZ,
 UNIQUE(id,principal_id),
 CHECK (expires_at>issued_at AND expires_at<=issued_at+interval '8 hours'),
 CHECK (revoked_at IS NULL OR revoked_at>=issued_at)
);
CREATE TABLE platform_trial_events (
 business_id UUID PRIMARY KEY REFERENCES businesses(id),
 operation_id UUID NOT NULL UNIQUE,
 principal_id UUID NOT NULL,
 grant_id UUID NOT NULL,
 kind TEXT NOT NULL CHECK (kind='STARTED'),
 duration_days SMALLINT NOT NULL CHECK (duration_days BETWEEN 1 AND 90),
 reason TEXT NOT NULL CHECK (reason=trim(reason) AND length(reason) BETWEEN 1 AND 500 AND reason !~ '[[:cntrl:]]'),
 request_hash BYTEA NOT NULL CHECK (octet_length(request_hash)=32),
 started_at TIMESTAMPTZ NOT NULL,
 ends_at TIMESTAMPTZ NOT NULL,
 UNIQUE(operation_id,business_id),
 FOREIGN KEY(grant_id,principal_id) REFERENCES platform_trial_grants(id,principal_id),
 CHECK (ends_at=started_at+duration_days*interval '24 hours')
);
CREATE TABLE platform_trial_audit (
 id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 action TEXT NOT NULL CHECK (action IN ('grant.issue','grant.revoke','trial.start','trial.read','receipt.read')),
 business_id UUID REFERENCES businesses(id),
 principal_id UUID REFERENCES platform_approval_principals(id),
 grant_id UUID REFERENCES platform_trial_grants(id),
 directory_grant_id UUID REFERENCES platform_operator_grants(id),
 operation_id UUID,
 recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 reference TEXT NOT NULL CHECK (length(trim(reference)) BETWEEN 1 AND 500),
 FOREIGN KEY(operation_id,business_id) REFERENCES platform_trial_events(operation_id,business_id),
 CHECK ((action='trial.read' AND directory_grant_id IS NOT NULL AND business_id IS NOT NULL AND grant_id IS NULL AND principal_id IS NULL AND operation_id IS NULL)
 OR (action IN ('grant.issue','grant.revoke') AND grant_id IS NOT NULL AND principal_id IS NOT NULL AND directory_grant_id IS NULL AND business_id IS NULL AND operation_id IS NULL)
 OR (action IN ('trial.start','receipt.read') AND grant_id IS NOT NULL AND principal_id IS NOT NULL AND directory_grant_id IS NULL AND business_id IS NOT NULL AND operation_id IS NOT NULL))
);
CREATE UNIQUE INDEX trial_start_audit_once ON platform_trial_audit(operation_id) WHERE action='trial.start';
CREATE INDEX trial_audit_business ON platform_trial_audit(business_id,id);

CREATE FUNCTION platform_trial_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_TABLE_NAME='platform_trial_grants' AND TG_OP='UPDATE' THEN
  IF (to_jsonb(NEW)-'revoked_at')=(to_jsonb(OLD)-'revoked_at') AND OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL THEN RETURN NEW; END IF;
 END IF;
 RAISE EXCEPTION 'trial evidence is immutable' USING ERRCODE='23514';
END $$;
DO $$ DECLARE relation TEXT; BEGIN
 FOREACH relation IN ARRAY ARRAY['platform_trial_grants','platform_trial_events','platform_trial_audit'] LOOP
  EXECUTE format('CREATE TRIGGER trial_immutable BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION platform_trial_immutable()',relation);
  EXECUTE format('CREATE TRIGGER trial_no_truncate BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION platform_trial_immutable()',relation);
 END LOOP;
END $$;

CREATE FUNCTION platform_trial_start_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE g platform_trial_grants%ROWTYPE;
BEGIN
 SELECT * INTO STRICT g FROM platform_trial_grants WHERE id=NEW.grant_id FOR SHARE;
 IF g.principal_id<>NEW.principal_id OR g.scope<>'platform.trials.start' OR g.revoked_at IS NOT NULL OR g.expires_at<=clock_timestamp() THEN
  RAISE EXCEPTION 'invalid trial authority' USING ERRCODE='23514';
 END IF;
 PERFORM id FROM businesses WHERE id=NEW.business_id FOR UPDATE;
 NEW.started_at:=clock_timestamp();
 NEW.ends_at:=NEW.started_at+NEW.duration_days*interval '24 hours';
 RETURN NEW;
END $$;
CREATE TRIGGER trial_start_guard BEFORE INSERT ON platform_trial_events FOR EACH ROW EXECUTE FUNCTION platform_trial_start_guard();

CREATE FUNCTION platform_trial_complete() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE g platform_trial_grants%ROWTYPE;
BEGIN
 SELECT * INTO STRICT g FROM platform_trial_grants WHERE id=NEW.grant_id FOR SHARE;
 IF g.revoked_at IS NOT NULL OR g.expires_at<=clock_timestamp() OR NOT EXISTS(
 SELECT 1 FROM platform_trial_audit WHERE action='trial.start' AND business_id=NEW.business_id AND operation_id=NEW.operation_id AND principal_id=NEW.principal_id AND grant_id=NEW.grant_id) THEN
  RAISE EXCEPTION 'trial completion lacks live authority or audit' USING ERRCODE='23514';
 END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER trial_complete AFTER INSERT ON platform_trial_events DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION platform_trial_complete();
