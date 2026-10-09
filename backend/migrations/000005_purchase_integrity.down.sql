DROP TRIGGER purchase_header_complete ON purchases;
DROP TRIGGER purchase_version_complete ON purchase_versions;
DROP TRIGGER purchase_source_complete ON purchase_source_versions;
DROP FUNCTION purchase_validate_header();
DROP FUNCTION purchase_validate_version();
DROP FUNCTION purchase_validate_source();
DROP FUNCTION purchase_review_canonical(UUID,UUID);
DROP FUNCTION purchase_source_canonical(UUID,UUID);
