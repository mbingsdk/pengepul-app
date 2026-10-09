-- Explicit reverse dependency order; Phase 1A tables/data are preserved.
ALTER TABLE purchases DROP CONSTRAINT purchases_business_id_id_source_version_id_fkey;
ALTER TABLE purchases DROP CONSTRAINT purchases_business_id_id_finalized_version_id_fkey;
ALTER TABLE purchases DROP CONSTRAINT purchases_business_id_id_latest_version_id_fkey;
DROP TABLE purchase_device_grants;
DROP TABLE purchase_version_entries;
DROP TABLE purchase_version_lines;
DROP TABLE purchase_versions;
DROP TABLE purchase_price_versions;
DROP TABLE purchase_price_segments;
DROP TABLE purchase_source_entries;
DROP TABLE purchase_source_versions;
DROP TABLE purchases;
DROP FUNCTION purchase_check_actor();
DROP FUNCTION purchase_seal();
DROP FUNCTION purchase_guard();
DROP FUNCTION purchase_immutable();
