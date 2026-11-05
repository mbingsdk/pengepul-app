-- Rollback must revoke new account-issued devices first; never restore access by
-- removing their expiry metadata. Existing pilot devices are unaffected.
DROP TRIGGER auth_disabled_devices ON auth_accounts;
UPDATE weighing_devices d SET revoked=true FROM auth_device_enrollments e WHERE d.business_id=e.business_id AND d.id=e.device_id;
DROP TABLE auth_device_enrollments,auth_client_installations;
DROP FUNCTION auth_enrollment_guard();
DROP FUNCTION auth_disabled_device_revoke();
