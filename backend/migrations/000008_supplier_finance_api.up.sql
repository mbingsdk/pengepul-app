-- Separate opt-in credentials. This migration grants no access and activates no cutover.
CREATE TABLE supplier_finance_device_grants (
 business_id UUID NOT NULL, device_id UUID NOT NULL, user_id UUID NOT NULL,
 issued_role TEXT NOT NULL CHECK(issued_role IN ('OWNER','ADMIN')),
 capabilities TEXT[] NOT NULL CHECK(cardinality(capabilities) BETWEEN 1 AND 4 AND
  capabilities <@ ARRAY['finance.read','payment.record','advance.record','advance.apply']::text[] AND array_position(capabilities,NULL) IS NULL),
 issued_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(), expires_at TIMESTAMPTZ NOT NULL,
 revoked_at TIMESTAMPTZ, operator_reference TEXT NOT NULL CHECK(length(trim(operator_reference)) BETWEEN 1 AND 500),
 approval_reference TEXT NOT NULL CHECK(length(trim(approval_reference)) BETWEEN 1 AND 500),
 PRIMARY KEY(business_id,device_id),
 FOREIGN KEY(business_id,device_id) REFERENCES weighing_devices(business_id,id),
 FOREIGN KEY(business_id,user_id) REFERENCES memberships(business_id,user_id),
 CHECK(expires_at>issued_at AND expires_at<=issued_at+interval '30 days')
);
CREATE TABLE supplier_finance_security_events (
 business_id UUID NOT NULL, id UUID NOT NULL, device_id UUID NOT NULL,
 action TEXT NOT NULL CHECK(action IN ('issue','revoke','ROLE_CHANGED')),
 operator_reference TEXT NOT NULL, approval_reference TEXT NOT NULL, reason TEXT NOT NULL,
 capabilities TEXT[] NOT NULL, expires_at TIMESTAMPTZ NOT NULL,
 occurred_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(business_id,id), FOREIGN KEY(business_id,device_id) REFERENCES supplier_finance_device_grants(business_id,device_id)
);
CREATE FUNCTION supplier_finance_grant_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' AND (to_jsonb(NEW)-'revoked_at') IS DISTINCT FROM (to_jsonb(OLD)-'revoked_at') THEN
  RAISE EXCEPTION 'finance grant scope and expiry immutable; issue fresh credential' USING ERRCODE='23514';
 END IF;
 IF TG_OP='UPDATE' AND OLD.revoked_at IS NOT NULL AND NEW.revoked_at IS DISTINCT FROM OLD.revoked_at THEN
  RAISE EXCEPTION 'finance revocation permanent' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
-- Reuse the established fresh-device and actor guards; neither grants purchase access.
CREATE TRIGGER supplier_finance_fresh BEFORE INSERT ON supplier_finance_device_grants FOR EACH ROW EXECUTE FUNCTION purchase_fresh_grant();
CREATE TRIGGER supplier_finance_actor BEFORE INSERT OR UPDATE ON supplier_finance_device_grants FOR EACH ROW EXECUTE FUNCTION purchase_grant_validate();
CREATE TRIGGER supplier_finance_grant_guard BEFORE UPDATE ON supplier_finance_device_grants FOR EACH ROW EXECUTE FUNCTION supplier_finance_grant_guard();
CREATE TRIGGER supplier_finance_grant_no_delete BEFORE DELETE ON supplier_finance_device_grants FOR EACH ROW EXECUTE FUNCTION supplier_ledger_immutable();
CREATE FUNCTION supplier_finance_role_revocation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.role IS DISTINCT FROM OLD.role THEN
  INSERT INTO supplier_finance_security_events(business_id,id,device_id,action,operator_reference,approval_reference,reason,capabilities,expires_at)
  SELECT business_id,gen_random_uuid(),device_id,'ROLE_CHANGED','membership-trigger','role-change','Membership role changed',capabilities,expires_at
  FROM supplier_finance_device_grants WHERE business_id=OLD.business_id AND user_id=OLD.user_id AND revoked_at IS NULL;
  UPDATE supplier_finance_device_grants SET revoked_at=clock_timestamp()
  WHERE business_id=OLD.business_id AND user_id=OLD.user_id AND revoked_at IS NULL;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER supplier_finance_role_revocation AFTER UPDATE OF role ON memberships FOR EACH ROW EXECUTE FUNCTION supplier_finance_role_revocation();

CREATE TABLE supplier_finance_operations (
 business_id UUID NOT NULL, operation_id UUID NOT NULL, device_id UUID NOT NULL, actor_id UUID NOT NULL,
 kind TEXT NOT NULL CHECK(kind IN ('PAYMENT','ADVANCE','ADVANCE_APPLICATION')),
 source_id UUID NOT NULL, supplier_id UUID NOT NULL, amount_rupiah BIGINT NOT NULL CHECK(amount_rupiah>0),
 occurred_at TIMESTAMPTZ NOT NULL, reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500),
 request_hash BYTEA NOT NULL CHECK(octet_length(request_hash)=32), result JSONB NOT NULL CHECK(jsonb_typeof(result)='object'),
 accepted_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(business_id,operation_id), UNIQUE(business_id,kind,source_id),
 FOREIGN KEY(business_id,device_id) REFERENCES supplier_finance_device_grants(business_id,device_id),
 FOREIGN KEY(business_id,actor_id) REFERENCES memberships(business_id,user_id),
 FOREIGN KEY(business_id,kind,source_id,supplier_id) REFERENCES supplier_financial_effects(business_id,kind,source_id,supplier_id)
);
CREATE FUNCTION supplier_finance_operation_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE e supplier_financial_effects; capability TEXT;
BEGIN
 PERFORM 1 FROM businesses WHERE id=NEW.business_id FOR UPDATE;
 capability=CASE NEW.kind WHEN 'PAYMENT' THEN 'payment.record' WHEN 'ADVANCE' THEN 'advance.record' WHEN 'ADVANCE_APPLICATION' THEN 'advance.apply' END;
 PERFORM 1 FROM memberships WHERE business_id=NEW.business_id AND user_id=NEW.actor_id AND role IN ('OWNER','ADMIN') FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'finance membership required' USING ERRCODE='23514'; END IF;
 PERFORM 1 FROM weighing_devices WHERE business_id=NEW.business_id AND id=NEW.device_id AND user_id=NEW.actor_id AND NOT revoked FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'finance device revoked' USING ERRCODE='23514'; END IF;
 PERFORM 1 FROM supplier_finance_device_grants g JOIN memberships m ON (m.business_id,m.user_id)=(g.business_id,g.user_id)
 WHERE g.business_id=NEW.business_id AND g.device_id=NEW.device_id AND g.user_id=NEW.actor_id AND g.issued_role=m.role
 AND g.revoked_at IS NULL AND g.expires_at>clock_timestamp() AND capability=ANY(g.capabilities) FOR SHARE OF g;
 IF NOT FOUND THEN RAISE EXCEPTION 'explicit finance capability required' USING ERRCODE='23514'; END IF;
 SELECT * INTO e FROM supplier_financial_effects WHERE business_id=NEW.business_id AND kind=NEW.kind AND source_id=NEW.source_id;
 IF e.sealed_transaction IS DISTINCT FROM pg_current_xact_id() OR
  (e.operation_id,e.actor_id,e.reason,e.supplier_id) IS DISTINCT FROM (NEW.operation_id,NEW.actor_id,NEW.reason,NEW.supplier_id) OR
  NEW.amount_rupiah IS DISTINCT FROM (CASE WHEN NEW.kind='ADVANCE' THEN e.advance_delta ELSE -e.payable_delta END) THEN
  RAISE EXCEPTION 'receipt must match atomic financial effect' USING ERRCODE='23514';
 END IF;
 NEW.accepted_at=e.posted_at;
 RETURN NEW;
END $$;
CREATE TRIGGER supplier_finance_operation_guard BEFORE INSERT ON supplier_finance_operations FOR EACH ROW EXECUTE FUNCTION supplier_finance_operation_guard();
DO $$ DECLARE t TEXT; BEGIN
 FOREACH t IN ARRAY ARRAY['supplier_finance_operations','supplier_finance_security_events'] LOOP
  EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION supplier_ledger_immutable()',t||'_immutable',t);
 END LOOP;
 FOREACH t IN ARRAY ARRAY['supplier_finance_operations','supplier_finance_security_events','supplier_finance_device_grants'] LOOP
  EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION supplier_ledger_immutable()',t||'_no_truncate',t);
 END LOOP;
END $$;
CREATE INDEX supplier_finance_history ON supplier_financial_effects(business_id,supplier_id,posted_at,kind,source_id);
