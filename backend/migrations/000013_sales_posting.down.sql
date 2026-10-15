DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM sales_finals) OR EXISTS(SELECT 1 FROM customer_receivable_cutovers) THEN
  RAISE EXCEPTION 'sales posting history requires supervised recovery, not rollback' USING ERRCODE='23514'; END IF;
END $$;
DROP TRIGGER sales_final_frozen ON sales_drafts;
DROP TRIGGER sales_final_frozen ON sales_reviews;
DROP TRIGGER sales_inventory_source_guard ON inventory_sources;
DROP TRIGGER inventory_source_guard ON inventory_sources;
CREATE TRIGGER inventory_source_guard BEFORE INSERT ON inventory_sources FOR EACH ROW EXECUTE FUNCTION inventory_source_guard();
DROP FUNCTION inventory_expected(UUID,UUID);
ALTER FUNCTION inventory_expected_before_sales(UUID,UUID) RENAME TO inventory_expected;
ALTER TABLE inventory_sources DROP CONSTRAINT inventory_sources_kind_check;
ALTER TABLE inventory_sources ADD CONSTRAINT inventory_sources_kind_check CHECK(kind IN ('OPENING','PURCHASE_IN','PURCHASE_ADJUSTMENT','PRICE_ONLY','SORT','SHRINKAGE'));
ALTER TABLE inventory_sources DROP CONSTRAINT inventory_sources_check;
ALTER TABLE inventory_sources ADD CONSTRAINT inventory_sources_check CHECK(
 (kind IN ('OPENING','SORT','SHRINKAGE') AND purchase_version_id IS NULL) OR
 (kind IN ('PURCHASE_IN','PURCHASE_ADJUSTMENT','PRICE_ONLY') AND purchase_version_id IS NOT NULL AND source_id=purchase_version_id));
DROP TABLE sales_final_receipts,customer_receivable_entries,customer_receivable_effects,sales_finals,customer_receivable_cutovers;
DROP FUNCTION sales_final_complete(),sales_final_post(),sales_final_receipt_guard(),sales_final_receipt_document(UUID,UUID),
 sales_inventory_source_guard(),sales_final_guard(),sales_final_frozen(),customer_receivable_cutover_complete(),
 customer_receivable_cutover_post(),customer_receivable_effect_post(),customer_receivable_entry_guard(),
 customer_receivable_effect_guard(),customer_receivable_cutover_guard(),customer_receivable_plan(UUID,JSONB),customer_receivable_effect_complete();
