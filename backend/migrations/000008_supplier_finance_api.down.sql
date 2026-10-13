DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM supplier_finance_device_grants) OR EXISTS(SELECT 1 FROM supplier_finance_operations) THEN
  RAISE EXCEPTION 'finance access or history exists; preserve audit and use forward migration' USING ERRCODE='23514';
 END IF;
END $$;
DROP INDEX supplier_finance_history;
DROP TRIGGER supplier_finance_role_revocation ON memberships;
DROP TABLE supplier_finance_operations, supplier_finance_security_events, supplier_finance_device_grants;
DROP FUNCTION supplier_finance_operation_guard(), supplier_finance_role_revocation(), supplier_finance_grant_guard();
