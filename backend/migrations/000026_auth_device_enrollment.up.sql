-- Authentication installations are global account devices, not tenant roles.
CREATE TABLE auth_client_installations (
 id UUID PRIMARY KEY,
 account_id UUID NOT NULL REFERENCES auth_accounts(id),
 proof_hash BYTEA NOT NULL CHECK(octet_length(proof_hash)=32),
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(id,account_id)
);
CREATE TABLE auth_device_enrollments (
 id UUID PRIMARY KEY,
 business_id UUID NOT NULL,
 account_id UUID NOT NULL,
 installation_id UUID NOT NULL,
 module TEXT NOT NULL CHECK(module IN ('PURCHASE','FINANCE','INVENTORY','SALES','FIELD')),
 device_id UUID NOT NULL,
 encrypted_token BYTEA NOT NULL CHECK(octet_length(encrypted_token)>28),
 capabilities TEXT[] NOT NULL CHECK(cardinality(capabilities)>0),
 expires_at TIMESTAMPTZ NOT NULL,
 reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 8 AND 500),
 operator_reference TEXT NOT NULL CHECK(length(trim(operator_reference)) BETWEEN 1 AND 160),
 approval_reference TEXT NOT NULL CHECK(length(trim(approval_reference)) BETWEEN 1 AND 500),
 database_actor TEXT NOT NULL DEFAULT current_user,
 created_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp(),
 UNIQUE(business_id,installation_id,module),
 UNIQUE(business_id,device_id),
 FOREIGN KEY(business_id,account_id) REFERENCES memberships(business_id,user_id),
 FOREIGN KEY(business_id,device_id) REFERENCES weighing_devices(business_id,id),
 FOREIGN KEY(installation_id,account_id) REFERENCES auth_client_installations(id,account_id),
 CHECK(expires_at>created_at AND expires_at<=created_at+interval '30 days')
);
DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['auth_client_installations','auth_device_enrollments'] LOOP
  EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION auth_event_immutable()',t);
  EXECUTE format('CREATE TRIGGER immutable_table BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION auth_event_immutable()',t);
 END LOOP;
END $$;
CREATE FUNCTION auth_enrollment_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM weighing_devices d JOIN auth_accounts a ON a.id=d.user_id
  JOIN memberships m ON m.business_id=d.business_id AND m.user_id=d.user_id
  WHERE d.business_id=NEW.business_id AND d.id=NEW.device_id AND d.user_id=NEW.account_id
  AND NOT d.revoked AND a.kind='TENANT' AND a.disabled_at IS NULL AND a.phone_verified_at IS NOT NULL
  AND (NEW.module='FIELD' OR m.role IN ('OWNER','ADMIN'))
  AND d.created_at=transaction_timestamp() AND d.xmin::text::bigint=mod(pg_current_xact_id()::text::numeric,4294967296)) THEN
  RAISE EXCEPTION 'new authorized device required; existing queues cannot be adopted' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER auth_enrollment_fresh BEFORE INSERT ON auth_device_enrollments FOR EACH ROW EXECUTE FUNCTION auth_enrollment_guard();
CREATE FUNCTION auth_disabled_device_revoke() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.disabled_at IS NOT NULL THEN
  UPDATE weighing_devices d SET revoked=true FROM auth_device_enrollments e
   WHERE e.account_id=NEW.id AND d.business_id=e.business_id AND d.id=e.device_id AND NOT d.revoked;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER auth_disabled_devices AFTER UPDATE OF disabled_at ON auth_accounts FOR EACH ROW EXECUTE FUNCTION auth_disabled_device_revoke();
