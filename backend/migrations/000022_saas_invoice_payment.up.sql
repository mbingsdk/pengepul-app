-- Platform SaaS billing is independent of tenant operational finance/cutovers.
ALTER TABLE platform_tenant_subscriptions ADD CONSTRAINT subscription_billing_identity UNIQUE(operation_id,business_id);
CREATE TABLE platform_billing_grants (
 id UUID PRIMARY KEY, principal_id UUID NOT NULL REFERENCES platform_approval_principals(id),
 scope TEXT NOT NULL CHECK(scope IN ('platform.invoices.read','platform.invoices.issue','platform.invoice_payments.record')),
 token_hash BYTEA NOT NULL UNIQUE CHECK(octet_length(token_hash)=32),
 issued_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(), expires_at TIMESTAMPTZ NOT NULL, revoked_at TIMESTAMPTZ,
 UNIQUE(id,principal_id,scope), CHECK(expires_at>issued_at AND expires_at<=issued_at+interval '8 hours'),
 CHECK(revoked_at IS NULL OR revoked_at>=issued_at)
);
CREATE TABLE platform_billing_operations (
 operation_id UUID PRIMARY KEY, kind TEXT NOT NULL CHECK(kind IN ('ISSUE','PAYMENT')),
 business_id UUID NOT NULL REFERENCES businesses(id), invoice_id UUID NOT NULL,
 principal_id UUID NOT NULL, grant_id UUID NOT NULL, scope TEXT NOT NULL,
 request_hash BYTEA NOT NULL CHECK(octet_length(request_hash)=32), recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(operation_id,business_id,invoice_id),
 FOREIGN KEY(grant_id,principal_id,scope) REFERENCES platform_billing_grants(id,principal_id,scope),
 CHECK((kind='ISSUE' AND scope='platform.invoices.issue' AND invoice_id=operation_id)
 OR (kind='PAYMENT' AND scope='platform.invoice_payments.record'))
);
CREATE TABLE platform_saas_invoices (
 id UUID PRIMARY KEY, business_id UUID NOT NULL, operation_id UUID NOT NULL UNIQUE CHECK(operation_id=id),
 subscription_id UUID NOT NULL UNIQUE, publication_id UUID NOT NULL, plan_id UUID NOT NULL, version BIGINT NOT NULL,
 snapshot_hash BYTEA NOT NULL, reference TEXT NOT NULL UNIQUE,
 business_name TEXT NOT NULL, plan_code TEXT NOT NULL, plan_name TEXT NOT NULL,
 amount_rupiah BIGINT NOT NULL CHECK(amount_rupiah>=0), period_unit TEXT NOT NULL, period_count INTEGER NOT NULL,
 started_at TIMESTAMPTZ NOT NULL, ends_at TIMESTAMPTZ NOT NULL CHECK(ends_at>started_at),
 reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500 AND reason !~ '[[:cntrl:]]'),
 UNIQUE(id,business_id),
 FOREIGN KEY(operation_id,business_id,id) REFERENCES platform_billing_operations(operation_id,business_id,invoice_id),
 FOREIGN KEY(subscription_id,business_id) REFERENCES platform_tenant_subscriptions(operation_id,business_id),
 FOREIGN KEY(publication_id,plan_id,version) REFERENCES platform_plan_publications(operation_id,plan_id,version),
 FOREIGN KEY(plan_id,version,snapshot_hash) REFERENCES platform_plan_versions(plan_id,version,snapshot_hash)
);
CREATE TABLE platform_saas_payments (
 operation_id UUID PRIMARY KEY, business_id UUID NOT NULL, invoice_id UUID NOT NULL,
 amount_rupiah BIGINT NOT NULL CHECK(amount_rupiah>0),
 method TEXT NOT NULL CHECK(method IN ('BANK_TRANSFER','CASH','OTHER')),
 evidence_reference TEXT NOT NULL CHECK(length(trim(evidence_reference)) BETWEEN 1 AND 200 AND evidence_reference !~ '[[:cntrl:]]'),
 payment_received_confirmed BOOLEAN NOT NULL CHECK(payment_received_confirmed),
 reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500 AND reason !~ '[[:cntrl:]]'),
 FOREIGN KEY(operation_id,business_id,invoice_id) REFERENCES platform_billing_operations(operation_id,business_id,invoice_id),
 FOREIGN KEY(invoice_id,business_id) REFERENCES platform_saas_invoices(id,business_id)
);
-- Evidence identifiers must include their external issuer namespace. One receipt
-- cannot silently fund two invoices/tenants or be split into duplicate postings.
CREATE UNIQUE INDEX saas_payment_evidence_once ON platform_saas_payments(lower(btrim(evidence_reference)));
CREATE INDEX saas_invoice_tenant ON platform_saas_invoices(business_id,id);
CREATE INDEX saas_payment_history ON platform_saas_payments(invoice_id,operation_id);
CREATE TABLE platform_billing_audit (
 id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 action TEXT NOT NULL CHECK(action IN ('grant.issue','grant.revoke','invoice.read','candidates.read','operation.accept','receipt.read')),
 grant_id UUID NOT NULL REFERENCES platform_billing_grants(id), principal_id UUID NOT NULL REFERENCES platform_approval_principals(id),
 business_id UUID REFERENCES businesses(id), invoice_id UUID, operation_id UUID REFERENCES platform_billing_operations(operation_id),
 recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(), reference TEXT NOT NULL CHECK(length(trim(reference)) BETWEEN 1 AND 500),
 FOREIGN KEY(invoice_id,business_id) REFERENCES platform_saas_invoices(id,business_id),
 CHECK((action IN ('grant.issue','grant.revoke','invoice.read','candidates.read') AND operation_id IS NULL)
 OR (action IN ('operation.accept','receipt.read') AND operation_id IS NOT NULL AND business_id IS NOT NULL AND invoice_id IS NOT NULL))
);
CREATE UNIQUE INDEX billing_accept_once ON platform_billing_audit(operation_id) WHERE action='operation.accept';
CREATE FUNCTION platform_billing_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF TG_TABLE_NAME='platform_billing_grants' AND TG_OP='UPDATE'
 AND (to_jsonb(NEW)-'revoked_at')=(to_jsonb(OLD)-'revoked_at')
 AND OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL THEN RETURN NEW; END IF;
 RAISE EXCEPTION 'billing history is immutable' USING ERRCODE='23514';
END $$;
DO $$ DECLARE relation TEXT; BEGIN
 FOREACH relation IN ARRAY ARRAY['platform_billing_grants','platform_billing_operations','platform_saas_invoices','platform_saas_payments','platform_billing_audit'] LOOP
 EXECUTE format('CREATE TRIGGER billing_immutable BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION platform_billing_immutable()',relation);
 EXECUTE format('CREATE TRIGGER billing_no_truncate BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION platform_billing_immutable()',relation);
 END LOOP;
END $$;
CREATE FUNCTION platform_billing_operation_guard() RETURNS trigger LANGUAGE plpgsql AS $$ DECLARE g platform_billing_grants%ROWTYPE; BEGIN
 SELECT * INTO STRICT g FROM platform_billing_grants WHERE id=NEW.grant_id FOR SHARE;
 IF g.principal_id<>NEW.principal_id OR g.scope<>NEW.scope OR g.revoked_at IS NOT NULL OR g.expires_at<=clock_timestamp() THEN
 RAISE EXCEPTION 'billing authority unavailable' USING ERRCODE='23514'; END IF;
 NEW.recorded_at:=clock_timestamp(); RETURN NEW;
END $$;
CREATE TRIGGER billing_operation_guard BEFORE INSERT ON platform_billing_operations FOR EACH ROW EXECUTE FUNCTION platform_billing_operation_guard();
CREATE FUNCTION platform_saas_invoice_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE o platform_billing_operations%ROWTYPE;s platform_tenant_subscriptions%ROWTYPE;p platform_plan_versions%ROWTYPE; BEGIN
 SELECT * INTO STRICT o FROM platform_billing_operations WHERE operation_id=NEW.operation_id;
 PERFORM id FROM businesses WHERE id=NEW.business_id FOR UPDATE;
 SELECT * INTO STRICT s FROM platform_tenant_subscriptions WHERE operation_id=NEW.subscription_id AND business_id=NEW.business_id;
 SELECT * INTO STRICT p FROM platform_plan_versions WHERE plan_id=s.plan_id AND version=s.version;
 IF o.kind<>'ISSUE' OR o.invoice_id<>NEW.id OR o.business_id<>NEW.business_id OR NOT platform_commercial_valid(p,true) THEN
 RAISE EXCEPTION 'invalid invoice source' USING ERRCODE='23514'; END IF;
 NEW.publication_id:=s.publication_id;NEW.plan_id:=s.plan_id;NEW.version:=s.version;NEW.snapshot_hash:=p.snapshot_hash;
 NEW.amount_rupiah:=p.price_rupiah;NEW.period_unit:=p.period_unit;NEW.period_count:=p.period_count;
 NEW.started_at:=s.started_at;NEW.ends_at:=s.ends_at;NEW.plan_code:=p.code;NEW.plan_name:=p.name;
 SELECT name INTO STRICT NEW.business_name FROM businesses WHERE id=NEW.business_id;
 NEW.reference:='LAME-INV-'||upper(NEW.id::text);
 RETURN NEW;
END $$;
CREATE TRIGGER saas_invoice_guard BEFORE INSERT ON platform_saas_invoices FOR EACH ROW EXECUTE FUNCTION platform_saas_invoice_guard();
CREATE FUNCTION platform_saas_payment_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE o platform_billing_operations%ROWTYPE;i platform_saas_invoices%ROWTYPE;paid NUMERIC; BEGIN
 SELECT * INTO STRICT o FROM platform_billing_operations WHERE operation_id=NEW.operation_id;
 SELECT * INTO STRICT i FROM platform_saas_invoices WHERE id=NEW.invoice_id AND business_id=NEW.business_id FOR UPDATE;
 SELECT coalesce(sum(amount_rupiah),0) INTO paid FROM platform_saas_payments WHERE invoice_id=i.id AND business_id=i.business_id;
 IF o.kind<>'PAYMENT' OR o.invoice_id<>i.id OR o.business_id<>i.business_id OR NEW.amount_rupiah<=0 OR paid+NEW.amount_rupiah>i.amount_rupiah THEN
 RAISE EXCEPTION 'payment exceeds invoice remainder' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER saas_payment_guard BEFORE INSERT ON platform_saas_payments FOR EACH ROW EXECUTE FUNCTION platform_saas_payment_guard();
CREATE FUNCTION platform_billing_complete() RETURNS trigger LANGUAGE plpgsql AS $$ DECLARE g platform_billing_grants%ROWTYPE; BEGIN
 SELECT * INTO STRICT g FROM platform_billing_grants WHERE id=NEW.grant_id FOR SHARE;
 IF g.revoked_at IS NOT NULL OR g.expires_at<=clock_timestamp()
 OR NOT EXISTS(SELECT 1 FROM platform_billing_audit WHERE action='operation.accept' AND operation_id=NEW.operation_id AND grant_id=NEW.grant_id AND principal_id=NEW.principal_id AND business_id=NEW.business_id AND invoice_id=NEW.invoice_id)
 OR (NEW.kind='ISSUE' AND NOT EXISTS(SELECT 1 FROM platform_saas_invoices WHERE operation_id=NEW.operation_id AND business_id=NEW.business_id))
 OR (NEW.kind='PAYMENT' AND NOT EXISTS(SELECT 1 FROM platform_saas_payments WHERE operation_id=NEW.operation_id AND business_id=NEW.business_id AND invoice_id=NEW.invoice_id)) THEN
 RAISE EXCEPTION 'incomplete billing operation' USING ERRCODE='23514'; END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER billing_complete AFTER INSERT ON platform_billing_operations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION platform_billing_complete();
