-- Internal sales posting only. Neither migration nor runtime activates cutover.
CREATE TABLE customer_receivable_cutovers (
 business_id UUID PRIMARY KEY REFERENCES businesses(id), id UUID NOT NULL CHECK(id<>'00000000-0000-0000-0000-000000000000'),
 approved_by UUID NOT NULL, operator_reference TEXT NOT NULL CHECK(operator_reference ~ '[^[:space:]]'),
 approval_reference TEXT NOT NULL CHECK(approval_reference ~ '[^[:space:]]'), reason TEXT NOT NULL CHECK(reason ~ '[^[:space:]]'),
 plan JSONB NOT NULL, approved_digest TEXT NOT NULL CHECK(approved_digest ~ '^[0-9a-f]{64}$'),
 activated_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(), sealed_transaction xid8 NOT NULL DEFAULT pg_current_xact_id(),
 UNIQUE(business_id,id), FOREIGN KEY(business_id,approved_by) REFERENCES memberships(business_id,user_id)
);
CREATE TABLE sales_finals (
 business_id UUID NOT NULL, sale_id UUID NOT NULL, source_id UUID NOT NULL CHECK(source_id=sale_id),
 operation_id UUID NOT NULL CHECK(operation_id<>'00000000-0000-0000-0000-000000000000'),
 review_id UUID NOT NULL, review_hash TEXT NOT NULL CHECK(review_hash ~ '^[0-9a-f]{64}$'), draft_revision BIGINT NOT NULL,
 customer_id UUID NOT NULL, customer_revision BIGINT NOT NULL, actor_id UUID NOT NULL,
 reason TEXT NOT NULL CHECK(reason ~ '[^[:space:]]' AND octet_length(reason)<=1000),
 canonical TEXT NOT NULL, grand_total_rupiah BIGINT NOT NULL CHECK(grand_total_rupiah>=0),
 accepted_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(), sealed_transaction xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(business_id,sale_id), UNIQUE(business_id,source_id), UNIQUE(business_id,operation_id),
 FOREIGN KEY(business_id,sale_id,draft_revision) REFERENCES sales_drafts(business_id,sale_id,revision),
 FOREIGN KEY(business_id,review_id) REFERENCES sales_reviews(business_id,id),
 FOREIGN KEY(business_id,customer_id,customer_revision) REFERENCES sales_customer_versions(business_id,customer_id,revision),
 FOREIGN KEY(business_id,actor_id) REFERENCES memberships(business_id,user_id)
);
CREATE TABLE customer_receivable_effects (
 business_id UUID NOT NULL REFERENCES customer_receivable_cutovers(business_id), kind TEXT NOT NULL CHECK(kind IN ('OPENING','SALE')),
 source_id UUID NOT NULL, customer_id UUID NOT NULL, amount_rupiah BIGINT NOT NULL CHECK(amount_rupiah>=0),
 actor_id UUID NOT NULL, reason TEXT NOT NULL, posted_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 sealed_transaction xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(business_id,kind,source_id,customer_id),
 FOREIGN KEY(business_id,customer_id) REFERENCES sales_customers(business_id,id),
 FOREIGN KEY(business_id,actor_id) REFERENCES memberships(business_id,user_id)
);
CREATE TABLE customer_receivable_entries (
 business_id UUID NOT NULL, kind TEXT NOT NULL, source_id UUID NOT NULL, customer_id UUID NOT NULL,
 amount_rupiah BIGINT NOT NULL CHECK(amount_rupiah<>0),
 PRIMARY KEY(business_id,kind,source_id,customer_id),
 FOREIGN KEY(business_id,kind,source_id,customer_id) REFERENCES customer_receivable_effects(business_id,kind,source_id,customer_id)
);
CREATE INDEX customer_receivable_balance ON customer_receivable_entries(business_id,customer_id);
CREATE TABLE sales_final_receipts (
 business_id UUID NOT NULL, operation_id UUID NOT NULL, receipt JSONB NOT NULL,
 PRIMARY KEY(business_id,operation_id),
 FOREIGN KEY(business_id,operation_id) REFERENCES sales_finals(business_id,operation_id)
);
DO $$ DECLARE t TEXT; BEGIN
 FOREACH t IN ARRAY ARRAY['customer_receivable_cutovers','sales_finals','customer_receivable_effects','customer_receivable_entries','sales_final_receipts'] LOOP
  EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION sales_immutable()',t||'_immutable',t);
  EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION sales_immutable()',t||'_no_truncate',t);
 END LOOP;
END $$;

-- Every existing customer, even inactive/zero, needs an explicit reconciled amount.
-- Unknown historical credit policy is blocked; no historical sales backfill exists.
CREATE FUNCTION customer_receivable_plan(b UUID, openings JSONB) RETURNS JSONB LANGUAGE SQL STABLE AS $$
 SELECT jsonb_build_object('protocol','customer-opening-v1','business_id',b,'policy','OPENING',
 'customers',coalesce((SELECT jsonb_agg(jsonb_build_object('id',customer_id,'revision',revision) ORDER BY customer_id)
 FROM (SELECT DISTINCT ON(customer_id) customer_id,revision FROM sales_customer_versions WHERE business_id=b ORDER BY customer_id,revision DESC) c),'[]'::jsonb),
 'openings',coalesce((SELECT jsonb_agg(x ORDER BY x->>'customer_id') FROM jsonb_array_elements(openings) x),'[]'::jsonb))
$$;
CREATE FUNCTION customer_receivable_cutover_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE x JSONB;
BEGIN
 PERFORM sales_lock(NEW.business_id,NEW.approved_by);
 IF NOT EXISTS(SELECT 1 FROM memberships WHERE business_id=NEW.business_id AND user_id=NEW.approved_by AND role='OWNER') THEN
  RAISE EXCEPTION 'customer receivable OWNER approval required' USING ERRCODE='42501'; END IF;
 IF jsonb_typeof(NEW.plan->'openings') IS DISTINCT FROM 'array' OR
 NEW.plan IS DISTINCT FROM customer_receivable_plan(NEW.business_id,NEW.plan->'openings') OR
 NEW.approved_digest<>encode(sha256(convert_to(NEW.plan::text,'UTF8')),'hex') THEN
  RAISE EXCEPTION 'stale customer opening approval' USING ERRCODE='23514'; END IF;
 FOR x IN SELECT value FROM jsonb_array_elements(NEW.plan->'openings') LOOP
  IF jsonb_typeof(x)<>'object' OR (SELECT count(*) FROM jsonb_object_keys(x))<>3 OR
   jsonb_typeof(x->'customer_id') IS DISTINCT FROM 'string' OR jsonb_typeof(x->'amount_rupiah') IS DISTINCT FROM 'number' OR
   coalesce(x->>'amount_rupiah','') !~ '^(0|[1-9][0-9]*)$' OR jsonb_typeof(x->'reason') IS DISTINCT FROM 'string' OR
   coalesce(x->>'reason','') !~ '[^[:space:]]' THEN RAISE EXCEPTION 'invalid opening' USING ERRCODE='23514'; END IF;
  PERFORM (x->>'amount_rupiah')::bigint;
  IF NOT EXISTS(SELECT 1 FROM sales_customers WHERE business_id=NEW.business_id AND id=(x->>'customer_id')::uuid) THEN
   RAISE EXCEPTION 'unknown opening customer' USING ERRCODE='23503'; END IF;
 END LOOP;
 IF EXISTS(SELECT 1 FROM jsonb_array_elements(NEW.plan->'openings') item GROUP BY (item->>'customer_id')::uuid HAVING count(*)>1) OR
 EXISTS(SELECT 1 FROM sales_customers c WHERE c.business_id=NEW.business_id AND NOT EXISTS(
  SELECT 1 FROM jsonb_array_elements(NEW.plan->'openings') item WHERE (item->>'customer_id')::uuid=c.id)) THEN
  RAISE EXCEPTION 'explicit opening required for every customer' USING ERRCODE='23514'; END IF;
 NEW.sealed_transaction=pg_current_xact_id(); NEW.activated_at=clock_timestamp(); RETURN NEW;
END $$;
CREATE TRIGGER customer_receivable_cutover_guard BEFORE INSERT ON customer_receivable_cutovers FOR EACH ROW EXECUTE FUNCTION customer_receivable_cutover_guard();

CREATE FUNCTION sales_final_frozen() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 PERFORM sales_lock(NEW.business_id,NEW.actor_id);
 IF EXISTS(SELECT 1 FROM sales_finals WHERE business_id=NEW.business_id AND sale_id=NEW.sale_id) THEN
  RAISE EXCEPTION 'sale already final' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER sales_final_frozen BEFORE INSERT ON sales_drafts FOR EACH ROW EXECUTE FUNCTION sales_final_frozen();
CREATE TRIGGER sales_final_frozen BEFORE INSERT ON sales_reviews FOR EACH ROW EXECUTE FUNCTION sales_final_frozen();

CREATE FUNCTION sales_final_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE r sales_reviews; expected RECORD;
BEGIN
 PERFORM sales_lock(NEW.business_id,NEW.actor_id);
 IF NOT EXISTS(SELECT 1 FROM inventory_cutovers WHERE business_id=NEW.business_id AND sealed_transaction<>pg_current_xact_id()) THEN
  RAISE EXCEPTION 'INVENTORY_INACTIVE' USING ERRCODE='23514', CONSTRAINT='inventory_inactive'; END IF;
 IF NOT EXISTS(SELECT 1 FROM customer_receivable_cutovers WHERE business_id=NEW.business_id AND sealed_transaction<>pg_current_xact_id()) THEN
  RAISE EXCEPTION 'CUSTOMER_RECEIVABLE_INACTIVE' USING ERRCODE='23514', CONSTRAINT='customer_receivable_inactive'; END IF;
 SELECT * INTO r FROM sales_reviews WHERE business_id=NEW.business_id AND id=NEW.review_id;
 IF NOT FOUND OR (r.sale_id,r.draft_revision,r.customer_id,r.actor_id,r.review_hash) IS DISTINCT FROM
  (NEW.sale_id,NEW.draft_revision,NEW.customer_id,NEW.actor_id,NEW.review_hash) OR
  r.draft_revision IS DISTINCT FROM (SELECT max(revision) FROM sales_drafts WHERE business_id=NEW.business_id AND sale_id=NEW.sale_id) OR
  r.id IS DISTINCT FROM (SELECT id FROM sales_reviews WHERE business_id=NEW.business_id AND sale_id=NEW.sale_id ORDER BY created_at DESC,id DESC LIMIT 1) THEN
  RAISE EXCEPTION 'stale or mismatched sales review' USING ERRCODE='23514'; END IF;
 SELECT * INTO STRICT expected FROM sales_review_document(NEW.business_id,NEW.sale_id,NEW.draft_revision);
 IF (r.canonical,r.customer_id,r.customer_revision,r.grand_total_rupiah) IS DISTINCT FROM
  (expected.canonical,expected.customer_id,expected.customer_revision,expected.total) THEN
  RAISE EXCEPTION 'stale commercial snapshot' USING ERRCODE='23514'; END IF;
 NEW.customer_revision=r.customer_revision; NEW.canonical=r.canonical; NEW.grand_total_rupiah=r.grand_total_rupiah;
 NEW.accepted_at=clock_timestamp(); NEW.sealed_transaction=pg_current_xact_id(); RETURN NEW;
END $$;
CREATE TRIGGER sales_final_guard BEFORE INSERT ON sales_finals FOR EACH ROW EXECUTE FUNCTION sales_final_guard();

-- Preserve the original M3 source validator unchanged for all original kinds.
ALTER TABLE inventory_sources DROP CONSTRAINT inventory_sources_kind_check;
ALTER TABLE inventory_sources ADD CONSTRAINT inventory_sources_kind_check CHECK(kind IN ('OPENING','PURCHASE_IN','PURCHASE_ADJUSTMENT','PRICE_ONLY','SORT','SHRINKAGE','SALE_OUT'));
ALTER TABLE inventory_sources DROP CONSTRAINT inventory_sources_check;
ALTER TABLE inventory_sources ADD CONSTRAINT inventory_sources_check CHECK(
 (kind IN ('OPENING','SORT','SHRINKAGE','SALE_OUT') AND purchase_version_id IS NULL) OR
 (kind IN ('PURCHASE_IN','PURCHASE_ADJUSTMENT','PRICE_ONLY') AND purchase_version_id IS NOT NULL AND source_id=purchase_version_id));
DROP TRIGGER inventory_source_guard ON inventory_sources;
CREATE TRIGGER inventory_source_guard BEFORE INSERT ON inventory_sources FOR EACH ROW WHEN(NEW.kind<>'SALE_OUT') EXECUTE FUNCTION inventory_source_guard();
CREATE FUNCTION sales_inventory_source_guard() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 PERFORM sales_lock(NEW.business_id,NEW.actor_id);
 IF NOT EXISTS(SELECT 1 FROM sales_finals f WHERE f.business_id=NEW.business_id AND f.source_id=NEW.source_id
 AND (f.actor_id,f.reason)=(NEW.actor_id,NEW.reason) AND f.sealed_transaction=pg_current_xact_id()) THEN
  RAISE EXCEPTION 'SALE_OUT requires sealed final sale' USING ERRCODE='23514'; END IF;
 NEW.sealed_transaction=pg_current_xact_id(); NEW.posted_at=clock_timestamp(); RETURN NEW;
END $$;
CREATE TRIGGER sales_inventory_source_guard BEFORE INSERT ON inventory_sources FOR EACH ROW WHEN(NEW.kind='SALE_OUT') EXECUTE FUNCTION sales_inventory_source_guard();
ALTER FUNCTION inventory_expected(UUID,UUID) RENAME TO inventory_expected_before_sales;
CREATE FUNCTION inventory_expected(b UUID,s UUID) RETURNS TABLE(commodity_id UUID,grade_id UUID,grams NUMERIC) LANGUAGE SQL STABLE AS $$
 SELECT * FROM inventory_expected_before_sales(b,s)
 UNION ALL
 SELECT l.commodity_id,l.grade_id,-sum(l.grams::numeric)
 FROM inventory_sources i JOIN sales_finals f ON (f.business_id,f.source_id)=(i.business_id,i.source_id)
 JOIN sales_draft_segments l ON (l.business_id,l.sale_id,l.draft_revision)=(f.business_id,f.sale_id,f.draft_revision)
 WHERE i.business_id=b AND i.source_id=s AND i.kind='SALE_OUT' GROUP BY l.commodity_id,l.grade_id
$$;

CREATE FUNCTION customer_receivable_effect_guard() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 PERFORM sales_lock(NEW.business_id,NEW.actor_id);
 IF NEW.kind='SALE' THEN
  IF NOT EXISTS(SELECT 1 FROM sales_finals f WHERE f.business_id=NEW.business_id AND f.source_id=NEW.source_id AND
   (f.customer_id,f.grand_total_rupiah,f.actor_id,f.reason)=(NEW.customer_id,NEW.amount_rupiah,NEW.actor_id,NEW.reason) AND f.sealed_transaction=pg_current_xact_id()) THEN
   RAISE EXCEPTION 'receivable differs from sealed sale' USING ERRCODE='23514'; END IF;
 ELSE
  IF NOT EXISTS(SELECT 1 FROM customer_receivable_cutovers c CROSS JOIN LATERAL jsonb_array_elements(c.plan->'openings') x
   WHERE c.business_id=NEW.business_id AND c.id=NEW.source_id AND c.approved_by=NEW.actor_id AND c.sealed_transaction=pg_current_xact_id()
   AND ((x->>'customer_id')::uuid,(x->>'amount_rupiah')::bigint,x->>'reason')=(NEW.customer_id,NEW.amount_rupiah,NEW.reason)) THEN
   RAISE EXCEPTION 'opening differs from sealed approval' USING ERRCODE='23514'; END IF;
 END IF;
 NEW.sealed_transaction=pg_current_xact_id(); NEW.posted_at=clock_timestamp(); RETURN NEW;
END $$;
CREATE TRIGGER customer_receivable_effect_guard BEFORE INSERT ON customer_receivable_effects FOR EACH ROW EXECUTE FUNCTION customer_receivable_effect_guard();
CREATE FUNCTION customer_receivable_entry_guard() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM customer_receivable_effects e WHERE
  (e.business_id,e.kind,e.source_id,e.customer_id,e.amount_rupiah)=(NEW.business_id,NEW.kind,NEW.source_id,NEW.customer_id,NEW.amount_rupiah)
  AND e.sealed_transaction=pg_current_xact_id()) THEN RAISE EXCEPTION 'entry differs from sealed effect' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER customer_receivable_entry_guard BEFORE INSERT ON customer_receivable_entries FOR EACH ROW EXECUTE FUNCTION customer_receivable_entry_guard();
CREATE FUNCTION customer_receivable_effect_post() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NEW.amount_rupiah<>0 THEN
  INSERT INTO customer_receivable_entries VALUES(NEW.business_id,NEW.kind,NEW.source_id,NEW.customer_id,NEW.amount_rupiah);
 END IF;
 PERFORM sum(amount_rupiah)::bigint FROM customer_receivable_entries WHERE business_id=NEW.business_id AND customer_id=NEW.customer_id;
 RETURN NULL;
END $$;
CREATE TRIGGER customer_receivable_effect_post AFTER INSERT ON customer_receivable_effects FOR EACH ROW EXECUTE FUNCTION customer_receivable_effect_post();
CREATE FUNCTION customer_receivable_effect_complete() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NEW.amount_rupiah<>0 AND NOT EXISTS(SELECT 1 FROM customer_receivable_entries WHERE
  (business_id,kind,source_id,customer_id,amount_rupiah)=(NEW.business_id,NEW.kind,NEW.source_id,NEW.customer_id,NEW.amount_rupiah)) THEN
  RAISE EXCEPTION 'missing receivable entry' USING ERRCODE='23514'; END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER customer_receivable_effect_complete AFTER INSERT ON customer_receivable_effects DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION customer_receivable_effect_complete();
CREATE FUNCTION customer_receivable_cutover_post() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 INSERT INTO customer_receivable_effects(business_id,kind,source_id,customer_id,amount_rupiah,actor_id,reason)
 SELECT NEW.business_id,'OPENING',NEW.id,(x->>'customer_id')::uuid,(x->>'amount_rupiah')::bigint,NEW.approved_by,x->>'reason'
 FROM jsonb_array_elements(NEW.plan->'openings') x;
 RETURN NULL;
END $$;
CREATE TRIGGER customer_receivable_cutover_post AFTER INSERT ON customer_receivable_cutovers FOR EACH ROW EXECUTE FUNCTION customer_receivable_cutover_post();

CREATE FUNCTION sales_final_receipt_document(b UUID, op UUID) RETURNS JSONB LANGUAGE SQL STABLE AS $$
 SELECT jsonb_build_object('business_id',business_id,'sale_id',sale_id,'source_id',source_id,'operation_id',operation_id,
 'review_id',review_id,'review_hash',review_hash,'draft_revision',draft_revision,'customer_id',customer_id,'customer_revision',customer_revision,
 'actor_id',actor_id,'reason',reason,'grand_total_rupiah',grand_total_rupiah,'accepted_at',accepted_at,'status','FINALIZED')
 FROM sales_finals WHERE business_id=b AND operation_id=op
$$;
CREATE FUNCTION sales_final_receipt_guard() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM sales_finals WHERE business_id=NEW.business_id AND operation_id=NEW.operation_id AND sealed_transaction=pg_current_xact_id()) OR
 NEW.receipt IS DISTINCT FROM sales_final_receipt_document(NEW.business_id,NEW.operation_id) THEN
  RAISE EXCEPTION 'receipt differs from final sale' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER sales_final_receipt_guard BEFORE INSERT ON sales_final_receipts FOR EACH ROW EXECUTE FUNCTION sales_final_receipt_guard();
CREATE FUNCTION sales_final_post() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 INSERT INTO inventory_sources(business_id,source_id,kind,actor_id,reason) VALUES(NEW.business_id,NEW.source_id,'SALE_OUT',NEW.actor_id,NEW.reason);
 INSERT INTO customer_receivable_effects(business_id,kind,source_id,customer_id,amount_rupiah,actor_id,reason)
 VALUES(NEW.business_id,'SALE',NEW.source_id,NEW.customer_id,NEW.grand_total_rupiah,NEW.actor_id,NEW.reason);
 INSERT INTO sales_final_receipts VALUES(NEW.business_id,NEW.operation_id,sales_final_receipt_document(NEW.business_id,NEW.operation_id));
 RETURN NULL;
END $$;
CREATE TRIGGER sales_final_post AFTER INSERT ON sales_finals FOR EACH ROW EXECUTE FUNCTION sales_final_post();

-- Deferred checks also reject trigger-suppressed/missing legs, including zero sales.
CREATE FUNCTION sales_final_complete() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM sales_final_receipts WHERE business_id=NEW.business_id AND operation_id=NEW.operation_id) OR
 NOT EXISTS(SELECT 1 FROM inventory_sources WHERE business_id=NEW.business_id AND source_id=NEW.source_id AND kind='SALE_OUT') OR
 NOT EXISTS(SELECT 1 FROM customer_receivable_effects WHERE business_id=NEW.business_id AND kind='SALE' AND source_id=NEW.source_id AND customer_id=NEW.customer_id) OR
 (NEW.grand_total_rupiah<>0 AND NOT EXISTS(SELECT 1 FROM customer_receivable_entries WHERE business_id=NEW.business_id AND kind='SALE' AND source_id=NEW.source_id AND customer_id=NEW.customer_id)) OR
 EXISTS(SELECT 1 FROM inventory_expected(NEW.business_id,NEW.source_id) e WHERE NOT EXISTS(SELECT 1 FROM inventory_movements m
  WHERE (m.business_id,m.source_id,m.commodity_id,m.grade_id,m.quantity_grams)=(NEW.business_id,NEW.source_id,e.commodity_id,e.grade_id,e.grams))) THEN
  RAISE EXCEPTION 'incomplete atomic sales posting' USING ERRCODE='23514'; END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER sales_final_complete AFTER INSERT ON sales_finals DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION sales_final_complete();
CREATE FUNCTION customer_receivable_cutover_complete() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NEW.plan IS DISTINCT FROM customer_receivable_plan(NEW.business_id,NEW.plan->'openings') OR
 EXISTS(SELECT 1 FROM jsonb_array_elements(NEW.plan->'openings') x WHERE NOT EXISTS(SELECT 1 FROM customer_receivable_effects e
  WHERE (e.business_id,e.kind,e.source_id,e.customer_id)=(NEW.business_id,'OPENING',NEW.id,(x->>'customer_id')::uuid))) THEN
  RAISE EXCEPTION 'incomplete customer opening' USING ERRCODE='23514'; END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER customer_receivable_cutover_complete AFTER INSERT ON customer_receivable_cutovers DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION customer_receivable_cutover_complete();
