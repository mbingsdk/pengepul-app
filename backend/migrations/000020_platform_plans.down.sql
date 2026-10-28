DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM platform_plans) OR EXISTS(SELECT 1 FROM platform_plan_grants) OR EXISTS(SELECT 1 FROM platform_plan_audit) THEN RAISE EXCEPTION 'plan foundation is in use; use a reviewed forward fix' USING ERRCODE='23514'; END IF;
END $$;
DROP TABLE platform_plan_audit,platform_plan_versions,platform_plans,platform_plan_grants;
DROP FUNCTION platform_plan_identity_complete(),platform_plan_complete(),platform_plan_version_guard(),platform_plan_immutable(),platform_plan_entitlements_valid(JSONB),platform_plan_limit_valid(JSONB);
