-- No INSERT/backfill/activation is performed by this migration. No cutover row
-- means DISABLED. An internal supervised transaction must approve the entire
-- historical manifest using exactly one policy before any posting is permitted.
CREATE TABLE supplier_financial_cutovers (
 business_id UUID PRIMARY KEY REFERENCES businesses(id), id UUID NOT NULL,
 state TEXT NOT NULL CHECK(state IN ('PREPARED','ACTIVE')),
 policy TEXT NOT NULL CHECK(policy IN ('BACKFILL','OPENING')),
 approved_digest TEXT NOT NULL CHECK(approved_digest ~ '^[0-9a-f]{64}$'),
 approved_by UUID NOT NULL, operator_reference TEXT NOT NULL CHECK(length(trim(operator_reference)) BETWEEN 1 AND 500),
 approval_reference TEXT NOT NULL CHECK(length(trim(approval_reference)) BETWEEN 1 AND 500),
 reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500),
 activated_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 sealed_transaction xid8 NOT NULL DEFAULT pg_current_xact_id(),
 UNIQUE(business_id,id), FOREIGN KEY(business_id,approved_by) REFERENCES memberships(business_id,user_id)
);
CREATE TABLE supplier_financial_history (
 business_id UUID NOT NULL, version_id UUID NOT NULL, cutover_id UUID NOT NULL,
 PRIMARY KEY(business_id,version_id),
 FOREIGN KEY(business_id,cutover_id) REFERENCES supplier_financial_cutovers(business_id,id),
 FOREIGN KEY(business_id,version_id) REFERENCES purchase_versions(business_id,id)
);
CREATE TABLE supplier_opening_positions (
 business_id UUID NOT NULL, supplier_id UUID NOT NULL, cutover_id UUID NOT NULL,
 supplier_kind TEXT NOT NULL DEFAULT 'SUPPLIER' CHECK(supplier_kind='SUPPLIER'),
 payable_rupiah BIGINT NOT NULL, advance_rupiah BIGINT NOT NULL CHECK(advance_rupiah>=0),
 reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500),
 PRIMARY KEY(business_id,supplier_id),
 FOREIGN KEY(business_id,cutover_id) REFERENCES supplier_financial_cutovers(business_id,id),
 FOREIGN KEY(business_id,supplier_id,supplier_kind) REFERENCES weighing_catalog(business_id,id,kind)
);
CREATE TABLE supplier_financial_effects (
 business_id UUID NOT NULL, kind TEXT NOT NULL CHECK(kind IN ('PURCHASE_BASE','PURCHASE_ADJUSTMENT','PAYMENT','ADVANCE','ADVANCE_APPLICATION','OPENING')),
 source_id UUID NOT NULL, operation_id UUID NOT NULL, supplier_id UUID NOT NULL,
 supplier_kind TEXT NOT NULL DEFAULT 'SUPPLIER' CHECK(supplier_kind='SUPPLIER'),
 purchase_version_id UUID, advance_kind TEXT, advance_source_id UUID,
 payable_delta BIGINT NOT NULL, advance_delta BIGINT NOT NULL,
 actor_id UUID NOT NULL, reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500),
 posted_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 sealed_transaction xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(business_id,kind,source_id), UNIQUE(business_id,kind,operation_id),
 UNIQUE(business_id,kind,source_id,supplier_id),
 FOREIGN KEY(business_id) REFERENCES supplier_financial_cutovers(business_id),
 FOREIGN KEY(business_id,supplier_id,supplier_kind) REFERENCES weighing_catalog(business_id,id,kind),
 FOREIGN KEY(business_id,actor_id) REFERENCES memberships(business_id,user_id),
 FOREIGN KEY(business_id,purchase_version_id) REFERENCES purchase_versions(business_id,id),
 FOREIGN KEY(business_id,advance_kind,advance_source_id,supplier_id) REFERENCES supplier_financial_effects(business_id,kind,source_id,supplier_id),
 CHECK((kind IN ('PURCHASE_BASE','PURCHASE_ADJUSTMENT'))=(purchase_version_id IS NOT NULL)),
 CHECK(purchase_version_id IS NULL OR (source_id=purchase_version_id AND operation_id=source_id)),
 CHECK((kind='ADVANCE_APPLICATION')=(advance_source_id IS NOT NULL)),
 CHECK((advance_kind IS NULL)=(advance_source_id IS NULL)),
 CHECK(advance_kind IS NULL OR advance_kind IN ('ADVANCE','OPENING')),
 CHECK((kind='PURCHASE_BASE' AND payable_delta>=0 AND advance_delta=0)
    OR (kind='PURCHASE_ADJUSTMENT' AND advance_delta=0)
    OR (kind='PAYMENT' AND payable_delta<0 AND advance_delta=0)
    OR (kind='ADVANCE' AND payable_delta=0 AND advance_delta>0)
    OR (kind='ADVANCE_APPLICATION' AND payable_delta<0 AND advance_delta=payable_delta)
    OR (kind='OPENING' AND advance_delta>=0))
);
CREATE UNIQUE INDEX supplier_purchase_effect_once ON supplier_financial_effects(business_id,purchase_version_id) WHERE purchase_version_id IS NOT NULL;
CREATE TABLE supplier_ledger_entries (
 business_id UUID NOT NULL, kind TEXT NOT NULL, source_id UUID NOT NULL, supplier_id UUID NOT NULL,
 account TEXT NOT NULL CHECK(account IN ('PAYABLE','ADVANCE')), amount_rupiah BIGINT NOT NULL CHECK(amount_rupiah<>0),
 posted_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(business_id,kind,source_id,account),
 FOREIGN KEY(business_id,kind,source_id,supplier_id) REFERENCES supplier_financial_effects(business_id,kind,source_id,supplier_id)
);
CREATE INDEX supplier_ledger_position ON supplier_ledger_entries(business_id,supplier_id,account);

CREATE FUNCTION supplier_ledger_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'supplier financial history is immutable' USING ERRCODE='23514'; END $$;
DO $$ DECLARE t TEXT; BEGIN
 FOREACH t IN ARRAY ARRAY['supplier_financial_history','supplier_opening_positions','supplier_financial_effects','supplier_ledger_entries'] LOOP
  EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION supplier_ledger_immutable()',t||'_immutable',t);
 END LOOP;
 FOREACH t IN ARRAY ARRAY['supplier_financial_cutovers','supplier_financial_history','supplier_opening_positions','supplier_financial_effects','supplier_ledger_entries'] LOOP
  EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION supplier_ledger_immutable()',t||'_no_truncate',t);
 END LOOP;
END $$;

CREATE FUNCTION supplier_cutover_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN RAISE EXCEPTION 'cutover immutable' USING ERRCODE='23514'; END IF;
 PERFORM 1 FROM businesses WHERE id=NEW.business_id FOR UPDATE;
 IF TG_OP='INSERT' THEN
  PERFORM 1 FROM memberships WHERE business_id=NEW.business_id AND user_id=NEW.approved_by AND role='OWNER' FOR SHARE;
  IF NEW.state<>'PREPARED' OR NOT FOUND THEN
   RAISE EXCEPTION 'explicit owner approval required' USING ERRCODE='23514';
  END IF;
  NEW.sealed_transaction=pg_current_xact_id(); NEW.activated_at=clock_timestamp();
 ELSE
  IF OLD.state<>'PREPARED' OR NEW.state<>'ACTIVE' OR OLD.sealed_transaction<>pg_current_xact_id()
   OR (to_jsonb(NEW)-'state') IS DISTINCT FROM (to_jsonb(OLD)-'state') THEN
   RAISE EXCEPTION 'cutover can only activate once in its preparation transaction' USING ERRCODE='23514';
  END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER supplier_cutover_guard BEFORE INSERT OR UPDATE OR DELETE ON supplier_financial_cutovers FOR EACH ROW EXECUTE FUNCTION supplier_cutover_guard();
CREATE FUNCTION supplier_cutover_child_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE c supplier_financial_cutovers;
BEGIN
 SELECT * INTO c FROM supplier_financial_cutovers WHERE business_id=NEW.business_id AND id=NEW.cutover_id;
 IF c.sealed_transaction IS DISTINCT FROM pg_current_xact_id() OR c.state<>'PREPARED'
  OR (TG_TABLE_NAME='supplier_opening_positions' AND c.policy<>'OPENING') THEN
  RAISE EXCEPTION 'cutover manifest sealed or policy mismatch' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER supplier_history_guard BEFORE INSERT ON supplier_financial_history FOR EACH ROW EXECUTE FUNCTION supplier_cutover_child_guard();
CREATE TRIGGER supplier_opening_guard BEFORE INSERT ON supplier_opening_positions FOR EACH ROW EXECUTE FUNCTION supplier_cutover_child_guard();

-- Same canonical bytes as Go: fixed UUID/enum/integer fields, sorted IDs and
-- UTF-8 reason encoded as hex. No timestamps or transport retry IDs in approval.
CREATE FUNCTION supplier_cutover_canonical(b UUID) RETURNS TEXT LANGUAGE SQL STABLE AS $$
 SELECT 'supplier-cutover-v1'||chr(10)||c.business_id::text||chr(10)||c.policy||chr(10)||
 coalesce((SELECT string_agg('V|'||v.id::text||'|'||v.purchase_id::text||'|'||p.supplier_id::text||'|'||v.kind||'|'||v.review_hash||'|'||
 (CASE WHEN v.kind='BASE_FINAL' THEN v.grand_total_rupiah ELSE v.delta_rupiah END)::text||chr(10),'' ORDER BY v.id)
 FROM supplier_financial_history h JOIN purchase_versions v ON (v.business_id,v.id)=(h.business_id,h.version_id)
 JOIN purchases p ON (p.business_id,p.id)=(v.business_id,v.purchase_id) WHERE h.business_id=b),'')||
 coalesce((SELECT string_agg('O|'||o.supplier_id::text||'|'||o.payable_rupiah::text||'|'||o.advance_rupiah::text||'|'||encode(convert_to(o.reason,'UTF8'),'hex')||chr(10),'' ORDER BY o.supplier_id)
 FROM supplier_opening_positions o WHERE o.business_id=b),'')
 FROM supplier_financial_cutovers c WHERE c.business_id=b
$$;

CREATE FUNCTION supplier_effect_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE c supplier_financial_cutovers; v purchase_versions; o supplier_opening_positions;
 expected BIGINT; supplier UUID; p NUMERIC; a NUMERIC; remaining NUMERIC;
BEGIN
 PERFORM 1 FROM businesses WHERE id=NEW.business_id FOR UPDATE;
 SELECT * INTO c FROM supplier_financial_cutovers WHERE business_id=NEW.business_id;
 IF c.state IS DISTINCT FROM 'ACTIVE' THEN RAISE EXCEPTION 'financial posting disabled' USING ERRCODE='23514'; END IF;
 IF NEW.purchase_version_id IS NOT NULL THEN
  SELECT * INTO v FROM purchase_versions WHERE business_id=NEW.business_id AND id=NEW.purchase_version_id;
  SELECT supplier_id INTO supplier FROM purchases WHERE business_id=v.business_id AND id=v.purchase_id;
  expected=CASE WHEN v.kind='BASE_FINAL' THEN v.grand_total_rupiah ELSE v.delta_rupiah END;
  IF (NEW.kind,NEW.supplier_id,NEW.payable_delta,NEW.actor_id) IS DISTINCT FROM
    (CASE WHEN v.kind='BASE_FINAL' THEN 'PURCHASE_BASE' ELSE 'PURCHASE_ADJUSTMENT' END,supplier,expected,v.user_id)
    OR (c.policy='OPENING' AND EXISTS(SELECT 1 FROM supplier_financial_history WHERE business_id=NEW.business_id AND version_id=v.id)) THEN
   RAISE EXCEPTION 'purchase effect differs from accepted source or is excluded' USING ERRCODE='23514';
  END IF;
 ELSIF NEW.kind='OPENING' THEN
  SELECT * INTO o FROM supplier_opening_positions WHERE business_id=NEW.business_id AND supplier_id=NEW.supplier_id;
  IF c.policy<>'OPENING' OR c.sealed_transaction<>pg_current_xact_id() OR
   (NEW.source_id,NEW.operation_id,NEW.payable_delta,NEW.advance_delta,NEW.actor_id,NEW.reason) IS DISTINCT FROM
   (o.supplier_id,o.supplier_id,o.payable_rupiah,o.advance_rupiah,c.approved_by,o.reason) THEN
   RAISE EXCEPTION 'opening position not approved in cutover' USING ERRCODE='23514';
  END IF;
 ELSE
  PERFORM 1 FROM memberships WHERE business_id=NEW.business_id AND user_id=NEW.actor_id AND role IN ('OWNER','ADMIN') FOR SHARE;
  IF NOT FOUND THEN
   RAISE EXCEPTION 'financial actor not authorized' USING ERRCODE='23514';
  END IF;
 END IF;
 SELECT coalesce(sum(amount_rupiah) FILTER(WHERE account='PAYABLE'),0),coalesce(sum(amount_rupiah) FILTER(WHERE account='ADVANCE'),0)
 INTO p,a FROM supplier_ledger_entries WHERE business_id=NEW.business_id AND supplier_id=NEW.supplier_id;
 IF NEW.kind='ADVANCE_APPLICATION' THEN
  SELECT e.advance_delta::numeric+coalesce((SELECT sum(x.advance_delta) FROM supplier_financial_effects x WHERE x.business_id=e.business_id AND x.advance_kind=e.kind AND x.advance_source_id=e.source_id),0)
  INTO remaining FROM supplier_financial_effects e WHERE e.business_id=NEW.business_id AND e.kind=NEW.advance_kind AND e.source_id=NEW.advance_source_id AND e.supplier_id=NEW.supplier_id;
  IF remaining IS NULL OR -NEW.advance_delta::numeric>remaining OR -NEW.payable_delta::numeric>p THEN
   RAISE EXCEPTION 'advance unavailable or exceeds payable' USING ERRCODE='23514';
  END IF;
 END IF;
 -- NUMERIC only for exact wide intermediates. Persisted entries remain BIGINT.
 p=p+NEW.payable_delta; a=a+NEW.advance_delta;
 IF a<0 THEN RAISE EXCEPTION 'negative available advance' USING ERRCODE='23514'; END IF;
 PERFORM p::bigint,a::bigint,(p-a)::bigint;
 NEW.sealed_transaction=pg_current_xact_id(); NEW.posted_at=clock_timestamp();
 RETURN NEW;
END $$;
CREATE TRIGGER supplier_effect_guard BEFORE INSERT ON supplier_financial_effects FOR EACH ROW EXECUTE FUNCTION supplier_effect_guard();

CREATE FUNCTION supplier_entry_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE e supplier_financial_effects;
BEGIN
 SELECT * INTO e FROM supplier_financial_effects WHERE business_id=NEW.business_id AND kind=NEW.kind AND source_id=NEW.source_id;
 IF e.sealed_transaction IS DISTINCT FROM pg_current_xact_id() OR NEW.amount_rupiah IS DISTINCT FROM
   (CASE WHEN NEW.account='PAYABLE' THEN e.payable_delta WHEN NEW.account='ADVANCE' THEN e.advance_delta END) THEN
  RAISE EXCEPTION 'ledger leg differs from sealed effect' USING ERRCODE='23514';
 END IF;
 NEW.posted_at=e.posted_at; RETURN NEW;
END $$;
CREATE TRIGGER supplier_entry_guard BEFORE INSERT ON supplier_ledger_entries FOR EACH ROW EXECUTE FUNCTION supplier_entry_guard();
CREATE FUNCTION supplier_effect_entries() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO supplier_ledger_entries(business_id,kind,source_id,supplier_id,account,amount_rupiah)
 SELECT NEW.business_id,NEW.kind,NEW.source_id,NEW.supplier_id,x.account,x.amount
 FROM (VALUES('PAYABLE',NEW.payable_delta),('ADVANCE',NEW.advance_delta)) x(account,amount) WHERE x.amount<>0;
 RETURN NULL;
END $$;
CREATE TRIGGER supplier_effect_entries AFTER INSERT ON supplier_financial_effects FOR EACH ROW EXECUTE FUNCTION supplier_effect_entries();

CREATE FUNCTION supplier_post_purchase(b UUID, version UUID) RETURNS TEXT LANGUAGE plpgsql AS $$
DECLARE c supplier_financial_cutovers; v purchase_versions; supplier UUID;
BEGIN
 PERFORM 1 FROM businesses WHERE id=b FOR UPDATE;
 SELECT * INTO v FROM purchase_versions WHERE business_id=b AND id=version;
 IF NOT FOUND THEN RAISE EXCEPTION 'unknown scoped purchase version' USING ERRCODE='23503'; END IF;
 SELECT * INTO c FROM supplier_financial_cutovers WHERE business_id=b;
 IF c.state IS DISTINCT FROM 'ACTIVE' THEN RETURN 'DISABLED'; END IF;
 IF c.policy='OPENING' AND EXISTS(SELECT 1 FROM supplier_financial_history WHERE business_id=b AND version_id=version) THEN RETURN 'EXCLUDED'; END IF;
 IF EXISTS(SELECT 1 FROM supplier_financial_effects WHERE business_id=b AND purchase_version_id=version) THEN RETURN 'ALREADY_POSTED'; END IF;
 SELECT supplier_id INTO supplier FROM purchases WHERE business_id=b AND id=v.purchase_id;
 INSERT INTO supplier_financial_effects(business_id,kind,source_id,operation_id,supplier_id,purchase_version_id,payable_delta,advance_delta,actor_id,reason)
 VALUES(b,CASE WHEN v.kind='BASE_FINAL' THEN 'PURCHASE_BASE' ELSE 'PURCHASE_ADJUSTMENT' END,version,version,supplier,version,
 CASE WHEN v.kind='BASE_FINAL' THEN v.grand_total_rupiah ELSE v.delta_rupiah END,0,v.user_id,'Accepted purchase version');
 RETURN 'POSTED';
END $$;
CREATE FUNCTION supplier_purchase_posting() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 -- Deferred: original purchase completeness/receipt transaction stays atomic.
 PERFORM supplier_post_purchase(NEW.business_id,NEW.id); RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER supplier_purchase_posting AFTER INSERT ON purchase_versions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION supplier_purchase_posting();

CREATE FUNCTION supplier_cutover_complete() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE c supplier_financial_cutovers;
BEGIN
 SELECT * INTO c FROM supplier_financial_cutovers WHERE business_id=NEW.business_id;
 IF c.state<>'ACTIVE' OR c.approved_digest<>encode(sha256(convert_to(supplier_cutover_canonical(c.business_id),'UTF8')),'hex') THEN
  RAISE EXCEPTION 'cutover incomplete or approval digest differs' USING ERRCODE='23514';
 END IF;
 -- All history, not just the latest total: no cherry-picking base vs adjustment.
 -- Activation and purchase writes may not share a transaction. Business lock
 -- serializes ordinary API writes with this boundary; timestamps never classify.
 IF EXISTS(SELECT 1 FROM purchase_versions v WHERE v.business_id=c.business_id AND
   (v.sealed_transaction=pg_current_xact_id() OR NOT EXISTS(SELECT 1 FROM supplier_financial_history h WHERE h.business_id=v.business_id AND h.version_id=v.id))) THEN
  RAISE EXCEPTION 'cutover must classify entire committed purchase history' USING ERRCODE='23514';
 END IF;
 IF c.policy='BACKFILL' THEN
  IF EXISTS(SELECT 1 FROM supplier_opening_positions WHERE business_id=c.business_id) OR EXISTS(
   SELECT 1 FROM supplier_financial_history h WHERE h.business_id=c.business_id AND NOT EXISTS(
    SELECT 1 FROM supplier_financial_effects e WHERE e.business_id=h.business_id AND e.purchase_version_id=h.version_id)) THEN
   RAISE EXCEPTION 'backfill incomplete or mixed with opening' USING ERRCODE='23514';
  END IF;
 ELSE
  IF EXISTS(SELECT 1 FROM supplier_financial_history h JOIN supplier_financial_effects e ON e.business_id=h.business_id AND e.purchase_version_id=h.version_id WHERE h.business_id=c.business_id)
   OR EXISTS(SELECT 1 FROM supplier_opening_positions o WHERE o.business_id=c.business_id AND NOT EXISTS(
    SELECT 1 FROM supplier_financial_effects e WHERE e.business_id=o.business_id AND e.supplier_id=o.supplier_id AND e.kind='OPENING'))
   OR EXISTS(SELECT 1 FROM supplier_financial_history h JOIN purchase_versions v ON (v.business_id,v.id)=(h.business_id,h.version_id)
    JOIN purchases p ON (p.business_id,p.id)=(v.business_id,v.purchase_id) WHERE h.business_id=c.business_id AND NOT EXISTS(
     SELECT 1 FROM supplier_opening_positions o WHERE o.business_id=c.business_id AND o.supplier_id=p.supplier_id)) THEN
   RAISE EXCEPTION 'opening must explicitly reconcile every historical supplier, including zero' USING ERRCODE='23514';
  END IF;
 END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER supplier_cutover_complete AFTER INSERT OR UPDATE ON supplier_financial_cutovers DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION supplier_cutover_complete();
