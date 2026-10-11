-- M2 transport/draft persistence. M1 immutable snapshots and all Phase 1A SQL stay intact.
CREATE TABLE purchase_adjustments (
 business_id UUID NOT NULL, purchase_id UUID NOT NULL, id UUID NOT NULL,
 base_version_id UUID NOT NULL, source_version_id UUID NOT NULL,
 kind TEXT NOT NULL CHECK(kind IN ('WEIGHING','PRICE')), reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500),
 state TEXT NOT NULL CHECK(state IN ('DRAFT','REVIEW','APPLIED','CANCELED')),
 reviewed_revision BIGINT, review_hash TEXT, resulting_version_id UUID,
 PRIMARY KEY(business_id,id), UNIQUE(business_id,purchase_id,id),
 FOREIGN KEY(business_id,purchase_id) REFERENCES purchases(business_id,id),
 FOREIGN KEY(business_id,purchase_id,base_version_id) REFERENCES purchase_versions(business_id,purchase_id,id),
 FOREIGN KEY(business_id,purchase_id,source_version_id) REFERENCES purchase_source_versions(business_id,purchase_id,id),
 FOREIGN KEY(business_id,purchase_id,resulting_version_id) REFERENCES purchase_versions(business_id,purchase_id,id) DEFERRABLE INITIALLY DEFERRED,
 CHECK((state='APPLIED')=(resulting_version_id IS NOT NULL)),
 CHECK((state IN ('REVIEW','APPLIED'))=(review_hash IS NOT NULL)),
 CHECK((review_hash IS NULL)=(reviewed_revision IS NULL)),
 CHECK(review_hash IS NULL OR review_hash ~ '^[0-9a-f]{64}$'),
 CHECK(reviewed_revision IS NULL OR reviewed_revision>0)
);
CREATE UNIQUE INDEX purchase_one_open_adjustment ON purchase_adjustments(business_id,purchase_id) WHERE state IN ('DRAFT','REVIEW');
CREATE TABLE purchase_draft_lines (
 business_id UUID NOT NULL, purchase_id UUID NOT NULL, segment_id UUID NOT NULL, price_version_id UUID,
 PRIMARY KEY(business_id,purchase_id,segment_id),
 FOREIGN KEY(business_id,purchase_id,segment_id) REFERENCES purchase_price_segments(business_id,purchase_id,id),
 FOREIGN KEY(business_id,purchase_id,segment_id,price_version_id) REFERENCES purchase_price_versions(business_id,purchase_id,segment_id,id)
);
CREATE TABLE purchase_entry_assignments (
 business_id UUID NOT NULL, purchase_id UUID NOT NULL, entry_id UUID NOT NULL, source_version_id UUID NOT NULL, segment_id UUID NOT NULL,
 PRIMARY KEY(business_id,purchase_id,entry_id),
 FOREIGN KEY(business_id,purchase_id,source_version_id) REFERENCES purchase_source_versions(business_id,purchase_id,id),
 FOREIGN KEY(business_id,source_version_id,entry_id) REFERENCES purchase_source_entries(business_id,source_version_id,entry_id),
 FOREIGN KEY(business_id,purchase_id,segment_id) REFERENCES purchase_draft_lines(business_id,purchase_id,segment_id)
);
CREATE TABLE purchase_adjustment_lines (
 business_id UUID NOT NULL, purchase_id UUID NOT NULL, adjustment_id UUID NOT NULL, segment_id UUID NOT NULL, price_version_id UUID,
 PRIMARY KEY(business_id,adjustment_id,segment_id),
 FOREIGN KEY(business_id,purchase_id,adjustment_id) REFERENCES purchase_adjustments(business_id,purchase_id,id),
 FOREIGN KEY(business_id,purchase_id,segment_id) REFERENCES purchase_price_segments(business_id,purchase_id,id),
 FOREIGN KEY(business_id,purchase_id,segment_id,price_version_id) REFERENCES purchase_price_versions(business_id,purchase_id,segment_id,id)
);
CREATE TABLE purchase_adjustment_assignments (
 business_id UUID NOT NULL, purchase_id UUID NOT NULL, adjustment_id UUID NOT NULL, entry_id UUID NOT NULL, source_version_id UUID NOT NULL, segment_id UUID NOT NULL,
 PRIMARY KEY(business_id,adjustment_id,entry_id),
 FOREIGN KEY(business_id,purchase_id,adjustment_id) REFERENCES purchase_adjustments(business_id,purchase_id,id),
 FOREIGN KEY(business_id,purchase_id,source_version_id) REFERENCES purchase_source_versions(business_id,purchase_id,id),
 FOREIGN KEY(business_id,source_version_id,entry_id) REFERENCES purchase_source_entries(business_id,source_version_id,entry_id),
 FOREIGN KEY(business_id,adjustment_id,segment_id) REFERENCES purchase_adjustment_lines(business_id,adjustment_id,segment_id)
);
CREATE TABLE purchase_operations (
 business_id UUID NOT NULL, operation_id UUID NOT NULL, purchase_id UUID NOT NULL, device_id UUID NOT NULL,
 request_hash BYTEA NOT NULL CHECK(octet_length(request_hash)=32), result JSONB NOT NULL,
 accepted_at TIMESTAMPTZ NOT NULL DEFAULT now(), PRIMARY KEY(business_id,operation_id),
 FOREIGN KEY(business_id,purchase_id) REFERENCES purchases(business_id,id),
 FOREIGN KEY(business_id,device_id) REFERENCES weighing_devices(business_id,id)
);
CREATE TABLE purchase_audit_events (
 business_id UUID NOT NULL, id UUID NOT NULL, purchase_id UUID NOT NULL, revision BIGINT NOT NULL CHECK(revision>0),
 command TEXT NOT NULL, reason TEXT NOT NULL, user_id UUID NOT NULL, device_id UUID NOT NULL,
 occurred_at TIMESTAMPTZ NOT NULL, accepted_at TIMESTAMPTZ NOT NULL DEFAULT now(), references_json JSONB NOT NULL,
 PRIMARY KEY(business_id,id), UNIQUE(business_id,purchase_id,revision),
 FOREIGN KEY(business_id,purchase_id) REFERENCES purchases(business_id,id),
 FOREIGN KEY(business_id,user_id) REFERENCES memberships(business_id,user_id),
 FOREIGN KEY(business_id,device_id) REFERENCES weighing_devices(business_id,id)
);
CREATE TABLE purchase_security_events (
 business_id UUID NOT NULL, id UUID NOT NULL, device_id UUID NOT NULL,
 action TEXT NOT NULL, operator_reference TEXT NOT NULL, approval_reference TEXT NOT NULL, reason TEXT NOT NULL DEFAULT '',
 occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(), expires_at TIMESTAMPTZ,
 PRIMARY KEY(business_id,id), FOREIGN KEY(business_id,device_id) REFERENCES weighing_devices(business_id,id)
);
DO $$ DECLARE t TEXT; BEGIN
 FOREACH t IN ARRAY ARRAY['purchase_operations','purchase_audit_events','purchase_security_events'] LOOP
 EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION purchase_immutable()',t||'_immutable',t);
 END LOOP;
END $$;

CREATE FUNCTION purchase_draft_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE rowdata RECORD; p purchases; a purchase_adjustments; src UUID; e purchase_source_entries; g purchase_price_segments;
BEGIN
 IF TG_OP='DELETE' THEN rowdata=OLD; ELSE rowdata=NEW; END IF;
 SELECT * INTO p FROM purchases WHERE business_id=rowdata.business_id AND id=rowdata.purchase_id;
 IF TG_TABLE_NAME LIKE 'purchase_adjustment_%' THEN
  SELECT * INTO a FROM purchase_adjustments WHERE business_id=rowdata.business_id AND id=rowdata.adjustment_id;
  IF p.state<>'FINALIZED' OR a.state NOT IN ('DRAFT','REVIEW') THEN RAISE EXCEPTION 'adjustment is sealed' USING ERRCODE='23514'; END IF;
  src=a.source_version_id;
 ELSE
  IF p.state NOT IN ('DRAFT','REVIEW') THEN RAISE EXCEPTION 'draft is sealed' USING ERRCODE='23514'; END IF;
  src=p.source_version_id;
 END IF;
 IF TG_OP<>'DELETE' AND TG_TABLE_NAME LIKE '%assignments' THEN
  SELECT * INTO e FROM purchase_source_entries WHERE business_id=rowdata.business_id AND source_version_id=rowdata.source_version_id AND entry_id=rowdata.entry_id;
  SELECT * INTO g FROM purchase_price_segments WHERE business_id=rowdata.business_id AND id=rowdata.segment_id;
  IF rowdata.source_version_id<>src OR e.status<>'ACTIVE' OR (e.commodity_id,e.grade_id) IS DISTINCT FROM (g.commodity_id,g.grade_id) THEN
   RAISE EXCEPTION 'invalid assignment' USING ERRCODE='23514';
  END IF;
 END IF;
 RETURN rowdata;
END $$;
DO $$ DECLARE t TEXT; BEGIN
 FOREACH t IN ARRAY ARRAY['purchase_draft_lines','purchase_entry_assignments','purchase_adjustment_lines','purchase_adjustment_assignments'] LOOP
 EXECUTE format('CREATE TRIGGER %I BEFORE INSERT OR UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION purchase_draft_guard()',t||'_guard',t);
 END LOOP;
END $$;
CREATE FUNCTION purchase_adjustment_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' OR OLD.state IN ('APPLIED','CANCELED') OR
 (NEW.business_id,NEW.purchase_id,NEW.id,NEW.base_version_id,NEW.source_version_id,NEW.kind,NEW.reason) IS DISTINCT FROM
 (OLD.business_id,OLD.purchase_id,OLD.id,OLD.base_version_id,OLD.source_version_id,OLD.kind,OLD.reason) THEN
 RAISE EXCEPTION 'adjustment history immutable' USING ERRCODE='23514'; END IF;
 IF NEW.state='APPLIED' AND OLD.state<>'REVIEW' THEN RAISE EXCEPTION 'review required' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER purchase_adjustment_guard BEFORE UPDATE OR DELETE ON purchase_adjustments FOR EACH ROW EXECUTE FUNCTION purchase_adjustment_guard();
CREATE FUNCTION purchase_adjustment_complete() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE a purchase_adjustments; v purchase_versions; p purchases;
BEGIN
 SELECT * INTO a FROM purchase_adjustments WHERE business_id=NEW.business_id AND id=NEW.id;
 SELECT * INTO p FROM purchases WHERE business_id=a.business_id AND id=a.purchase_id;
 IF p.state<>'FINALIZED' THEN RAISE EXCEPTION 'adjustment requires finalized purchase' USING ERRCODE='23514'; END IF;
 IF a.state='APPLIED' THEN
  SELECT * INTO v FROM purchase_versions WHERE business_id=a.business_id AND id=a.resulting_version_id;
  IF (v.purchase_id,v.adjustment_id,v.prior_version_id,v.source_version_id,v.adjustment_kind,v.reason,v.reviewed_revision,v.review_hash)
    IS DISTINCT FROM (a.purchase_id,a.id,a.base_version_id,a.source_version_id,a.kind,a.reason,a.reviewed_revision,a.review_hash) THEN
   RAISE EXCEPTION 'applied adjustment must match immutable version' USING ERRCODE='23514'; END IF;
 ELSIF a.state IN ('DRAFT','REVIEW') AND p.latest_version_id<>a.base_version_id THEN
  RAISE EXCEPTION 'stale adjustment base' USING ERRCODE='23514';
 END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER purchase_adjustment_complete AFTER INSERT OR UPDATE ON purchase_adjustments DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION purchase_adjustment_complete();

-- Old weighing credentials cannot receive their first elevated grant later.
-- xmin alone is insufficient: an UPDATE also creates a new tuple in this
-- transaction. Preserve enrollment time and require both insertion markers.
CREATE FUNCTION purchase_device_enrollment_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.created_at IS DISTINCT FROM OLD.created_at THEN
 RAISE EXCEPTION 'device enrollment time immutable' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER purchase_device_enrollment_guard BEFORE UPDATE ON weighing_devices FOR EACH ROW EXECUTE FUNCTION purchase_device_enrollment_guard();
CREATE FUNCTION purchase_fresh_grant() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM weighing_devices WHERE business_id=NEW.business_id AND id=NEW.device_id
 AND created_at=transaction_timestamp()
 AND xmin::text::bigint=mod(pg_current_xact_id()::text::numeric,4294967296)) THEN
 RAISE EXCEPTION 'first purchase grant needs fresh device' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER purchase_fresh_grant BEFORE INSERT ON purchase_device_grants FOR EACH ROW EXECUTE FUNCTION purchase_fresh_grant();
CREATE FUNCTION purchase_role_revocation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.role IS DISTINCT FROM OLD.role THEN
  INSERT INTO purchase_security_events(business_id,id,device_id,action,operator_reference,approval_reference)
  SELECT business_id,gen_random_uuid(),device_id,'ROLE_CHANGED','membership-trigger','role-change'
  FROM purchase_device_grants WHERE business_id=OLD.business_id AND user_id=OLD.user_id AND revoked_at IS NULL;
  UPDATE purchase_device_grants SET revoked_at=clock_timestamp()
  WHERE business_id=OLD.business_id AND user_id=OLD.user_id AND revoked_at IS NULL;
 END IF;
 RETURN NEW;
END $$;
-- Revocation must remain possible after role removal or bearer revocation.
CREATE FUNCTION purchase_grant_validate() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE d weighing_devices; r TEXT;
BEGIN
 SELECT * INTO d FROM weighing_devices WHERE business_id=NEW.business_id AND id=NEW.device_id;
 SELECT role INTO r FROM memberships WHERE business_id=NEW.business_id AND user_id=NEW.user_id;
 IF d.user_id IS DISTINCT FROM NEW.user_id OR (NEW.revoked_at IS NULL AND (r IS DISTINCT FROM NEW.issued_role OR d.revoked)) THEN
 RAISE EXCEPTION 'invalid elevated grant' USING ERRCODE='23514'; END IF;
 IF TG_OP='UPDATE' AND (NEW.business_id,NEW.device_id,NEW.user_id,NEW.issued_role,NEW.issued_at) IS DISTINCT FROM
 (OLD.business_id,OLD.device_id,OLD.user_id,OLD.issued_role,OLD.issued_at) THEN
 RAISE EXCEPTION 'grant identity immutable' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
DROP TRIGGER purchase_grant_actor ON purchase_device_grants;
CREATE TRIGGER purchase_grant_actor BEFORE INSERT OR UPDATE ON purchase_device_grants FOR EACH ROW EXECUTE FUNCTION purchase_grant_validate();
CREATE TRIGGER purchase_role_revocation AFTER UPDATE OF role ON memberships FOR EACH ROW EXECUTE FUNCTION purchase_role_revocation();
