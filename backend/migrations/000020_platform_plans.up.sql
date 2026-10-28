-- Global platform catalog; no tenant subscription, price seeds or enforcement.
CREATE FUNCTION platform_plan_limit_valid(j JSONB) RETURNS BOOLEAN LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE v TEXT; BEGIN
 IF j IS NULL OR jsonb_typeof(j)<>'object' OR NOT j ?& ARRAY['mode','value'] OR j-ARRAY['mode','value']<>'{}'::jsonb OR jsonb_typeof(j->'mode')<>'string' THEN RETURN false; END IF;
 IF j->>'mode' IN ('UNSPECIFIED','UNLIMITED') THEN RETURN j->'value'='null'::jsonb; END IF;
 IF j->>'mode'<>'CAPPED' OR jsonb_typeof(j->'value')<>'string' THEN RETURN false; END IF;
 v:=j->>'value'; IF v !~ '^(0|[1-9][0-9]{0,18})$' THEN RETURN false; END IF;
 RETURN v::numeric<=9223372036854775807;
END $$;
CREATE FUNCTION platform_plan_entitlements_valid(j JSONB) RETURNS BOOLEAN LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE entry JSONB; seen TEXT[]; BEGIN
 IF j IS NULL OR jsonb_typeof(j)<>'object' OR NOT j ?& ARRAY['features','users','devices','usage'] OR j-ARRAY['features','users','devices','usage']<>'{}'::jsonb THEN RETURN false; END IF;
 IF NOT platform_plan_limit_valid(j->'users') OR NOT platform_plan_limit_valid(j->'devices') OR jsonb_typeof(j->'features')<>'array' OR jsonb_typeof(j->'usage')<>'array' THEN RETURN false; END IF;
 IF jsonb_array_length(j->'features')>64 OR jsonb_array_length(j->'usage')>64 THEN RETURN false; END IF;
 seen:=ARRAY[]::TEXT[];
 FOR entry IN SELECT value FROM jsonb_array_elements(j->'features') LOOP
  IF jsonb_typeof(entry)<>'object' OR NOT entry ?& ARRAY['code','available'] OR entry-ARRAY['code','available']<>'{}'::jsonb OR jsonb_typeof(entry->'code')<>'string' OR entry->>'code' !~ '^[a-z][a-z0-9_]{0,63}$' OR jsonb_typeof(entry->'available')<>'boolean' OR entry->>'code'=ANY(seen) THEN RETURN false; END IF;
  seen:=array_append(seen,entry->>'code');
 END LOOP;
 seen:=ARRAY[]::TEXT[];
 FOR entry IN SELECT value FROM jsonb_array_elements(j->'usage') LOOP
  IF jsonb_typeof(entry)<>'object' OR NOT entry ?& ARRAY['code','unit','window','limit'] OR entry-ARRAY['code','unit','window','limit']<>'{}'::jsonb OR jsonb_typeof(entry->'code')<>'string' OR entry->>'code' !~ '^[a-z][a-z0-9_]{0,63}$' OR jsonb_typeof(entry->'unit')<>'string' OR jsonb_typeof(entry->'window')<>'string' OR entry->>'unit' NOT IN ('GRAM','BYTE','OPERATION') OR entry->>'window' NOT IN ('PER_PERIOD','LIFETIME') OR NOT platform_plan_limit_valid(entry->'limit') OR entry->>'code'=ANY(seen) THEN RETURN false; END IF;
  seen:=array_append(seen,entry->>'code');
 END LOOP;
 RETURN true;
END $$;
CREATE TABLE platform_plan_grants (
 id UUID PRIMARY KEY,principal_id UUID NOT NULL REFERENCES platform_approval_principals(id),
 scope TEXT NOT NULL CHECK(scope IN ('platform.plans.read','platform.plans.write')),
 token_hash BYTEA NOT NULL UNIQUE CHECK(octet_length(token_hash)=32),
 issued_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),expires_at TIMESTAMPTZ NOT NULL,revoked_at TIMESTAMPTZ,
 UNIQUE(id,principal_id,scope),CHECK(expires_at>issued_at AND expires_at<=issued_at+interval '8 hours'),CHECK(revoked_at IS NULL OR revoked_at>=issued_at)
);
CREATE TABLE platform_plans (
 id UUID PRIMARY KEY, code TEXT NOT NULL UNIQUE CHECK(code ~ '^[a-z][a-z0-9_]{0,63}$'),
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),UNIQUE(id,code)
);
CREATE TABLE platform_plan_versions (
 plan_id UUID NOT NULL,version BIGINT NOT NULL CHECK(version>0),previous_version BIGINT NOT NULL CHECK(previous_version>=0),
 operation_id UUID NOT NULL UNIQUE,principal_id UUID NOT NULL,grant_id UUID NOT NULL,scope TEXT NOT NULL CHECK(scope='platform.plans.write'),
 code TEXT NOT NULL,name TEXT NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 120 AND name=trim(name) AND name !~ '[[:cntrl:]]'),description TEXT NOT NULL CHECK(octet_length(description)<=2000),
 period_unit TEXT,period_count INTEGER,price_rupiah BIGINT CHECK(price_rupiah>=0),
 status TEXT NOT NULL CHECK(status IN ('DRAFT','PUBLISHED','ARCHIVED')),
 entitlements JSONB NOT NULL CHECK(platform_plan_entitlements_valid(entitlements)),
 reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500 AND reason=trim(reason) AND reason !~ '[[:cntrl:]]'),
 request_hash BYTEA NOT NULL CHECK(octet_length(request_hash)=32),snapshot_hash BYTEA NOT NULL CHECK(octet_length(snapshot_hash)=32),
 recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(plan_id,version),UNIQUE(operation_id,plan_id),FOREIGN KEY(plan_id,code) REFERENCES platform_plans(id,code),
 FOREIGN KEY(grant_id,principal_id,scope) REFERENCES platform_plan_grants(id,principal_id,scope),
 CHECK(version::numeric=previous_version::numeric+1),
 CHECK((period_unit IS NULL AND period_count IS NULL) OR (period_unit IS NOT NULL AND period_count IS NOT NULL AND period_unit IN ('DAYS','MONTHS') AND period_count>0)),
 CONSTRAINT platform_plan_publication_gate CHECK(status='DRAFT')
);
CREATE TABLE platform_plan_audit (
 id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,action TEXT NOT NULL CHECK(action IN ('grant.issue','grant.revoke','plan.read','plan.save','receipt.read')),
 principal_id UUID NOT NULL,grant_id UUID NOT NULL,scope TEXT NOT NULL,plan_id UUID REFERENCES platform_plans(id),operation_id UUID,
 recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),reference TEXT NOT NULL CHECK(length(trim(reference)) BETWEEN 1 AND 500),
 FOREIGN KEY(grant_id,principal_id,scope) REFERENCES platform_plan_grants(id,principal_id,scope),
 FOREIGN KEY(operation_id,plan_id) REFERENCES platform_plan_versions(operation_id,plan_id),
 CHECK((action IN ('grant.issue','grant.revoke') AND plan_id IS NULL AND operation_id IS NULL) OR (action='plan.read' AND operation_id IS NULL AND scope='platform.plans.read') OR (action IN ('plan.save','receipt.read') AND plan_id IS NOT NULL AND operation_id IS NOT NULL AND scope='platform.plans.write'))
);
CREATE UNIQUE INDEX plan_save_once ON platform_plan_audit(operation_id) WHERE action='plan.save';
CREATE FUNCTION platform_plan_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF TG_TABLE_NAME='platform_plan_grants' AND TG_OP='UPDATE' THEN
  IF (to_jsonb(NEW)-'revoked_at')=(to_jsonb(OLD)-'revoked_at') AND OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL THEN RETURN NEW; END IF;
 END IF;
 RAISE EXCEPTION 'plan history is immutable' USING ERRCODE='23514';
END $$;
DO $$ DECLARE relation TEXT; BEGIN
 FOREACH relation IN ARRAY ARRAY['platform_plan_grants','platform_plans','platform_plan_versions','platform_plan_audit'] LOOP
  EXECUTE format('CREATE TRIGGER plan_immutable BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION platform_plan_immutable()',relation);
  EXECUTE format('CREATE TRIGGER plan_no_truncate BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION platform_plan_immutable()',relation);
 END LOOP;
END $$;
CREATE FUNCTION platform_plan_version_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE g platform_plan_grants%ROWTYPE; latest BIGINT; BEGIN
 SELECT * INTO STRICT g FROM platform_plan_grants WHERE id=NEW.grant_id FOR SHARE;
 IF g.principal_id<>NEW.principal_id OR g.scope<>'platform.plans.write' OR g.revoked_at IS NOT NULL OR g.expires_at<=clock_timestamp() THEN RAISE EXCEPTION 'invalid plan authority' USING ERRCODE='23514'; END IF;
 PERFORM id FROM platform_plans WHERE id=NEW.plan_id FOR UPDATE;
 SELECT coalesce(max(version),0) INTO latest FROM platform_plan_versions WHERE plan_id=NEW.plan_id;
 IF NEW.previous_version<>latest THEN RAISE EXCEPTION 'stale plan version' USING ERRCODE='23514'; END IF;
 NEW.recorded_at:=clock_timestamp();RETURN NEW;
END $$;
CREATE TRIGGER plan_version_guard BEFORE INSERT ON platform_plan_versions FOR EACH ROW EXECUTE FUNCTION platform_plan_version_guard();
CREATE FUNCTION platform_plan_complete() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE g platform_plan_grants%ROWTYPE; BEGIN
 SELECT * INTO STRICT g FROM platform_plan_grants WHERE id=NEW.grant_id FOR SHARE;
 IF g.revoked_at IS NOT NULL OR g.expires_at<=clock_timestamp() OR NOT EXISTS(SELECT 1 FROM platform_plan_audit WHERE action='plan.save' AND operation_id=NEW.operation_id AND plan_id=NEW.plan_id AND principal_id=NEW.principal_id AND grant_id=NEW.grant_id) THEN RAISE EXCEPTION 'incomplete plan operation' USING ERRCODE='23514'; END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER plan_complete AFTER INSERT ON platform_plan_versions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION platform_plan_complete();
CREATE FUNCTION platform_plan_identity_complete() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM platform_plan_versions WHERE plan_id=NEW.id AND version=1) THEN RAISE EXCEPTION 'plan identity lacks first version' USING ERRCODE='23514'; END IF;RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER plan_identity_complete AFTER INSERT ON platform_plans DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION platform_plan_identity_complete();
