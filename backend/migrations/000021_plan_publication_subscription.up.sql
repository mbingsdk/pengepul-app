-- Publication is separate immutable evidence; M7 draft/receipt rows stay intact.
ALTER TABLE platform_plan_versions ADD CONSTRAINT plan_snapshot_identity UNIQUE(plan_id,version,snapshot_hash);
CREATE FUNCTION platform_commercial_valid(p platform_plan_versions,zero_confirmed BOOLEAN) RETURNS BOOLEAN LANGUAGE plpgsql IMMUTABLE AS $$ BEGIN
 IF p.price_rupiah IS NULL OR p.period_unit IS NULL OR p.period_count IS NULL OR (p.price_rupiah=0 AND NOT zero_confirmed)
 OR NOT ((p.period_unit='DAYS' AND p.period_count BETWEEN 1 AND 3660) OR (p.period_unit='MONTHS' AND p.period_count BETWEEN 1 AND 120))
 OR p.entitlements->'users'->>'mode'='UNSPECIFIED' OR p.entitlements->'devices'->>'mode'='UNSPECIFIED'
 OR jsonb_array_length(p.entitlements->'features')=0 OR EXISTS(SELECT 1 FROM jsonb_array_elements(p.entitlements->'usage') u WHERE u->'limit'->>'mode'='UNSPECIFIED') THEN RETURN false; END IF;
 RETURN platform_plan_entitlements_valid(p.entitlements);
END $$;
CREATE FUNCTION platform_subscription_end(started TIMESTAMPTZ,unit TEXT,quantity INTEGER) RETURNS TIMESTAMPTZ LANGUAGE plpgsql IMMUTABLE AS $$ BEGIN
 IF unit='DAYS' AND quantity BETWEEN 1 AND 3660 THEN RETURN started+quantity*interval '24 hours'; END IF;
 IF unit='MONTHS' AND quantity BETWEEN 1 AND 120 THEN RETURN ((started AT TIME ZONE 'UTC')+make_interval(months=>quantity)) AT TIME ZONE 'UTC'; END IF;
 RAISE EXCEPTION 'unsupported subscription period' USING ERRCODE='23514';
END $$;
CREATE TABLE platform_commercial_grants(
 id UUID PRIMARY KEY,principal_id UUID NOT NULL REFERENCES platform_approval_principals(id),scope TEXT NOT NULL CHECK(scope IN ('platform.plan_publication.propose','platform.plan_publication.approve','platform.subscriptions.assign')),
 token_hash BYTEA NOT NULL UNIQUE CHECK(octet_length(token_hash)=32),issued_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),expires_at TIMESTAMPTZ NOT NULL,revoked_at TIMESTAMPTZ,
 UNIQUE(id,principal_id,scope),CHECK(expires_at>issued_at AND expires_at<=issued_at+interval '8 hours'),CHECK(revoked_at IS NULL OR revoked_at>=issued_at)
);
CREATE TABLE platform_commercial_operations(
 operation_id UUID PRIMARY KEY,kind TEXT NOT NULL CHECK(kind IN ('PROPOSE','PUBLISH','ASSIGN')),principal_id UUID NOT NULL,grant_id UUID NOT NULL,scope TEXT NOT NULL,
 plan_id UUID NOT NULL,version BIGINT NOT NULL,snapshot_hash BYTEA NOT NULL,business_id UUID REFERENCES businesses(id),request_hash BYTEA NOT NULL CHECK(octet_length(request_hash)=32),recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(operation_id,plan_id,version),UNIQUE(operation_id,business_id),
 FOREIGN KEY(plan_id,version,snapshot_hash) REFERENCES platform_plan_versions(plan_id,version,snapshot_hash),FOREIGN KEY(grant_id,principal_id,scope) REFERENCES platform_commercial_grants(id,principal_id,scope),
 CHECK((kind='PROPOSE' AND scope='platform.plan_publication.propose' AND business_id IS NULL) OR (kind='PUBLISH' AND scope='platform.plan_publication.approve' AND business_id IS NULL) OR (kind='ASSIGN' AND scope='platform.subscriptions.assign' AND business_id IS NOT NULL))
);
CREATE TABLE platform_plan_publication_proposals(
 operation_id UUID PRIMARY KEY REFERENCES platform_commercial_operations(operation_id),expires_at TIMESTAMPTZ NOT NULL,policy TEXT NOT NULL CHECK(policy='M8_V1'),zero_price_confirmed BOOLEAN NOT NULL,reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500 AND reason !~ '[[:cntrl:]]')
);
CREATE TABLE platform_plan_publications(
 operation_id UUID PRIMARY KEY,proposal_id UUID NOT NULL UNIQUE REFERENCES platform_plan_publication_proposals(operation_id),plan_id UUID NOT NULL,version BIGINT NOT NULL,snapshot_hash BYTEA NOT NULL,
 policy TEXT NOT NULL CHECK(policy='M8_V1'),zero_price_confirmed BOOLEAN NOT NULL,reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500 AND reason !~ '[[:cntrl:]]'),
 UNIQUE(plan_id,version),UNIQUE(operation_id,plan_id,version),FOREIGN KEY(operation_id,plan_id,version) REFERENCES platform_commercial_operations(operation_id,plan_id,version),FOREIGN KEY(plan_id,version,snapshot_hash) REFERENCES platform_plan_versions(plan_id,version,snapshot_hash)
);
CREATE TABLE platform_tenant_subscriptions(
 business_id UUID PRIMARY KEY,operation_id UUID NOT NULL UNIQUE,publication_id UUID NOT NULL,plan_id UUID NOT NULL,version BIGINT NOT NULL,started_at TIMESTAMPTZ NOT NULL,ends_at TIMESTAMPTZ NOT NULL,
 reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500 AND reason !~ '[[:cntrl:]]'),
 FOREIGN KEY(operation_id,business_id) REFERENCES platform_commercial_operations(operation_id,business_id),FOREIGN KEY(operation_id,plan_id,version) REFERENCES platform_commercial_operations(operation_id,plan_id,version),FOREIGN KEY(publication_id,plan_id,version) REFERENCES platform_plan_publications(operation_id,plan_id,version),CHECK(ends_at>started_at)
);
CREATE TABLE platform_commercial_audit(
 id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,action TEXT NOT NULL CHECK(action IN ('grant.issue','grant.revoke','operation.accept','receipt.read','publication.read','subscription.read')),
 commercial_grant_id UUID REFERENCES platform_commercial_grants(id),plan_read_grant_id UUID REFERENCES platform_plan_grants(id),directory_grant_id UUID REFERENCES platform_operator_grants(id),
 principal_id UUID REFERENCES platform_approval_principals(id),operation_id UUID REFERENCES platform_commercial_operations(operation_id),business_id UUID REFERENCES businesses(id),recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),reference TEXT NOT NULL CHECK(length(trim(reference)) BETWEEN 1 AND 500),
 CHECK((action IN ('grant.issue','grant.revoke') AND commercial_grant_id IS NOT NULL AND principal_id IS NOT NULL AND plan_read_grant_id IS NULL AND directory_grant_id IS NULL AND operation_id IS NULL AND business_id IS NULL)
 OR(action IN ('operation.accept','receipt.read') AND commercial_grant_id IS NOT NULL AND principal_id IS NOT NULL AND operation_id IS NOT NULL AND plan_read_grant_id IS NULL AND directory_grant_id IS NULL)
 OR(action='publication.read' AND plan_read_grant_id IS NOT NULL AND commercial_grant_id IS NULL AND directory_grant_id IS NULL AND operation_id IS NULL AND business_id IS NULL)
 OR(action='subscription.read' AND directory_grant_id IS NOT NULL AND business_id IS NOT NULL AND commercial_grant_id IS NULL AND plan_read_grant_id IS NULL AND operation_id IS NULL))
);
CREATE UNIQUE INDEX commercial_accepted_once ON platform_commercial_audit(operation_id) WHERE action='operation.accept';
CREATE INDEX publication_proposal_version ON platform_commercial_operations(plan_id,version,operation_id) WHERE kind='PROPOSE';
CREATE FUNCTION platform_commercial_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF TG_TABLE_NAME='platform_commercial_grants' AND TG_OP='UPDATE' THEN
  IF(to_jsonb(NEW)-'revoked_at')=(to_jsonb(OLD)-'revoked_at') AND OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL THEN RETURN NEW; END IF;
 END IF;
 RAISE EXCEPTION 'commercial evidence is immutable' USING ERRCODE='23514';
END $$;
DO $$ DECLARE relation TEXT; BEGIN
 FOREACH relation IN ARRAY ARRAY['platform_commercial_grants','platform_commercial_operations','platform_plan_publication_proposals','platform_plan_publications','platform_tenant_subscriptions','platform_commercial_audit'] LOOP
 EXECUTE format('CREATE TRIGGER commercial_immutable BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION platform_commercial_immutable()',relation);
 EXECUTE format('CREATE TRIGGER commercial_no_truncate BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION platform_commercial_immutable()',relation);
 END LOOP;
END $$;
CREATE FUNCTION platform_commercial_operation_guard() RETURNS trigger LANGUAGE plpgsql AS $$ DECLARE g platform_commercial_grants%ROWTYPE; BEGIN
 SELECT * INTO STRICT g FROM platform_commercial_grants WHERE id=NEW.grant_id FOR SHARE;
 IF g.principal_id<>NEW.principal_id OR g.scope<>NEW.scope OR g.revoked_at IS NOT NULL OR g.expires_at<=clock_timestamp() THEN RAISE EXCEPTION 'invalid commercial authority' USING ERRCODE='23514'; END IF;
 NEW.recorded_at:=clock_timestamp();RETURN NEW;
END $$;
CREATE TRIGGER commercial_operation_guard BEFORE INSERT ON platform_commercial_operations FOR EACH ROW EXECUTE FUNCTION platform_commercial_operation_guard();
CREATE FUNCTION platform_commercial_evidence_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE o platform_commercial_operations%ROWTYPE;author platform_commercial_operations%ROWTYPE;g platform_commercial_grants%ROWTYPE;p platform_plan_versions%ROWTYPE;proposal platform_plan_publication_proposals%ROWTYPE;pub platform_plan_publications%ROWTYPE; BEGIN
 SELECT * INTO STRICT o FROM platform_commercial_operations WHERE operation_id=NEW.operation_id;
 SELECT * INTO STRICT p FROM platform_plan_versions WHERE plan_id=o.plan_id AND version=o.version;
 IF TG_TABLE_NAME='platform_plan_publication_proposals' THEN
  SELECT * INTO STRICT g FROM platform_commercial_grants WHERE id=o.grant_id FOR SHARE;
  IF o.kind<>'PROPOSE' OR NEW.expires_at<=clock_timestamp() OR NEW.expires_at>g.expires_at OR NOT platform_commercial_valid(p,NEW.zero_price_confirmed) OR EXISTS(SELECT 1 FROM platform_plan_publications WHERE plan_id=p.plan_id AND version=p.version) THEN RAISE EXCEPTION 'invalid publication proposal' USING ERRCODE='23514'; END IF;
 ELSIF TG_TABLE_NAME='platform_plan_publications' THEN
  PERFORM id FROM platform_plans WHERE id=o.plan_id FOR UPDATE;
  SELECT * INTO STRICT proposal FROM platform_plan_publication_proposals WHERE operation_id=NEW.proposal_id FOR UPDATE;
  SELECT * INTO STRICT author FROM platform_commercial_operations WHERE operation_id=NEW.proposal_id;
  SELECT * INTO STRICT g FROM platform_commercial_grants WHERE id=author.grant_id FOR SHARE;
  IF o.kind<>'PUBLISH' OR author.kind<>'PROPOSE' OR author.principal_id=o.principal_id OR author.plan_id<>o.plan_id OR author.version<>o.version OR author.snapshot_hash<>o.snapshot_hash OR NEW.snapshot_hash<>o.snapshot_hash OR g.revoked_at IS NOT NULL OR g.expires_at<=clock_timestamp() OR proposal.expires_at<=clock_timestamp() OR NOT platform_commercial_valid(p,proposal.zero_price_confirmed) OR NOT platform_commercial_valid(p,NEW.zero_price_confirmed) THEN RAISE EXCEPTION 'invalid independent publication' USING ERRCODE='23514'; END IF;
 ELSE
  PERFORM id FROM businesses WHERE id=NEW.business_id FOR UPDATE;
  SELECT * INTO STRICT pub FROM platform_plan_publications WHERE operation_id=NEW.publication_id AND plan_id=o.plan_id AND version=o.version;
  IF o.kind<>'ASSIGN' OR o.business_id<>NEW.business_id OR o.snapshot_hash<>pub.snapshot_hash OR NOT platform_commercial_valid(p,true) THEN RAISE EXCEPTION 'invalid subscription source' USING ERRCODE='23514'; END IF;
  NEW.started_at:=o.recorded_at;NEW.ends_at:=platform_subscription_end(NEW.started_at,p.period_unit,p.period_count);
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER publication_proposal_guard BEFORE INSERT ON platform_plan_publication_proposals FOR EACH ROW EXECUTE FUNCTION platform_commercial_evidence_guard();
CREATE TRIGGER publication_evidence_guard BEFORE INSERT ON platform_plan_publications FOR EACH ROW EXECUTE FUNCTION platform_commercial_evidence_guard();
CREATE TRIGGER subscription_source_guard BEFORE INSERT ON platform_tenant_subscriptions FOR EACH ROW EXECUTE FUNCTION platform_commercial_evidence_guard();
CREATE FUNCTION platform_commercial_complete() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE g platform_commercial_grants%ROWTYPE;proposal platform_plan_publication_proposals%ROWTYPE;author platform_commercial_operations%ROWTYPE; BEGIN
 SELECT * INTO STRICT g FROM platform_commercial_grants WHERE id=NEW.grant_id FOR SHARE;
 IF g.revoked_at IS NOT NULL OR g.expires_at<=clock_timestamp() OR NOT EXISTS(SELECT 1 FROM platform_commercial_audit WHERE action='operation.accept' AND operation_id=NEW.operation_id AND commercial_grant_id=NEW.grant_id AND principal_id=NEW.principal_id AND business_id IS NOT DISTINCT FROM NEW.business_id) THEN RAISE EXCEPTION 'incomplete commercial operation' USING ERRCODE='23514'; END IF;
 IF NEW.kind='PROPOSE' THEN
  SELECT * INTO STRICT proposal FROM platform_plan_publication_proposals WHERE operation_id=NEW.operation_id;
  IF proposal.expires_at<=clock_timestamp() THEN RAISE EXCEPTION 'expired proposal' USING ERRCODE='23514'; END IF;
 ELSIF NEW.kind='PUBLISH' THEN
  SELECT p.* INTO STRICT proposal FROM platform_plan_publication_proposals p JOIN platform_plan_publications v ON v.proposal_id=p.operation_id WHERE v.operation_id=NEW.operation_id;
  SELECT * INTO STRICT author FROM platform_commercial_operations WHERE operation_id=proposal.operation_id;
  SELECT * INTO STRICT g FROM platform_commercial_grants WHERE id=author.grant_id FOR SHARE;
  IF g.revoked_at IS NOT NULL OR g.expires_at<=clock_timestamp() OR proposal.expires_at<=clock_timestamp() THEN RAISE EXCEPTION 'publication source expired' USING ERRCODE='23514'; END IF;
 ELSE
  IF NOT EXISTS(SELECT 1 FROM platform_tenant_subscriptions WHERE operation_id=NEW.operation_id) THEN RAISE EXCEPTION 'missing assignment' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER commercial_complete AFTER INSERT ON platform_commercial_operations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION platform_commercial_complete();
