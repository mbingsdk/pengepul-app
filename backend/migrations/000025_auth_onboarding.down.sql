ALTER TABLE auth_challenges DROP CONSTRAINT auth_challenge_invitation;
ALTER TABLE auth_challenges DROP COLUMN invitation_id;
DELETE FROM auth_challenges WHERE purpose IN ('INVITATION','REGISTER');
ALTER TABLE auth_challenges DROP CONSTRAINT auth_challenges_purpose_check;
ALTER TABLE auth_challenges ADD CONSTRAINT auth_challenges_purpose_check CHECK(purpose IN ('VERIFY_PHONE','VERIFY_EMAIL','LOGIN','RESET_PASSWORD','CHANGE_PHONE','STEP_UP'));
DROP TABLE auth_onboarding_operations,auth_application_decisions,auth_business_applications,auth_invitation_activations,auth_owner_invitations;
DROP FUNCTION auth_activation_guard();
DROP FUNCTION auth_application_guard();
