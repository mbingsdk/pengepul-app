-- Inventory is independently disabled until an explicit reviewed opening cutover.
CREATE TABLE inventory_cutovers (
 business_id UUID PRIMARY KEY REFERENCES businesses(id), id UUID NOT NULL,
 policy TEXT NOT NULL CHECK(policy='OPENING'),
 approved_by UUID NOT NULL, operator_reference TEXT NOT NULL CHECK(length(trim(operator_reference))>0),
 approval_reference TEXT NOT NULL CHECK(length(trim(approval_reference))>0),
 reason TEXT NOT NULL CHECK(length(trim(reason))>0),
 plan JSONB NOT NULL, approved_digest TEXT NOT NULL CHECK(approved_digest ~ '^[0-9a-f]{64}$'),
 activated_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 sealed_transaction xid8 NOT NULL DEFAULT pg_current_xact_id(),
 UNIQUE(business_id,id), FOREIGN KEY(business_id,approved_by) REFERENCES memberships(business_id,user_id)
);
CREATE TABLE inventory_excluded_versions (
 business_id UUID NOT NULL REFERENCES inventory_cutovers(business_id), version_id UUID NOT NULL,
 PRIMARY KEY(business_id,version_id),
 FOREIGN KEY(business_id,version_id) REFERENCES purchase_versions(business_id,id)
);
CREATE TABLE inventory_sources (
 business_id UUID NOT NULL REFERENCES inventory_cutovers(business_id), source_id UUID NOT NULL,
 kind TEXT NOT NULL CHECK(kind IN ('OPENING','PURCHASE_IN','PURCHASE_ADJUSTMENT','PRICE_ONLY')),
 purchase_version_id UUID, actor_id UUID NOT NULL, reason TEXT NOT NULL,
 posted_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 sealed_transaction xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(business_id,source_id), UNIQUE(business_id,purchase_version_id),
 FOREIGN KEY(business_id,purchase_version_id) REFERENCES purchase_versions(business_id,id),
 FOREIGN KEY(business_id,actor_id) REFERENCES memberships(business_id,user_id),
 CHECK((kind='OPENING' AND purchase_version_id IS NULL) OR
       (kind<>'OPENING' AND purchase_version_id IS NOT NULL AND source_id=purchase_version_id))
);
CREATE TABLE inventory_movements (
 business_id UUID NOT NULL, source_id UUID NOT NULL, commodity_id UUID NOT NULL, grade_id UUID NOT NULL,
 quantity_grams BIGINT NOT NULL CHECK(quantity_grams<>0),
 PRIMARY KEY(business_id,source_id,commodity_id,grade_id),
 FOREIGN KEY(business_id,source_id) REFERENCES inventory_sources(business_id,source_id),
 FOREIGN KEY(business_id,grade_id,commodity_id) REFERENCES weighing_catalog(business_id,id,parent_id)
);
CREATE INDEX inventory_stock ON inventory_movements(business_id,commodity_id,grade_id);

CREATE FUNCTION inventory_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'inventory history is immutable' USING ERRCODE='23514'; END $$;
DO $$ DECLARE t TEXT; BEGIN
 FOREACH t IN ARRAY ARRAY['inventory_cutovers','inventory_excluded_versions','inventory_sources','inventory_movements'] LOOP
  EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION inventory_immutable()',t||'_immutable',t);
  EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION inventory_immutable()',t||'_no_truncate',t);
 END LOOP;
END $$;

-- Membership is unique per version/package. Do not join price segments or sum lines.
CREATE FUNCTION inventory_purchase_quantity(b UUID, v UUID)
RETURNS TABLE(commodity_id UUID,grade_id UUID,grams NUMERIC) LANGUAGE SQL STABLE AS $$
 SELECT e.commodity_id,e.grade_id,sum(e.net_grams)
 FROM purchase_version_entries m JOIN purchase_source_entries e
 ON (e.business_id,e.source_version_id,e.entry_id)=(m.business_id,m.source_version_id,m.entry_id)
 WHERE m.business_id=b AND m.version_id=v AND e.status='ACTIVE'
 GROUP BY e.commodity_id,e.grade_id
$$;
CREATE FUNCTION inventory_purchase_delta(b UUID, v UUID)
RETURNS TABLE(commodity_id UUID,grade_id UUID,grams NUMERIC) LANGUAGE SQL STABLE AS $$
 SELECT q.commodity_id,q.grade_id,sum(q.grams) FROM (
 SELECT * FROM inventory_purchase_quantity(b,v)
 UNION ALL
 SELECT q.commodity_id,q.grade_id,-q.grams FROM purchase_versions p
 CROSS JOIN LATERAL inventory_purchase_quantity(b,p.prior_version_id) q
 WHERE p.business_id=b AND p.id=v AND p.kind='ADJUSTMENT'
 ) q GROUP BY q.commodity_id,q.grade_id HAVING sum(q.grams)<>0
$$;

-- JSONB supplies one deterministic, versioned review document. All committed
-- versions are excluded, never timestamp-classified or silently backfilled.
CREATE FUNCTION inventory_plan(b UUID, openings JSONB) RETURNS JSONB LANGUAGE SQL STABLE AS $$
 SELECT jsonb_build_object('protocol','inventory-opening-v1','business_id',b,'policy','OPENING',
 'history',coalesce((SELECT jsonb_agg(jsonb_build_object('id',id,'review_hash',review_hash) ORDER BY id)
 FROM purchase_versions WHERE business_id=b),'[]'::jsonb),
 'openings',coalesce((SELECT jsonb_agg(x ORDER BY x->>'commodity_id',x->>'grade_id')
 FROM jsonb_array_elements(openings) x),'[]'::jsonb))
$$;
CREATE FUNCTION inventory_cutover_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE x JSONB; c UUID; g UUID;
BEGIN
 PERFORM 1 FROM businesses WHERE id=NEW.business_id FOR UPDATE;
 PERFORM 1 FROM memberships WHERE business_id=NEW.business_id AND user_id=NEW.approved_by AND role='OWNER' FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'inventory owner approval required' USING ERRCODE='23514'; END IF;
 IF NEW.plan IS DISTINCT FROM inventory_plan(NEW.business_id,NEW.plan->'openings') OR
 NEW.approved_digest<>encode(sha256(convert_to(NEW.plan::text,'UTF8')),'hex') THEN
  RAISE EXCEPTION 'inventory approval is stale or incomplete' USING ERRCODE='23514';
 END IF;
 FOR x IN SELECT value FROM jsonb_array_elements(NEW.plan->'openings') LOOP
  IF jsonb_typeof(x)<>'object' OR (SELECT count(*) FROM jsonb_object_keys(x))<>4 OR
    x->>'grams' IS NULL OR x->>'grams' !~ '^[0-9]+$' OR jsonb_typeof(x->'grams')<>'number' OR
    length(trim(coalesce(x->>'reason','')))=0 THEN
   RAISE EXCEPTION 'invalid inventory opening' USING ERRCODE='23514';
  END IF;
  PERFORM (x->>'grams')::bigint;
  c=(x->>'commodity_id')::uuid; g=(x->>'grade_id')::uuid;
  PERFORM 1 FROM weighing_catalog WHERE business_id=NEW.business_id AND id=g AND parent_id=c AND kind='GRADE';
  IF NOT FOUND THEN RAISE EXCEPTION 'unknown scoped inventory dimension' USING ERRCODE='23503'; END IF;
 END LOOP;
 IF EXISTS(SELECT 1 FROM jsonb_array_elements(NEW.plan->'openings') item
 GROUP BY (item->>'commodity_id')::uuid,(item->>'grade_id')::uuid HAVING count(*)>1) THEN
  RAISE EXCEPTION 'duplicate opening dimension' USING ERRCODE='23514';
 END IF;
 NEW.sealed_transaction=pg_current_xact_id(); NEW.activated_at=clock_timestamp(); RETURN NEW;
END $$;
CREATE TRIGGER inventory_cutover_guard BEFORE INSERT ON inventory_cutovers FOR EACH ROW EXECUTE FUNCTION inventory_cutover_guard();

CREATE FUNCTION inventory_exclusion_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM inventory_cutovers c WHERE c.business_id=NEW.business_id
 AND c.sealed_transaction=pg_current_xact_id() AND c.plan->'history' @> jsonb_build_array(jsonb_build_object('id',NEW.version_id))) THEN
  RAISE EXCEPTION 'excluded history is sealed' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER inventory_exclusion_guard BEFORE INSERT ON inventory_excluded_versions FOR EACH ROW EXECUTE FUNCTION inventory_exclusion_guard();

CREATE FUNCTION inventory_source_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE c inventory_cutovers; v purchase_versions;
BEGIN
 PERFORM 1 FROM businesses WHERE id=NEW.business_id FOR UPDATE;
 SELECT * INTO c FROM inventory_cutovers WHERE business_id=NEW.business_id;
 IF NOT FOUND THEN RAISE EXCEPTION 'inventory disabled' USING ERRCODE='23514'; END IF;
 IF NEW.kind='OPENING' THEN
  IF (NEW.source_id,NEW.actor_id,NEW.reason) IS DISTINCT FROM (c.id,c.approved_by,c.reason)
   OR c.sealed_transaction<>pg_current_xact_id() THEN
   RAISE EXCEPTION 'opening differs from approval' USING ERRCODE='23514'; END IF;
 ELSE
  SELECT * INTO v FROM purchase_versions WHERE business_id=NEW.business_id AND id=NEW.purchase_version_id;
  IF NOT FOUND OR (NEW.kind,NEW.actor_id,NEW.reason) IS DISTINCT FROM
   (CASE WHEN v.kind='BASE_FINAL' THEN 'PURCHASE_IN' WHEN v.adjustment_kind='PRICE' THEN 'PRICE_ONLY' ELSE 'PURCHASE_ADJUSTMENT' END,v.user_id,v.reason)
   OR EXISTS(SELECT 1 FROM inventory_excluded_versions WHERE business_id=NEW.business_id AND version_id=v.id) THEN
   RAISE EXCEPTION 'inventory source differs from accepted purchase' USING ERRCODE='23514'; END IF;
  IF v.kind='ADJUSTMENT' THEN
   IF v.adjustment_kind='WEIGHING' AND EXISTS(SELECT 1 FROM inventory_excluded_versions h
     JOIN purchase_versions p ON (p.business_id,p.id)=(h.business_id,h.version_id)
     WHERE h.business_id=v.business_id AND p.purchase_id=v.purchase_id) THEN
    RAISE EXCEPTION 'pre-cutover weighing correction requires approved reconciliation policy' USING ERRCODE='23514';
   END IF;
   IF NOT EXISTS(SELECT 1 FROM inventory_sources WHERE business_id=v.business_id AND purchase_version_id=v.prior_version_id)
     AND NOT EXISTS(SELECT 1 FROM inventory_excluded_versions WHERE business_id=v.business_id AND version_id=v.prior_version_id) THEN
    RAISE EXCEPTION 'inventory predecessor not posted' USING ERRCODE='23514'; END IF;
   IF v.adjustment_kind='PRICE' AND EXISTS(SELECT 1 FROM inventory_purchase_delta(v.business_id,v.id)) THEN
    RAISE EXCEPTION 'price adjustment changed physical quantity' USING ERRCODE='23514'; END IF;
  END IF;
 END IF;
 NEW.sealed_transaction=pg_current_xact_id(); NEW.posted_at=clock_timestamp(); RETURN NEW;
END $$;
CREATE TRIGGER inventory_source_guard BEFORE INSERT ON inventory_sources FOR EACH ROW EXECUTE FUNCTION inventory_source_guard();

CREATE FUNCTION inventory_expected(b UUID, s UUID)
RETURNS TABLE(commodity_id UUID,grade_id UUID,grams NUMERIC) LANGUAGE SQL STABLE AS $$
 SELECT q.* FROM inventory_sources i CROSS JOIN LATERAL inventory_purchase_delta(b,i.purchase_version_id) q
 WHERE i.business_id=b AND i.source_id=s AND i.kind IN ('PURCHASE_IN','PURCHASE_ADJUSTMENT')
 UNION ALL
 SELECT (x->>'commodity_id')::uuid,(x->>'grade_id')::uuid,(x->>'grams')::numeric
 FROM inventory_sources i JOIN inventory_cutovers c ON c.business_id=i.business_id
 CROSS JOIN LATERAL jsonb_array_elements(c.plan->'openings') x
 WHERE i.business_id=b AND i.source_id=s AND i.kind='OPENING' AND (x->>'grams')::numeric<>0
$$;
CREATE FUNCTION inventory_movement_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM inventory_sources s JOIN inventory_expected(NEW.business_id,NEW.source_id) e
 ON (e.commodity_id,e.grade_id,e.grams)=(NEW.commodity_id,NEW.grade_id,NEW.quantity_grams::numeric)
 WHERE s.business_id=NEW.business_id AND s.source_id=NEW.source_id AND s.sealed_transaction=pg_current_xact_id()) THEN
  RAISE EXCEPTION 'movement differs from sealed source' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER inventory_movement_guard BEFORE INSERT ON inventory_movements FOR EACH ROW EXECUTE FUNCTION inventory_movement_guard();
CREATE FUNCTION inventory_source_movements() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE total NUMERIC;
BEGIN
 INSERT INTO inventory_movements SELECT NEW.business_id,NEW.source_id,commodity_id,grade_id,grams::bigint
 FROM inventory_expected(NEW.business_id,NEW.source_id);
 FOR total IN SELECT sum(quantity_grams) FROM inventory_movements WHERE business_id=NEW.business_id GROUP BY commodity_id,grade_id LOOP
  PERFORM total::bigint;
  IF total<0 THEN RAISE EXCEPTION 'negative inventory requires approved policy' USING ERRCODE='23514'; END IF;
 END LOOP;
 RETURN NULL;
END $$;
CREATE TRIGGER inventory_source_movements AFTER INSERT ON inventory_sources FOR EACH ROW EXECUTE FUNCTION inventory_source_movements();

CREATE FUNCTION inventory_cutover_post() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO inventory_excluded_versions SELECT NEW.business_id,(x->>'id')::uuid FROM jsonb_array_elements(NEW.plan->'history') x;
 INSERT INTO inventory_sources(business_id,source_id,kind,actor_id,reason) VALUES(NEW.business_id,NEW.id,'OPENING',NEW.approved_by,NEW.reason);
 RETURN NULL;
END $$;
CREATE TRIGGER inventory_cutover_post AFTER INSERT ON inventory_cutovers FOR EACH ROW EXECUTE FUNCTION inventory_cutover_post();
CREATE FUNCTION inventory_cutover_complete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF EXISTS(SELECT 1 FROM purchase_versions WHERE business_id=NEW.business_id AND sealed_transaction=pg_current_xact_id()) THEN
  RAISE EXCEPTION 'cutover and purchase acceptance must be separate transactions' USING ERRCODE='23514'; END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER inventory_cutover_complete AFTER INSERT ON inventory_cutovers DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION inventory_cutover_complete();

CREATE FUNCTION inventory_post_purchase(b UUID, version UUID) RETURNS TEXT LANGUAGE plpgsql AS $$
DECLARE v purchase_versions;
BEGIN
 PERFORM 1 FROM businesses WHERE id=b FOR UPDATE;
 SELECT * INTO v FROM purchase_versions WHERE business_id=b AND id=version;
 IF NOT FOUND THEN RAISE EXCEPTION 'unknown scoped purchase version' USING ERRCODE='23503'; END IF;
 IF NOT EXISTS(SELECT 1 FROM inventory_cutovers WHERE business_id=b) THEN RETURN 'DISABLED'; END IF;
 IF EXISTS(SELECT 1 FROM inventory_excluded_versions WHERE business_id=b AND version_id=version) THEN RETURN 'EXCLUDED'; END IF;
 IF EXISTS(SELECT 1 FROM inventory_sources WHERE business_id=b AND purchase_version_id=version) THEN RETURN 'ALREADY_POSTED'; END IF;
 INSERT INTO inventory_sources(business_id,source_id,kind,purchase_version_id,actor_id,reason)
 VALUES(b,version,CASE WHEN v.kind='BASE_FINAL' THEN 'PURCHASE_IN' WHEN v.adjustment_kind='PRICE' THEN 'PRICE_ONLY' ELSE 'PURCHASE_ADJUSTMENT' END,version,v.user_id,v.reason);
 RETURN 'POSTED';
END $$;
CREATE FUNCTION inventory_purchase_posting() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN PERFORM inventory_post_purchase(NEW.business_id,NEW.id); RETURN NULL; END $$;
CREATE CONSTRAINT TRIGGER inventory_purchase_posting AFTER INSERT ON purchase_versions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION inventory_purchase_posting();
