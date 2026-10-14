-- Separate opt-in credentials. This migration grants no access and activates no cutover.
CREATE TABLE inventory_device_grants (
 business_id UUID NOT NULL, device_id UUID NOT NULL, user_id UUID NOT NULL,
 issued_role TEXT NOT NULL CHECK(issued_role IN ('OWNER','ADMIN')),
 capabilities TEXT[] NOT NULL CHECK(capabilities=ARRAY['inventory.read']::text[]),
 issued_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(), expires_at TIMESTAMPTZ NOT NULL,
 revoked_at TIMESTAMPTZ, operator_reference TEXT NOT NULL CHECK(length(trim(operator_reference)) BETWEEN 1 AND 500),
 approval_reference TEXT NOT NULL CHECK(length(trim(approval_reference)) BETWEEN 1 AND 500),
 PRIMARY KEY(business_id,device_id),
 FOREIGN KEY(business_id,device_id) REFERENCES weighing_devices(business_id,id),
 FOREIGN KEY(business_id,user_id) REFERENCES memberships(business_id,user_id),
 CHECK(expires_at>issued_at AND expires_at<=issued_at+interval '30 days')
);
CREATE TABLE inventory_security_events (
 business_id UUID NOT NULL, id UUID NOT NULL, device_id UUID NOT NULL,
 action TEXT NOT NULL CHECK(action IN ('issue','revoke','ROLE_CHANGED')),
 operator_reference TEXT NOT NULL, approval_reference TEXT NOT NULL, reason TEXT NOT NULL,
 capabilities TEXT[] NOT NULL, expires_at TIMESTAMPTZ NOT NULL,
 occurred_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(business_id,id), FOREIGN KEY(business_id,device_id) REFERENCES inventory_device_grants(business_id,device_id)
);
CREATE FUNCTION inventory_grant_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' AND (to_jsonb(NEW)-'revoked_at') IS DISTINCT FROM (to_jsonb(OLD)-'revoked_at') THEN
  RAISE EXCEPTION 'inventory grant scope and expiry immutable; issue fresh credential' USING ERRCODE='23514';
 END IF;
 IF TG_OP='UPDATE' AND OLD.revoked_at IS NOT NULL AND NEW.revoked_at IS DISTINCT FROM OLD.revoked_at THEN
  RAISE EXCEPTION 'inventory revocation permanent' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
-- Reuse the established fresh-device and actor guards; neither grants purchase access.
CREATE TRIGGER inventory_fresh BEFORE INSERT ON inventory_device_grants FOR EACH ROW EXECUTE FUNCTION purchase_fresh_grant();
CREATE TRIGGER inventory_actor BEFORE INSERT OR UPDATE ON inventory_device_grants FOR EACH ROW EXECUTE FUNCTION purchase_grant_validate();
CREATE TRIGGER inventory_grant_guard BEFORE UPDATE ON inventory_device_grants FOR EACH ROW EXECUTE FUNCTION inventory_grant_guard();
CREATE TRIGGER inventory_grant_no_delete BEFORE DELETE ON inventory_device_grants FOR EACH ROW EXECUTE FUNCTION inventory_immutable();
CREATE FUNCTION inventory_role_revocation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.role IS DISTINCT FROM OLD.role THEN
  INSERT INTO inventory_security_events(business_id,id,device_id,action,operator_reference,approval_reference,reason,capabilities,expires_at)
  SELECT business_id,gen_random_uuid(),device_id,'ROLE_CHANGED','membership-trigger','role-change','Membership role changed',capabilities,expires_at
  FROM inventory_device_grants WHERE business_id=OLD.business_id AND user_id=OLD.user_id AND revoked_at IS NULL;
  UPDATE inventory_device_grants SET revoked_at=clock_timestamp()
  WHERE business_id=OLD.business_id AND user_id=OLD.user_id AND revoked_at IS NULL;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER inventory_role_revocation AFTER UPDATE OF role ON memberships FOR EACH ROW EXECUTE FUNCTION inventory_role_revocation();

CREATE TRIGGER inventory_security_immutable BEFORE UPDATE OR DELETE ON inventory_security_events FOR EACH ROW EXECUTE FUNCTION inventory_immutable();
CREATE TRIGGER inventory_security_no_truncate BEFORE TRUNCATE ON inventory_security_events FOR EACH STATEMENT EXECUTE FUNCTION inventory_immutable();
CREATE TRIGGER inventory_grants_no_truncate BEFORE TRUNCATE ON inventory_device_grants FOR EACH STATEMENT EXECUTE FUNCTION inventory_immutable();
CREATE INDEX inventory_history ON inventory_sources(business_id,posted_at,source_id);