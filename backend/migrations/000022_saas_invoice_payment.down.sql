DO $$ BEGIN IF EXISTS(SELECT 1 FROM platform_billing_grants) OR EXISTS(SELECT 1 FROM platform_billing_operations) OR EXISTS(SELECT 1 FROM platform_billing_audit) THEN RAISE EXCEPTION 'billing in use; forward fix required' USING ERRCODE='23514'; END IF; END $$;
DROP TABLE platform_billing_audit,platform_saas_payments,platform_saas_invoices,platform_billing_operations,platform_billing_grants;
DROP FUNCTION platform_billing_complete(),platform_saas_payment_guard(),platform_saas_invoice_guard(),platform_billing_operation_guard(),platform_billing_immutable();
ALTER TABLE platform_tenant_subscriptions DROP CONSTRAINT subscription_billing_identity;
