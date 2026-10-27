-- Only read audit expands. Lifecycle transitions remain database-blocked.
ALTER TABLE platform_directory_audit
    ADD COLUMN business_id UUID REFERENCES businesses(id),
    DROP CONSTRAINT platform_directory_audit_action_check,
    ADD CONSTRAINT platform_directory_audit_action_check
        CHECK (action IN ('issue', 'revoke', 'directory.read', 'lifecycle.read')),
    ADD CONSTRAINT platform_directory_audit_business_check
        CHECK ((action = 'lifecycle.read') = (business_id IS NOT NULL));
