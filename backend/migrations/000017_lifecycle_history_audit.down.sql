-- Preserve immutable evidence: rollback is permitted only before history reads.
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM platform_directory_audit WHERE action = 'lifecycle.read') THEN
        RAISE EXCEPTION 'cannot discard lifecycle read audit; use a reviewed forward fix' USING ERRCODE = '23514';
    END IF;
END $$;
ALTER TABLE platform_directory_audit
    DROP CONSTRAINT platform_directory_audit_business_check,
    DROP CONSTRAINT platform_directory_audit_action_check,
    DROP COLUMN business_id,
    ADD CONSTRAINT platform_directory_audit_action_check
        CHECK (action IN ('issue', 'revoke', 'directory.read'));
