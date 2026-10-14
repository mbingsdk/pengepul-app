-- Additive, explicitly granted inventory consumption; no activation or backfill.
ALTER TABLE inventory_device_grants DROP CONSTRAINT inventory_device_grants_capabilities_check;
ALTER TABLE inventory_device_grants ADD CONSTRAINT inventory_device_grants_capabilities_check CHECK(
 cardinality(capabilities) BETWEEN 1 AND 3 AND array_position(capabilities,NULL) IS NULL
 AND capabilities <@ ARRAY['inventory.read','inventory.sort','inventory.shrinkage']::text[]
 AND cardinality(capabilities) = (('inventory.read'=ANY(capabilities))::int + ('inventory.sort'=ANY(capabilities))::int + ('inventory.shrinkage'=ANY(capabilities))::int));
ALTER TABLE inventory_sources DROP CONSTRAINT inventory_sources_kind_check;
ALTER TABLE inventory_sources ADD CONSTRAINT inventory_sources_kind_check CHECK(kind IN ('OPENING','PURCHASE_IN','PURCHASE_ADJUSTMENT','PRICE_ONLY','SORT','SHRINKAGE'));
ALTER TABLE inventory_sources DROP CONSTRAINT inventory_sources_check;
ALTER TABLE inventory_sources ADD CONSTRAINT inventory_sources_check CHECK(
 (kind IN ('OPENING','SORT','SHRINKAGE') AND purchase_version_id IS NULL) OR
 (kind IN ('PURCHASE_IN','PURCHASE_ADJUSTMENT','PRICE_ONLY') AND purchase_version_id IS NOT NULL AND source_id=purchase_version_id));

CREATE TABLE inventory_operations (
 business_id UUID NOT NULL REFERENCES inventory_cutovers(business_id), operation_id UUID NOT NULL,
 source_id UUID NOT NULL, device_id UUID NOT NULL, actor_id UUID NOT NULL,
 kind TEXT NOT NULL CHECK(kind IN ('SORT','SHRINKAGE')),
 commodity_id UUID NOT NULL, source_grade_id UUID NOT NULL,
 input_grams BIGINT NOT NULL CHECK(input_grams>0), shrinkage_grams BIGINT NOT NULL CHECK(shrinkage_grams>=0),
 outputs JSONB NOT NULL CHECK(jsonb_typeof(outputs)='array'),
 reason TEXT NOT NULL CHECK(reason ~ '[^[:space:]]' AND octet_length(reason)<=500),
 accepted_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 sealed_transaction xid8 NOT NULL DEFAULT pg_current_xact_id(),
 result JSONB NOT NULL,
 PRIMARY KEY(business_id,operation_id), UNIQUE(business_id,source_id),
 CHECK(operation_id<>'00000000-0000-0000-0000-000000000000'::uuid AND source_id<>'00000000-0000-0000-0000-000000000000'::uuid),
 FOREIGN KEY(business_id,device_id) REFERENCES inventory_device_grants(business_id,device_id),
 FOREIGN KEY(business_id,actor_id) REFERENCES memberships(business_id,user_id),
 FOREIGN KEY(business_id,source_grade_id,commodity_id) REFERENCES weighing_catalog(business_id,id,parent_id),
 FOREIGN KEY(business_id,source_id) REFERENCES inventory_sources(business_id,source_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE TABLE inventory_operation_audit (
 business_id UUID NOT NULL, operation_id UUID NOT NULL,
 action TEXT NOT NULL CHECK(action='ACCEPTED'), receipt JSONB NOT NULL,
 PRIMARY KEY(business_id,operation_id),
 FOREIGN KEY(business_id,operation_id) REFERENCES inventory_operations(business_id,operation_id)
);
DO $$ DECLARE t TEXT; BEGIN
 FOREACH t IN ARRAY ARRAY['inventory_operations','inventory_operation_audit'] LOOP
  EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION inventory_immutable()',t||'_immutable',t);
  EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION inventory_immutable()',t||'_no_truncate',t);
 END LOOP;
END $$;

CREATE FUNCTION inventory_operation_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE x JSONB; total NUMERIC; available NUMERIC; role_name TEXT; scope TEXT; allowed BOOLEAN;
BEGIN
 PERFORM 1 FROM businesses WHERE id=NEW.business_id FOR UPDATE;
 IF jsonb_typeof(NEW.outputs) IS DISTINCT FROM 'array' THEN RAISE EXCEPTION 'outputs array required' USING ERRCODE='23514'; END IF;
 IF NOT EXISTS(SELECT 1 FROM inventory_cutovers WHERE business_id=NEW.business_id AND sealed_transaction<>pg_current_xact_id()) THEN
  RAISE EXCEPTION 'inventory inactive or uncommitted cutover' USING ERRCODE='23514', CONSTRAINT='inventory_inactive';
 END IF;
 SELECT role INTO role_name FROM memberships WHERE business_id=NEW.business_id AND user_id=NEW.actor_id FOR SHARE;
 IF NOT FOUND OR role_name NOT IN ('OWNER','ADMIN') THEN RAISE EXCEPTION 'inventory writer denied' USING ERRCODE='42501'; END IF;
 PERFORM 1 FROM weighing_devices WHERE business_id=NEW.business_id AND id=NEW.device_id AND user_id=NEW.actor_id AND NOT revoked FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'inventory device denied' USING ERRCODE='42501'; END IF;
 scope=CASE NEW.kind WHEN 'SORT' THEN 'inventory.sort' WHEN 'SHRINKAGE' THEN 'inventory.shrinkage' END;
 SELECT revoked_at IS NULL AND expires_at>clock_timestamp() AND issued_role=role_name AND scope=ANY(capabilities)
 INTO allowed FROM inventory_device_grants WHERE business_id=NEW.business_id AND device_id=NEW.device_id AND user_id=NEW.actor_id FOR SHARE;
 IF NOT FOUND OR allowed IS DISTINCT FROM true THEN RAISE EXCEPTION 'inventory write grant denied' USING ERRCODE='42501'; END IF;
 PERFORM 1 FROM weighing_catalog g JOIN weighing_catalog c ON (c.business_id,c.id)=(g.business_id,g.parent_id)
 WHERE g.business_id=NEW.business_id AND g.id=NEW.source_grade_id AND g.parent_id=NEW.commodity_id AND g.kind='GRADE' AND c.kind='COMMODITY';
 IF NOT FOUND THEN RAISE EXCEPTION 'unknown inventory dimension' USING ERRCODE='23503'; END IF;
 IF NEW.kind='SHRINKAGE' THEN
  IF NEW.outputs<>'[]'::jsonb OR NEW.input_grams<>NEW.shrinkage_grams THEN RAISE EXCEPTION 'invalid shrinkage' USING ERRCODE='23514'; END IF;
 ELSE
  IF jsonb_array_length(NEW.outputs) NOT BETWEEN 1 AND 100 THEN RAISE EXCEPTION 'sort outputs required (1..100)' USING ERRCODE='23514'; END IF;
 END IF;
 total=NEW.shrinkage_grams::numeric;
 FOR x IN SELECT value FROM jsonb_array_elements(NEW.outputs) LOOP
  IF jsonb_typeof(x)<>'object' OR (SELECT count(*) FROM jsonb_object_keys(x))<>2 OR
   jsonb_typeof(x->'grade_id') IS DISTINCT FROM 'string' OR jsonb_typeof(x->'quantity_grams') IS DISTINCT FROM 'number' OR
   coalesce(x->>'quantity_grams','') !~ '^[1-9][0-9]*$' THEN RAISE EXCEPTION 'invalid sort output' USING ERRCODE='23514'; END IF;
  PERFORM (x->>'quantity_grams')::bigint;
  PERFORM 1 FROM weighing_catalog WHERE business_id=NEW.business_id AND id=(x->>'grade_id')::uuid AND parent_id=NEW.commodity_id AND kind='GRADE';
  IF NOT FOUND THEN RAISE EXCEPTION 'output outside commodity or tenant' USING ERRCODE='23503'; END IF;
  total=total+(x->>'quantity_grams')::numeric;
 END LOOP;
 PERFORM total::bigint;
 IF total<>NEW.input_grams OR EXISTS(SELECT 1 FROM jsonb_array_elements(NEW.outputs) item GROUP BY (item->>'grade_id')::uuid HAVING count(*)>1) THEN
  RAISE EXCEPTION 'sort mass balance or duplicate grade' USING ERRCODE='23514';
 END IF;
 -- Require gross input before returning any same-grade output. Netting must never
 -- let a request process more physical stock than exists.
 SELECT coalesce(sum(quantity_grams),0) INTO available FROM inventory_movements WHERE business_id=NEW.business_id AND commodity_id=NEW.commodity_id AND grade_id=NEW.source_grade_id;
 IF available<NEW.input_grams THEN RAISE EXCEPTION 'insufficient inventory' USING ERRCODE='23514', CONSTRAINT='inventory_insufficient_stock'; END IF;
 NEW.outputs=coalesce((SELECT jsonb_agg(jsonb_build_object('grade_id',(item->>'grade_id')::uuid,'quantity_grams',(item->>'quantity_grams')::bigint) ORDER BY (item->>'grade_id')::uuid) FROM jsonb_array_elements(NEW.outputs) item),'[]'::jsonb);
 NEW.accepted_at=clock_timestamp(); NEW.sealed_transaction=pg_current_xact_id();
 NEW.result=jsonb_build_object('operation',jsonb_build_object('business_id',NEW.business_id,'device_id',NEW.device_id,
  'operation_id',NEW.operation_id,'source_id',NEW.source_id,'kind',NEW.kind,'commodity_id',NEW.commodity_id,
  'source_grade_id',NEW.source_grade_id,'input_grams',NEW.input_grams,'shrinkage_grams',NEW.shrinkage_grams,'outputs',NEW.outputs,'reason',NEW.reason),
  'actor_id',NEW.actor_id,'accepted_at',NEW.accepted_at);
 RETURN NEW;
END $$;
CREATE TRIGGER inventory_operation_guard BEFORE INSERT ON inventory_operations FOR EACH ROW EXECUTE FUNCTION inventory_operation_guard();

CREATE FUNCTION inventory_operation_post() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO inventory_sources(business_id,source_id,kind,actor_id,reason) VALUES(NEW.business_id,NEW.source_id,NEW.kind,NEW.actor_id,NEW.reason);
 INSERT INTO inventory_operation_audit VALUES(NEW.business_id,NEW.operation_id,'ACCEPTED',NEW.result);
 RETURN NULL;
END $$;
CREATE TRIGGER inventory_operation_post AFTER INSERT ON inventory_operations FOR EACH ROW EXECUTE FUNCTION inventory_operation_post();
CREATE FUNCTION inventory_operation_audit_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM inventory_operations WHERE business_id=NEW.business_id AND operation_id=NEW.operation_id AND sealed_transaction=pg_current_xact_id() AND result=NEW.receipt) THEN
  RAISE EXCEPTION 'audit differs from sealed operation' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER inventory_operation_audit_guard BEFORE INSERT ON inventory_operation_audit FOR EACH ROW EXECUTE FUNCTION inventory_operation_audit_guard();

-- Preserve M1 purchase/opening validation; add sealed explicit operations.
CREATE OR REPLACE FUNCTION inventory_source_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE c inventory_cutovers; v purchase_versions;
BEGIN
 PERFORM 1 FROM businesses WHERE id=NEW.business_id FOR UPDATE;
 SELECT * INTO c FROM inventory_cutovers WHERE business_id=NEW.business_id;
 IF NOT FOUND THEN RAISE EXCEPTION 'inventory disabled' USING ERRCODE='23514'; END IF;
 IF NEW.kind IN ('SORT','SHRINKAGE') THEN
  IF NOT EXISTS(SELECT 1 FROM inventory_operations o WHERE o.business_id=NEW.business_id AND o.source_id=NEW.source_id
   AND (o.kind,o.actor_id,o.reason)=(NEW.kind,NEW.actor_id,NEW.reason) AND o.sealed_transaction=pg_current_xact_id()) THEN
   RAISE EXCEPTION 'manual source differs from sealed operation' USING ERRCODE='23514'; END IF;
 ELSIF NEW.kind='OPENING' THEN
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
CREATE OR REPLACE FUNCTION inventory_expected(b UUID, s UUID)
RETURNS TABLE(commodity_id UUID,grade_id UUID,grams NUMERIC) LANGUAGE SQL STABLE AS $$
 SELECT q.* FROM inventory_sources i CROSS JOIN LATERAL inventory_purchase_delta(b,i.purchase_version_id) q
 WHERE i.business_id=b AND i.source_id=s AND i.kind IN ('PURCHASE_IN','PURCHASE_ADJUSTMENT')
 UNION ALL
 SELECT (x->>'commodity_id')::uuid,(x->>'grade_id')::uuid,(x->>'grams')::numeric
 FROM inventory_sources i JOIN inventory_cutovers c ON c.business_id=i.business_id
 CROSS JOIN LATERAL jsonb_array_elements(c.plan->'openings') x
 WHERE i.business_id=b AND i.source_id=s AND i.kind='OPENING' AND (x->>'grams')::numeric<>0
 UNION ALL
 SELECT o.commodity_id,d.grade_id,sum(d.grams) FROM inventory_operations o
 CROSS JOIN LATERAL (
  SELECT o.source_grade_id AS grade_id,-o.input_grams::numeric AS grams
  UNION ALL SELECT (x->>'grade_id')::uuid,(x->>'quantity_grams')::numeric FROM jsonb_array_elements(o.outputs) x
 ) d WHERE o.business_id=b AND o.source_id=s
 GROUP BY o.commodity_id,d.grade_id HAVING sum(d.grams)<>0
$$;
