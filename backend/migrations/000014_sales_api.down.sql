DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM sales_device_grants) OR EXISTS(SELECT 1 FROM sales_api_operations) OR EXISTS(SELECT 1 FROM customer_payment_operations) THEN
  RAISE EXCEPTION 'sales access/payment audit requires supervised recovery' USING ERRCODE='23514'; END IF;
END $$;
DROP TRIGGER customer_payment_effect_guard ON customer_receivable_effects;
DROP TRIGGER customer_receivable_effect_guard ON customer_receivable_effects;
CREATE TRIGGER customer_receivable_effect_guard BEFORE INSERT ON customer_receivable_effects FOR EACH ROW EXECUTE FUNCTION customer_receivable_effect_guard();
DROP TRIGGER sales_role_revocation ON memberships;
DROP TABLE sales_api_operations,customer_payment_operations,sales_security_events,sales_device_grants;
ALTER TABLE customer_receivable_effects DROP CONSTRAINT customer_receivable_effects_kind_check;
ALTER TABLE customer_receivable_effects ADD CONSTRAINT customer_receivable_effects_kind_check CHECK(kind IN ('OPENING','SALE'));
ALTER TABLE customer_receivable_effects DROP CONSTRAINT customer_receivable_effects_amount_rupiah_check;
ALTER TABLE customer_receivable_effects ADD CONSTRAINT customer_receivable_effects_amount_rupiah_check CHECK(amount_rupiah>=0);
DROP INDEX customer_receivable_history;
DROP FUNCTION customer_payment_complete(),customer_payment_post(),customer_payment_guard(),customer_payment_effect_guard(),sales_api_operation_guard(),sales_api_authorize(UUID,UUID,UUID,TEXT),sales_role_revocation(),sales_grant_guard();
