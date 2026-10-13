-- Refuse destructive rollback once any business has approved a cutover. Use a
-- separately reviewed recovery migration; disposable tests may drop their schema.
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM supplier_financial_cutovers) OR EXISTS(SELECT 1 FROM supplier_financial_effects) THEN
  RAISE EXCEPTION 'cannot roll back activated supplier financial history' USING ERRCODE='23514';
 END IF;
END $$;
DROP TRIGGER supplier_purchase_posting ON purchase_versions;
DROP TABLE supplier_ledger_entries, supplier_financial_effects, supplier_opening_positions, supplier_financial_history, supplier_financial_cutovers;
DROP FUNCTION supplier_cutover_complete(), supplier_purchase_posting(), supplier_post_purchase(UUID,UUID), supplier_effect_entries(), supplier_entry_guard(), supplier_effect_guard(), supplier_cutover_canonical(UUID), supplier_cutover_child_guard(), supplier_cutover_guard(), supplier_ledger_immutable();
