-- Controlled rollback only: removes baseline evidence, never business records.
-- Do not use after future transition support is introduced.
DROP TRIGGER business_lifecycle_initialization ON businesses;
DROP FUNCTION initialize_tenant_lifecycle();
DROP TABLE tenant_lifecycle_events;
DROP FUNCTION tenant_lifecycle_immutable();
