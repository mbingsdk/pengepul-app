-- Never erase approved physical stock/history through ordinary rollback.
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM inventory_cutovers) OR EXISTS(SELECT 1 FROM inventory_sources) THEN
  RAISE EXCEPTION 'inventory activation requires reviewed recovery, not rollback' USING ERRCODE='23514';
 END IF;
END $$;
DROP TRIGGER inventory_purchase_posting ON purchase_versions;
DROP FUNCTION inventory_purchase_posting(), inventory_post_purchase(UUID,UUID);
DROP TABLE inventory_movements, inventory_sources, inventory_excluded_versions, inventory_cutovers;
DROP FUNCTION inventory_cutover_complete(), inventory_cutover_post(), inventory_source_movements(), inventory_movement_guard(),
 inventory_expected(UUID,UUID), inventory_source_guard(), inventory_exclusion_guard(), inventory_cutover_guard(),
 inventory_plan(UUID,JSONB), inventory_purchase_delta(UUID,UUID), inventory_purchase_quantity(UUID,UUID), inventory_immutable();
