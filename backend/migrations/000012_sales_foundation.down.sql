-- Never silently erase commercial audit/history during rollback.
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM sales_customers) OR EXISTS(SELECT 1 FROM sales) THEN
  RAISE EXCEPTION 'sales foundation contains retained records' USING ERRCODE='23514'; END IF;
END $$;
DROP TABLE sales_reviews,sales_draft_segments,sales_drafts,sales_customer_versions,sales,sales_customers;
DROP FUNCTION sales_review_guard();
DROP FUNCTION sales_review_document(UUID,UUID,BIGINT);
DROP FUNCTION sales_segment_guard();
DROP FUNCTION sales_revision_guard();
DROP FUNCTION sales_lock(UUID,UUID);
DROP FUNCTION sales_immutable();
