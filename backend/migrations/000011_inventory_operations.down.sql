-- Never erase accepted inventory operations or broaden/narrow an issued write grant.
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM inventory_operations) OR EXISTS(SELECT 1 FROM inventory_device_grants WHERE capabilities<>ARRAY['inventory.read']::text[]) THEN
  RAISE EXCEPTION 'inventory operations or write grants exist; use forward migration' USING ERRCODE='23514'; END IF;
END $$;
CREATE OR REPLACE FUNCTION inventory_source_guard() RETURNS trigger LANGUAGE plpgsql AS $$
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
CREATE OR REPLACE FUNCTION inventory_expected(b UUID, s UUID)
RETURNS TABLE(commodity_id UUID,grade_id UUID,grams NUMERIC) LANGUAGE SQL STABLE AS $$
 SELECT q.* FROM inventory_sources i CROSS JOIN LATERAL inventory_purchase_delta(b,i.purchase_version_id) q
 WHERE i.business_id=b AND i.source_id=s AND i.kind IN ('PURCHASE_IN','PURCHASE_ADJUSTMENT')
 UNION ALL
 SELECT (x->>'commodity_id')::uuid,(x->>'grade_id')::uuid,(x->>'grams')::numeric
 FROM inventory_sources i JOIN inventory_cutovers c ON c.business_id=i.business_id
 CROSS JOIN LATERAL jsonb_array_elements(c.plan->'openings') x
 WHERE i.business_id=b AND i.source_id=s AND i.kind='OPENING' AND (x->>'grams')::numeric<>0
$$;
DROP TABLE inventory_operation_audit,inventory_operations;
DROP FUNCTION inventory_operation_audit_guard(),inventory_operation_post(),inventory_operation_guard();
ALTER TABLE inventory_sources DROP CONSTRAINT inventory_sources_kind_check;
ALTER TABLE inventory_sources ADD CONSTRAINT inventory_sources_kind_check CHECK(kind IN ('OPENING','PURCHASE_IN','PURCHASE_ADJUSTMENT','PRICE_ONLY'));
ALTER TABLE inventory_sources DROP CONSTRAINT inventory_sources_check;
ALTER TABLE inventory_sources ADD CONSTRAINT inventory_sources_check CHECK((kind='OPENING' AND purchase_version_id IS NULL) OR (kind<>'OPENING' AND purchase_version_id IS NOT NULL AND source_id=purchase_version_id));
ALTER TABLE inventory_device_grants DROP CONSTRAINT inventory_device_grants_capabilities_check;
ALTER TABLE inventory_device_grants ADD CONSTRAINT inventory_device_grants_capabilities_check CHECK(capabilities=ARRAY['inventory.read']::text[]);
