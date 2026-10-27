-- Approval evidence only: tenant_lifecycle_baseline_only is deliberately untouched.
CREATE TABLE platform_approval_principals (
 id UUID PRIMARY KEY,
 subject TEXT NOT NULL UNIQUE CHECK (length(subject) BETWEEN 1 AND 200 AND subject=lower(trim(subject))),
 display_name TEXT NOT NULL CHECK (length(trim(display_name)) BETWEEN 1 AND 200),
 registered_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 registered_by TEXT NOT NULL CHECK (length(trim(registered_by)) BETWEEN 1 AND 200),
 identity_evidence TEXT NOT NULL CHECK (length(trim(identity_evidence)) BETWEEN 1 AND 500)
);
CREATE TABLE platform_approval_grants (
 id UUID PRIMARY KEY,
 principal_id UUID NOT NULL REFERENCES platform_approval_principals(id),
 scope TEXT NOT NULL CHECK (scope IN ('platform.approvals.propose','platform.approvals.decide')),
 token_hash BYTEA NOT NULL UNIQUE CHECK (octet_length(token_hash)=32),
 issued_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 expires_at TIMESTAMPTZ NOT NULL,
 revoked_at TIMESTAMPTZ,
 UNIQUE(id,principal_id,scope),
 CHECK (expires_at>issued_at AND expires_at<=issued_at+interval '8 hours'),
 CHECK (revoked_at IS NULL OR revoked_at>=issued_at)
);
CREATE TABLE platform_approval_operations (
 operation_id UUID PRIMARY KEY,
 business_id UUID NOT NULL REFERENCES businesses(id),
 principal_id UUID NOT NULL,
 grant_id UUID NOT NULL,
 scope TEXT NOT NULL,
 kind TEXT NOT NULL CHECK (kind IN ('PROPOSE','APPROVE','REJECT')),
 request_hash BYTEA NOT NULL CHECK (octet_length(request_hash)=32),
 recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(operation_id,business_id),
 FOREIGN KEY(grant_id,principal_id,scope) REFERENCES platform_approval_grants(id,principal_id,scope),
 CHECK ((kind='PROPOSE' AND scope='platform.approvals.propose') OR (kind IN ('APPROVE','REJECT') AND scope='platform.approvals.decide'))
);
CREATE TABLE platform_lifecycle_proposals (
 id UUID PRIMARY KEY,
 business_id UUID NOT NULL,
 target_status TEXT NOT NULL CHECK (target_status IN ('ACTIVE','SUSPENDED','CLOSED')),
 expected_revision BIGINT NOT NULL CHECK (expected_revision>0),
 reason TEXT NOT NULL CHECK (length(trim(reason)) BETWEEN 1 AND 500),
 expires_at TIMESTAMPTZ NOT NULL,
 UNIQUE(id,business_id),
 FOREIGN KEY(id,business_id) REFERENCES platform_approval_operations(operation_id,business_id)
);
CREATE TABLE platform_lifecycle_decisions (
 operation_id UUID PRIMARY KEY,
 business_id UUID NOT NULL,
 proposal_id UUID NOT NULL UNIQUE,
 proposal_digest BYTEA NOT NULL CHECK (octet_length(proposal_digest)=32),
 reason TEXT NOT NULL CHECK (length(trim(reason)) BETWEEN 1 AND 500),
 FOREIGN KEY(operation_id,business_id) REFERENCES platform_approval_operations(operation_id,business_id),
 FOREIGN KEY(proposal_id,business_id) REFERENCES platform_lifecycle_proposals(id,business_id)
);
CREATE TABLE platform_approval_audit (
 id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 action TEXT NOT NULL CHECK (action IN ('identity.register','grant.issue','grant.revoke','proposal.read','operation.accept')),
 principal_id UUID NOT NULL REFERENCES platform_approval_principals(id),
 grant_id UUID REFERENCES platform_approval_grants(id),
 business_id UUID REFERENCES businesses(id),
 operation_id UUID UNIQUE,
 recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 reference TEXT NOT NULL CHECK (length(trim(reference)) BETWEEN 1 AND 500),
 FOREIGN KEY(operation_id,business_id) REFERENCES platform_approval_operations(operation_id,business_id),
 CHECK ((action='operation.accept')=(operation_id IS NOT NULL)),
 CHECK (action<>'operation.accept' OR (business_id IS NOT NULL AND grant_id IS NOT NULL)),
 CHECK (action='identity.register' OR grant_id IS NOT NULL)
);
CREATE INDEX platform_proposal_business_idx ON platform_lifecycle_proposals(business_id,id);
CREATE INDEX platform_approval_author_idx ON platform_approval_operations(principal_id,operation_id);

CREATE FUNCTION platform_approval_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_TABLE_NAME='platform_approval_grants' AND TG_OP='UPDATE' THEN
  IF (to_jsonb(NEW)-'revoked_at')=(to_jsonb(OLD)-'revoked_at') AND OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL THEN RETURN NEW; END IF;
 END IF;
 RAISE EXCEPTION 'platform approval evidence is immutable' USING ERRCODE='23514';
END $$;
DO $$ DECLARE relation TEXT; BEGIN
 FOREACH relation IN ARRAY ARRAY['platform_approval_principals','platform_approval_grants','platform_approval_operations','platform_lifecycle_proposals','platform_lifecycle_decisions','platform_approval_audit'] LOOP
  EXECUTE format('CREATE TRIGGER approval_immutable BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION platform_approval_immutable()',relation);
  EXECUTE format('CREATE TRIGGER approval_no_truncate BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION platform_approval_immutable()',relation);
 END LOOP;
END $$;

-- Database guards are independent of handler validation and retain grant locks
-- until commit, so revocation cannot interleave with accepted evidence.
CREATE FUNCTION platform_approval_operation_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE g platform_approval_grants%ROWTYPE;
BEGIN
 SELECT * INTO STRICT g FROM platform_approval_grants WHERE id=NEW.grant_id FOR SHARE;
 IF g.principal_id<>NEW.principal_id OR g.scope<>NEW.scope OR g.revoked_at IS NOT NULL OR g.expires_at<=clock_timestamp() THEN
  RAISE EXCEPTION 'invalid approval authority' USING ERRCODE='23514';
 END IF;
 NEW.recorded_at:=clock_timestamp();
 RETURN NEW;
END $$;
CREATE TRIGGER approval_operation_guard BEFORE INSERT ON platform_approval_operations FOR EACH ROW EXECUTE FUNCTION platform_approval_operation_guard();

CREATE FUNCTION platform_approval_evidence_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE o platform_approval_operations%ROWTYPE; p platform_lifecycle_proposals%ROWTYPE;
 author platform_approval_operations%ROWTYPE; g platform_approval_grants%ROWTYPE; revision BIGINT; status TEXT;
BEGIN
 IF TG_TABLE_NAME='platform_lifecycle_proposals' THEN
  SELECT * INTO STRICT o FROM platform_approval_operations WHERE operation_id=NEW.id;
  IF o.kind<>'PROPOSE' THEN RAISE EXCEPTION 'proposal operation mismatch' USING ERRCODE='23514'; END IF;
  SELECT * INTO STRICT g FROM platform_approval_grants WHERE id=o.grant_id FOR SHARE;
  IF NEW.expires_at<=clock_timestamp() OR NEW.expires_at>g.expires_at THEN RAISE EXCEPTION 'invalid proposal expiry' USING ERRCODE='23514'; END IF;
 ELSE
  SELECT * INTO STRICT p FROM platform_lifecycle_proposals WHERE id=NEW.proposal_id FOR UPDATE;
  SELECT * INTO STRICT author FROM platform_approval_operations WHERE operation_id=p.id;
  SELECT * INTO STRICT o FROM platform_approval_operations WHERE operation_id=NEW.operation_id;
  SELECT * INTO STRICT g FROM platform_approval_grants WHERE id=author.grant_id FOR SHARE;
  IF o.kind NOT IN ('APPROVE','REJECT') OR author.principal_id=o.principal_id OR NEW.proposal_digest<>author.request_hash
     OR p.expires_at<=clock_timestamp() OR g.revoked_at IS NOT NULL OR g.expires_at<=clock_timestamp() THEN
   RAISE EXCEPTION 'invalid independent decision' USING ERRCODE='23514';
  END IF;
 END IF;
 SELECT l.revision,l.status INTO STRICT revision,status FROM tenant_lifecycle_events l WHERE l.business_id=NEW.business_id ORDER BY l.revision DESC LIMIT 1;
 IF TG_TABLE_NAME='platform_lifecycle_proposals' THEN
  IF revision<>NEW.expected_revision OR status=NEW.target_status OR status='CLOSED' THEN RAISE EXCEPTION 'stale proposal' USING ERRCODE='23514'; END IF;
 ELSE
  IF revision<>p.expected_revision THEN RAISE EXCEPTION 'stale decision' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER proposal_evidence_guard BEFORE INSERT ON platform_lifecycle_proposals FOR EACH ROW EXECUTE FUNCTION platform_approval_evidence_guard();
CREATE TRIGGER decision_evidence_guard BEFORE INSERT ON platform_lifecycle_decisions FOR EACH ROW EXECUTE FUNCTION platform_approval_evidence_guard();

-- No accepted operation may commit without its immutable evidence AND audit.
CREATE FUNCTION platform_approval_complete() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE g platform_approval_grants%ROWTYPE; p platform_lifecycle_proposals%ROWTYPE; author platform_approval_operations%ROWTYPE; d platform_lifecycle_decisions%ROWTYPE;
BEGIN
 SELECT * INTO STRICT g FROM platform_approval_grants WHERE id=NEW.grant_id FOR SHARE;
 IF g.revoked_at IS NOT NULL OR g.expires_at<=clock_timestamp() THEN RAISE EXCEPTION 'expired approval authority' USING ERRCODE='23514'; END IF;
 IF NOT EXISTS(SELECT 1 FROM platform_approval_audit WHERE operation_id=NEW.operation_id AND business_id=NEW.business_id AND principal_id=NEW.principal_id AND grant_id=NEW.grant_id AND action='operation.accept') THEN
  RAISE EXCEPTION 'missing approval audit' USING ERRCODE='23514';
 END IF;
 IF NEW.kind='PROPOSE' THEN
  SELECT * INTO STRICT p FROM platform_lifecycle_proposals WHERE id=NEW.operation_id;
 ELSE
  SELECT * INTO STRICT d FROM platform_lifecycle_decisions WHERE operation_id=NEW.operation_id;
  SELECT * INTO STRICT p FROM platform_lifecycle_proposals WHERE id=d.proposal_id;
  SELECT * INTO STRICT author FROM platform_approval_operations WHERE operation_id=p.id;
  SELECT * INTO STRICT g FROM platform_approval_grants WHERE id=author.grant_id FOR SHARE;
  IF g.revoked_at IS NOT NULL OR g.expires_at<=clock_timestamp() THEN RAISE EXCEPTION 'proposer no longer authorized' USING ERRCODE='23514'; END IF;
 END IF;
 IF p.expires_at<=clock_timestamp() THEN RAISE EXCEPTION 'expired proposal' USING ERRCODE='23514'; END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER approval_complete AFTER INSERT ON platform_approval_operations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION platform_approval_complete();
