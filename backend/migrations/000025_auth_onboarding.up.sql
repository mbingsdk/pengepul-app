-- Pending invitation is deliberately separate from an active membership.
CREATE TABLE auth_owner_invitations (
 id UUID PRIMARY KEY,
 business_id UUID NOT NULL REFERENCES businesses(id),
 account_id UUID NOT NULL REFERENCES auth_accounts(id),
 invited_by UUID NOT NULL REFERENCES auth_accounts(id),
 activation_method TEXT NOT NULL CHECK(activation_method IN ('WHATSAPP_OTP','EMAIL_PASSWORD')),
 reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 8 AND 500),
 created_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp(),
 expires_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp()+interval '7 days',
 UNIQUE(business_id,account_id),
 UNIQUE(business_id,id),
 CHECK(expires_at>created_at AND expires_at<=created_at+interval '7 days')
);
CREATE TABLE auth_invitation_activations (
 invitation_id UUID PRIMARY KEY REFERENCES auth_owner_invitations(id),
 business_id UUID NOT NULL,
 account_id UUID NOT NULL,
 activated_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY(business_id,invitation_id) REFERENCES auth_owner_invitations(business_id,id),
 FOREIGN KEY(business_id,account_id) REFERENCES memberships(business_id,user_id)
);
CREATE TABLE auth_business_applications (
 id UUID PRIMARY KEY,
 account_id UUID NOT NULL UNIQUE REFERENCES auth_accounts(id),
 business_name TEXT NOT NULL CHECK(length(trim(business_name)) BETWEEN 1 AND 160),
 timezone TEXT NOT NULL CHECK(length(timezone) BETWEEN 1 AND 80),
 submitted_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE auth_application_decisions (
 application_id UUID PRIMARY KEY REFERENCES auth_business_applications(id),
 operator_id UUID NOT NULL REFERENCES auth_accounts(id),
 decision TEXT NOT NULL CHECK(decision IN ('APPROVED','REJECTED')),
 reason TEXT NOT NULL CHECK(length(trim(reason)) BETWEEN 8 AND 500),
 business_id UUID UNIQUE REFERENCES businesses(id),
 decided_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
 CHECK((decision='APPROVED')=(business_id IS NOT NULL))
);
CREATE TABLE auth_onboarding_operations (
 operation_id UUID PRIMARY KEY,
 actor_id UUID NOT NULL REFERENCES auth_accounts(id),
 kind TEXT NOT NULL CHECK(kind IN ('CREATE_TENANT','RESEND_INVITATION','APPLY','DECIDE')),
 payload_hash BYTEA NOT NULL CHECK(octet_length(payload_hash)=32),
 business_id UUID REFERENCES businesses(id),
 result JSONB NOT NULL CHECK(jsonb_typeof(result)='object'),
 recorded_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
ALTER TABLE auth_challenges ADD COLUMN invitation_id UUID REFERENCES auth_owner_invitations(id);
ALTER TABLE auth_challenges DROP CONSTRAINT auth_challenges_purpose_check;
ALTER TABLE auth_challenges ADD CONSTRAINT auth_challenges_purpose_check CHECK(purpose IN ('VERIFY_PHONE','VERIFY_EMAIL','LOGIN','RESET_PASSWORD','CHANGE_PHONE','STEP_UP','INVITATION','REGISTER'));
ALTER TABLE auth_challenges ADD CONSTRAINT auth_challenge_invitation CHECK((purpose='INVITATION')=(invitation_id IS NOT NULL));
DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['auth_owner_invitations','auth_invitation_activations','auth_business_applications','auth_application_decisions','auth_onboarding_operations'] LOOP
  EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION auth_event_immutable()',t);
  EXECUTE format('CREATE TRIGGER immutable_table BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION auth_event_immutable()',t);
 END LOOP;
END $$;
CREATE FUNCTION auth_activation_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM auth_owner_invitations i JOIN auth_accounts a ON a.id=i.account_id
  JOIN memberships m ON m.business_id=i.business_id AND m.user_id=a.id
  WHERE i.id=NEW.invitation_id AND i.business_id=NEW.business_id AND i.account_id=NEW.account_id
  AND i.expires_at>clock_timestamp() AND a.disabled_at IS NULL AND a.kind='TENANT'
  AND a.phone_verified_at IS NOT NULL AND m.role='OWNER'
  AND (i.activation_method='WHATSAPP_OTP' OR (a.email_verified_at IS NOT NULL AND a.password_hash IS NOT NULL))) THEN
  RAISE EXCEPTION 'invitation proof required' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER activation_proof BEFORE INSERT ON auth_invitation_activations FOR EACH ROW EXECUTE FUNCTION auth_activation_guard();
CREATE FUNCTION auth_application_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE subject uuid;
BEGIN
 IF TG_TABLE_NAME='auth_business_applications' THEN subject:=NEW.account_id;
 ELSE SELECT account_id INTO subject FROM auth_business_applications WHERE id=NEW.application_id;
 END IF;
 IF NOT EXISTS(SELECT 1 FROM auth_accounts WHERE id=subject AND kind='TENANT' AND disabled_at IS NULL
  AND phone_verified_at IS NOT NULL AND (email IS NULL OR email_verified_at IS NOT NULL)) THEN
  RAISE EXCEPTION 'verified applicant required' USING ERRCODE='23514';
 END IF;
 IF TG_TABLE_NAME='auth_application_decisions' THEN
  IF NOT EXISTS(SELECT 1 FROM auth_accounts WHERE id=NEW.operator_id AND kind='PLATFORM_OWNER' AND disabled_at IS NULL) THEN
   RAISE EXCEPTION 'platform operator required' USING ERRCODE='23514';
  END IF;
  IF NEW.decision='APPROVED' AND NOT EXISTS(SELECT 1 FROM memberships WHERE business_id=NEW.business_id AND user_id=subject AND role='OWNER') THEN
   RAISE EXCEPTION 'approved owner membership required' USING ERRCODE='23514';
  END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER application_proof BEFORE INSERT ON auth_business_applications FOR EACH ROW EXECUTE FUNCTION auth_application_guard();
CREATE TRIGGER decision_proof BEFORE INSERT ON auth_application_decisions FOR EACH ROW EXECUTE FUNCTION auth_application_guard();
