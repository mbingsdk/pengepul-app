-- New identities do not migrate or elevate any existing pilot user/grant.
CREATE TABLE auth_accounts (
 id UUID PRIMARY KEY REFERENCES users(id),
 kind TEXT NOT NULL CHECK (kind IN ('PLATFORM_OWNER','TENANT')),
 name TEXT NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 160),
 email TEXT UNIQUE CHECK (email IS NULL OR (email=lower(trim(email)) AND length(email)<=254)),
 phone TEXT NOT NULL UNIQUE CHECK (phone ~ '^\+[1-9][0-9]{7,14}$'),
 password_hash TEXT,
 email_verified_at TIMESTAMPTZ,
 phone_verified_at TIMESTAMPTZ,
 disabled_at TIMESTAMPTZ,
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 CHECK (password_hash IS NULL OR (email IS NOT NULL AND password_hash LIKE '$argon2id$%'))
);
-- Disabling the first owner does not permit silently bootstrapping a replacement.
CREATE UNIQUE INDEX auth_single_platform_owner ON auth_accounts(kind) WHERE kind='PLATFORM_OWNER';
CREATE TABLE auth_permissions (
 account_id UUID NOT NULL REFERENCES auth_accounts(id),
 permission TEXT NOT NULL CHECK (permission IN ('platform.tenants.read','platform.tenants.create','platform.owners.invite','platform.applications.review')),
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 revoked_at TIMESTAMPTZ,
 PRIMARY KEY(account_id,permission)
);
CREATE TABLE auth_sessions (
 id UUID PRIMARY KEY,
 account_id UUID NOT NULL REFERENCES auth_accounts(id),
 token_hash BYTEA NOT NULL UNIQUE CHECK (octet_length(token_hash)=32),
 csrf_hash BYTEA NOT NULL CHECK (octet_length(csrf_hash)=32),
 client TEXT NOT NULL CHECK (client IN ('WEB','ANDROID')),
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 expires_at TIMESTAMPTZ NOT NULL,
 revoked_at TIMESTAMPTZ,
 step_up_at TIMESTAMPTZ,
 CHECK(expires_at>created_at AND expires_at<=created_at+interval '8 hours')
);
CREATE INDEX auth_sessions_account ON auth_sessions(account_id);
CREATE TABLE auth_security_events (
 id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 account_id UUID REFERENCES auth_accounts(id),
 business_id UUID REFERENCES businesses(id),
 action TEXT NOT NULL CHECK (length(action) BETWEEN 1 AND 80),
 target_id UUID,
 reason TEXT NOT NULL CHECK (length(reason) BETWEEN 1 AND 500),
 database_actor TEXT NOT NULL DEFAULT current_user,
 recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE auth_rate_limits (
 key_hash BYTEA PRIMARY KEY CHECK (octet_length(key_hash)=32),
 window_started_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 attempts INTEGER NOT NULL CHECK(attempts BETWEEN 1 AND 1000000)
);
CREATE TABLE auth_challenges (
 id UUID PRIMARY KEY,
 account_id UUID NOT NULL REFERENCES auth_accounts(id),
 purpose TEXT NOT NULL CHECK(purpose IN ('VERIFY_PHONE','VERIFY_EMAIL','LOGIN','RESET_PASSWORD','CHANGE_PHONE','STEP_UP')),
 channel TEXT NOT NULL CHECK(channel IN ('WHATSAPP','EMAIL')),
 destination TEXT NOT NULL CHECK(length(destination) BETWEEN 8 AND 254),
 code_hash BYTEA NOT NULL CHECK(octet_length(code_hash)=32),
 attempts INTEGER NOT NULL DEFAULT 0 CHECK(attempts BETWEEN 0 AND 5),
 delivery TEXT NOT NULL DEFAULT 'PENDING' CHECK(delivery IN ('PENDING','SENT','FAILED','BLOCKED')),
 created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 expires_at TIMESTAMPTZ NOT NULL,
 consumed_at TIMESTAMPTZ,
 CHECK(expires_at>created_at AND expires_at<=created_at+interval '10 minutes')
);
CREATE INDEX auth_challenges_account ON auth_challenges(account_id,created_at DESC);
CREATE FUNCTION auth_identity_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' OR NEW.id IS DISTINCT FROM OLD.id OR NEW.kind IS DISTINCT FROM OLD.kind OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
  RAISE EXCEPTION 'auth identity is permanent' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER auth_identity_immutable BEFORE UPDATE OR DELETE ON auth_accounts FOR EACH ROW EXECUTE FUNCTION auth_identity_guard();
CREATE FUNCTION auth_event_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'security event is immutable' USING ERRCODE='23514'; END $$;
CREATE TRIGGER auth_event_no_mutation BEFORE UPDATE OR DELETE ON auth_security_events FOR EACH ROW EXECUTE FUNCTION auth_event_immutable();
CREATE TRIGGER auth_event_no_truncate BEFORE TRUNCATE ON auth_security_events FOR EACH STATEMENT EXECUTE FUNCTION auth_event_immutable();
CREATE FUNCTION auth_session_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF ROW(NEW.id,NEW.account_id,NEW.token_hash,NEW.csrf_hash,NEW.client,NEW.created_at)
  IS DISTINCT FROM ROW(OLD.id,OLD.account_id,OLD.token_hash,OLD.csrf_hash,OLD.client,OLD.created_at)
  OR NEW.expires_at>OLD.expires_at OR (OLD.revoked_at IS NOT NULL AND NEW.revoked_at IS DISTINCT FROM OLD.revoked_at) THEN
  RAISE EXCEPTION 'session identity/deadline/revocation cannot be rewritten' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER auth_session_permanent BEFORE UPDATE ON auth_sessions FOR EACH ROW EXECUTE FUNCTION auth_session_guard();
