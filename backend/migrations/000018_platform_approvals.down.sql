-- Never discard registered identities, credentials or accepted evidence.
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM platform_approval_principals) THEN
  RAISE EXCEPTION 'approval foundation is in use; use a reviewed forward fix' USING ERRCODE='23514';
 END IF;
END $$;
DROP TABLE platform_approval_audit,platform_lifecycle_decisions,platform_lifecycle_proposals,platform_approval_operations,platform_approval_grants,platform_approval_principals;
DROP FUNCTION platform_approval_complete(),platform_approval_evidence_guard(),platform_approval_operation_guard(),platform_approval_immutable();
