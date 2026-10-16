-- Separate opt-in credentials. This migration grants no access and activates no cutover.
CREATE TABLE sales_device_grants (
 business_id UUID NOT NULL, device_id UUID NOT NULL, user_id UUID NOT NULL,
 issued_role TEXT NOT NULL CHECK(issued_role IN ('OWNER','ADMIN')),
 capabilities TEXT[] NOT NULL CHECK(cardinality(capabilities) BETWEEN 1 AND 5 AND array_position(capabilities,NULL) IS NULL AND capabilities <@ ARRAY['sales.read','customer.write','sales.write','receivable.read','customer.payment']::text[] AND cardinality(capabilities)=(('sales.read'=ANY(capabilities))::int+('customer.write'=ANY(capabilities))::int+('sales.write'=ANY(capabilities))::int+('receivable.read'=ANY(capabilities))::int+('customer.payment'=ANY(capabilities))::int)),
 issued_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(), expires_at TIMESTAMPTZ NOT NULL,
 revoked_at TIMESTAMPTZ, operator_reference TEXT NOT NULL CHECK(length(trim(operator_reference)) BETWEEN 1 AND 500),
 approval_reference TEXT NOT NULL CHECK(length(trim(approval_reference)) BETWEEN 1 AND 500),
 PRIMARY KEY(business_id,device_id),
 FOREIGN KEY(business_id,device_id) REFERENCES weighing_devices(business_id,id),
 FOREIGN KEY(business_id,user_id) REFERENCES memberships(business_id,user_id),
 CHECK(expires_at>issued_at AND expires_at<=issued_at+interval '30 days')
);
CREATE TABLE sales_security_events (
 business_id UUID NOT NULL, id UUID NOT NULL, device_id UUID NOT NULL,
 action TEXT NOT NULL CHECK(action IN ('issue','revoke','ROLE_CHANGED')),
 operator_reference TEXT NOT NULL, approval_reference TEXT NOT NULL, reason TEXT NOT NULL,
 capabilities TEXT[] NOT NULL, expires_at TIMESTAMPTZ NOT NULL,
 occurred_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(business_id,id), FOREIGN KEY(business_id,device_id) REFERENCES sales_device_grants(business_id,device_id)
);
CREATE FUNCTION sales_grant_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' AND (to_jsonb(NEW)-'revoked_at') IS DISTINCT FROM (to_jsonb(OLD)-'revoked_at') THEN
  RAISE EXCEPTION 'sales grant scope and expiry immutable; issue fresh credential' USING ERRCODE='23514';
 END IF;
 IF TG_OP='UPDATE' AND OLD.revoked_at IS NOT NULL AND NEW.revoked_at IS DISTINCT FROM OLD.revoked_at THEN
  RAISE EXCEPTION 'sales revocation permanent' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
-- Reuse the established fresh-device and actor guards; neither grants purchase access.
CREATE TRIGGER sales_fresh BEFORE INSERT ON sales_device_grants FOR EACH ROW EXECUTE FUNCTION purchase_fresh_grant();
CREATE TRIGGER sales_actor BEFORE INSERT OR UPDATE ON sales_device_grants FOR EACH ROW EXECUTE FUNCTION purchase_grant_validate();
CREATE TRIGGER sales_grant_guard BEFORE UPDATE ON sales_device_grants FOR EACH ROW EXECUTE FUNCTION sales_grant_guard();
CREATE TRIGGER sales_grant_no_delete BEFORE DELETE ON sales_device_grants FOR EACH ROW EXECUTE FUNCTION sales_immutable();
CREATE FUNCTION sales_role_revocation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.role IS DISTINCT FROM OLD.role THEN
  INSERT INTO sales_security_events(business_id,id,device_id,action,operator_reference,approval_reference,reason,capabilities,expires_at)
  SELECT business_id,gen_random_uuid(),device_id,'ROLE_CHANGED','membership-trigger','role-change','Membership role changed',capabilities,expires_at
  FROM sales_device_grants WHERE business_id=OLD.business_id AND user_id=OLD.user_id AND revoked_at IS NULL;
  UPDATE sales_device_grants SET revoked_at=clock_timestamp()
  WHERE business_id=OLD.business_id AND user_id=OLD.user_id AND revoked_at IS NULL;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER sales_role_revocation AFTER UPDATE OF role ON memberships FOR EACH ROW EXECUTE FUNCTION sales_role_revocation();

CREATE TRIGGER sales_security_immutable BEFORE UPDATE OR DELETE ON sales_security_events FOR EACH ROW EXECUTE FUNCTION sales_immutable();
CREATE TRIGGER sales_security_no_truncate BEFORE TRUNCATE ON sales_security_events FOR EACH STATEMENT EXECUTE FUNCTION sales_immutable();
CREATE TRIGGER sales_grants_no_truncate BEFORE TRUNCATE ON sales_device_grants FOR EACH STATEMENT EXECUTE FUNCTION sales_immutable();

CREATE FUNCTION sales_api_authorize(b UUID, actor UUID, device UUID, scope TEXT) RETURNS void LANGUAGE plpgsql AS $$
DECLARE role_name TEXT; allowed BOOLEAN;
BEGIN
 PERFORM sales_lock(b,actor);
 SELECT role INTO role_name FROM memberships WHERE business_id=b AND user_id=actor;
 PERFORM 1 FROM weighing_devices WHERE business_id=b AND id=device AND user_id=actor AND NOT revoked FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'sales device denied' USING ERRCODE='42501'; END IF;
 SELECT revoked_at IS NULL AND expires_at>clock_timestamp() AND issued_role=role_name AND scope=ANY(capabilities)
 INTO allowed FROM sales_device_grants WHERE business_id=b AND device_id=device AND user_id=actor FOR SHARE;
 IF allowed IS DISTINCT FROM true THEN RAISE EXCEPTION 'sales scope denied' USING ERRCODE='42501'; END IF;
END $$;
CREATE TABLE customer_payment_operations (
 business_id UUID NOT NULL REFERENCES customer_receivable_cutovers(business_id), operation_id UUID NOT NULL CHECK(operation_id<>'00000000-0000-0000-0000-000000000000'),
 source_id UUID NOT NULL CHECK(source_id<>'00000000-0000-0000-0000-000000000000'), customer_id UUID NOT NULL, device_id UUID NOT NULL, actor_id UUID NOT NULL,
 amount_rupiah BIGINT NOT NULL CHECK(amount_rupiah>0), reason TEXT NOT NULL CHECK(reason ~ '[^[:space:]]' AND octet_length(reason)<=500),
 occurred_at TIMESTAMPTZ NOT NULL CHECK(isfinite(occurred_at)), accepted_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 sealed_transaction xid8 NOT NULL DEFAULT pg_current_xact_id(), receipt JSONB NOT NULL,
 PRIMARY KEY(business_id,operation_id), UNIQUE(business_id,source_id),
 FOREIGN KEY(business_id,customer_id) REFERENCES sales_customers(business_id,id),
 FOREIGN KEY(business_id,device_id) REFERENCES sales_device_grants(business_id,device_id),
 FOREIGN KEY(business_id,actor_id) REFERENCES memberships(business_id,user_id)
);
CREATE TABLE sales_api_operations (
 business_id UUID NOT NULL, kind TEXT NOT NULL CHECK(kind IN ('CUSTOMER','DRAFT','REVIEW','FINALIZE','PAYMENT')),
 operation_id UUID NOT NULL CHECK(operation_id<>'00000000-0000-0000-0000-000000000000'), device_id UUID NOT NULL, actor_id UUID NOT NULL,
 request JSONB NOT NULL, result JSONB NOT NULL, accepted_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(business_id,kind,operation_id),
 FOREIGN KEY(business_id,device_id) REFERENCES sales_device_grants(business_id,device_id),
 FOREIGN KEY(business_id,actor_id) REFERENCES memberships(business_id,user_id)
);
DO $$ DECLARE t TEXT; BEGIN
 FOREACH t IN ARRAY ARRAY['customer_payment_operations','sales_api_operations'] LOOP
  EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION sales_immutable()',t||'_immutable',t);
  EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION sales_immutable()',t||'_no_truncate',t);
 END LOOP;
END $$;
CREATE FUNCTION sales_api_operation_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE scope TEXT;
BEGIN
 scope=CASE NEW.kind WHEN 'CUSTOMER' THEN 'customer.write' WHEN 'PAYMENT' THEN 'customer.payment' ELSE 'sales.write' END;
 PERFORM sales_api_authorize(NEW.business_id,NEW.actor_id,NEW.device_id,scope);
 IF TG_WHEN='BEFORE' THEN
  IF (NEW.request->>'business_id',NEW.request->>'device_id',NEW.request->>'operation_id') IS DISTINCT FROM
    (NEW.business_id::text,NEW.device_id::text,NEW.operation_id::text) THEN
   RAISE EXCEPTION 'operation identity mismatch' USING ERRCODE='23514'; END IF;
  IF NEW.kind='FINALIZE' AND NEW.result IS DISTINCT FROM (SELECT receipt FROM sales_final_receipts WHERE business_id=NEW.business_id AND operation_id=NEW.operation_id) THEN
   RAISE EXCEPTION 'final receipt mismatch' USING ERRCODE='23514'; END IF;
  IF NEW.kind='PAYMENT' AND NEW.result IS DISTINCT FROM (SELECT receipt FROM customer_payment_operations WHERE business_id=NEW.business_id AND operation_id=NEW.operation_id) THEN
   RAISE EXCEPTION 'payment receipt mismatch' USING ERRCODE='23514'; END IF;
  NEW.accepted_at=clock_timestamp(); RETURN NEW;
 END IF;
 RETURN NULL;
END $$;
CREATE TRIGGER sales_api_operation_guard BEFORE INSERT ON sales_api_operations FOR EACH ROW EXECUTE FUNCTION sales_api_operation_guard();
CREATE CONSTRAINT TRIGGER sales_api_operation_authorization AFTER INSERT ON sales_api_operations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION sales_api_operation_guard();

ALTER TABLE customer_receivable_effects DROP CONSTRAINT customer_receivable_effects_kind_check;
ALTER TABLE customer_receivable_effects ADD CONSTRAINT customer_receivable_effects_kind_check CHECK(kind IN ('OPENING','SALE','PAYMENT'));
ALTER TABLE customer_receivable_effects DROP CONSTRAINT customer_receivable_effects_amount_rupiah_check;
ALTER TABLE customer_receivable_effects ADD CONSTRAINT customer_receivable_effects_amount_rupiah_check CHECK((kind='PAYMENT' AND amount_rupiah<0) OR (kind<>'PAYMENT' AND amount_rupiah>=0));
DROP TRIGGER customer_receivable_effect_guard ON customer_receivable_effects;
CREATE TRIGGER customer_receivable_effect_guard BEFORE INSERT ON customer_receivable_effects FOR EACH ROW WHEN(NEW.kind<>'PAYMENT') EXECUTE FUNCTION customer_receivable_effect_guard();
CREATE FUNCTION customer_payment_effect_guard() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM customer_payment_operations p WHERE (p.business_id,p.source_id,p.customer_id,p.actor_id,p.reason,-p.amount_rupiah)=
  (NEW.business_id,NEW.source_id,NEW.customer_id,NEW.actor_id,NEW.reason,NEW.amount_rupiah) AND p.sealed_transaction=pg_current_xact_id()) THEN
  RAISE EXCEPTION 'payment effect differs from sealed operation' USING ERRCODE='23514'; END IF;
 NEW.sealed_transaction=pg_current_xact_id(); NEW.posted_at=clock_timestamp(); RETURN NEW;
END $$;
CREATE TRIGGER customer_payment_effect_guard BEFORE INSERT ON customer_receivable_effects FOR EACH ROW WHEN(NEW.kind='PAYMENT') EXECUTE FUNCTION customer_payment_effect_guard();
CREATE FUNCTION customer_payment_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE outstanding NUMERIC;
BEGIN
 PERFORM sales_api_authorize(NEW.business_id,NEW.actor_id,NEW.device_id,'customer.payment');
 IF NOT EXISTS(SELECT 1 FROM customer_receivable_cutovers WHERE business_id=NEW.business_id AND sealed_transaction<>pg_current_xact_id()) THEN
  RAISE EXCEPTION 'customer receivable inactive' USING ERRCODE='23514', CONSTRAINT='customer_receivable_inactive'; END IF;
 SELECT coalesce(sum(amount_rupiah),0) INTO outstanding FROM customer_receivable_entries WHERE business_id=NEW.business_id AND customer_id=NEW.customer_id;
 PERFORM outstanding::bigint;
 IF outstanding<NEW.amount_rupiah OR outstanding<=0 THEN RAISE EXCEPTION 'payment exceeds outstanding' USING ERRCODE='23514', CONSTRAINT='customer_insufficient_outstanding'; END IF;
 NEW.accepted_at=clock_timestamp(); NEW.sealed_transaction=pg_current_xact_id();
 NEW.receipt=jsonb_build_object('business_id',NEW.business_id,'operation_id',NEW.operation_id,'source_id',NEW.source_id,'customer_id',NEW.customer_id,
 'device_id',NEW.device_id,'actor_id',NEW.actor_id,'amount_rupiah',NEW.amount_rupiah,'reason',NEW.reason,'occurred_at',NEW.occurred_at,'accepted_at',NEW.accepted_at,'status','ACCEPTED');
 RETURN NEW;
END $$;
CREATE TRIGGER customer_payment_guard BEFORE INSERT ON customer_payment_operations FOR EACH ROW EXECUTE FUNCTION customer_payment_guard();
CREATE FUNCTION customer_payment_post() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 INSERT INTO customer_receivable_effects(business_id,kind,source_id,customer_id,amount_rupiah,actor_id,reason)
 VALUES(NEW.business_id,'PAYMENT',NEW.source_id,NEW.customer_id,-NEW.amount_rupiah,NEW.actor_id,NEW.reason);
 RETURN NULL;
END $$;
CREATE TRIGGER customer_payment_post AFTER INSERT ON customer_payment_operations FOR EACH ROW EXECUTE FUNCTION customer_payment_post();
CREATE FUNCTION customer_payment_complete() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 PERFORM sales_api_authorize(NEW.business_id,NEW.actor_id,NEW.device_id,'customer.payment');
 IF NOT EXISTS(SELECT 1 FROM customer_receivable_entries WHERE (business_id,kind,source_id,customer_id,amount_rupiah)=
 (NEW.business_id,'PAYMENT',NEW.source_id,NEW.customer_id,-NEW.amount_rupiah)) OR
 NOT EXISTS(SELECT 1 FROM sales_api_operations WHERE business_id=NEW.business_id AND kind='PAYMENT' AND operation_id=NEW.operation_id AND result=NEW.receipt) THEN
  RAISE EXCEPTION 'incomplete customer payment' USING ERRCODE='23514'; END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER customer_payment_complete AFTER INSERT ON customer_payment_operations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION customer_payment_complete();
CREATE INDEX customer_receivable_history ON customer_receivable_effects(business_id,customer_id,posted_at,kind,source_id);
