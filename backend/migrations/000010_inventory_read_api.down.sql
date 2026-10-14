DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM inventory_device_grants) THEN
  RAISE EXCEPTION 'inventory grants exist; preserve access audit with forward migration' USING ERRCODE='23514';
 END IF;
END $$;
DROP INDEX inventory_history;
DROP TRIGGER inventory_role_revocation ON memberships;
DROP TABLE inventory_security_events, inventory_device_grants;
DROP FUNCTION inventory_role_revocation(), inventory_grant_guard();
