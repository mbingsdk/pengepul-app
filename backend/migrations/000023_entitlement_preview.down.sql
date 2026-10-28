DO $$ BEGIN IF EXISTS(SELECT 1 FROM platform_entitlement_grants) OR EXISTS(SELECT 1 FROM platform_entitlement_audit) THEN RAISE EXCEPTION 'preview evidence in use; forward fix required' USING ERRCODE='23514'; END IF; END $$;
DROP TABLE platform_entitlement_audit,platform_entitlement_grants;
DROP FUNCTION platform_entitlement_immutable();
