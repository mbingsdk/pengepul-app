DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM platform_trial_events) OR EXISTS(SELECT 1 FROM platform_trial_grants) OR EXISTS(SELECT 1 FROM platform_trial_audit) THEN
  RAISE EXCEPTION 'trial foundation is in use; preserve evidence with a forward fix' USING ERRCODE='23514';
 END IF;
END $$;
DROP TABLE platform_trial_audit,platform_trial_events,platform_trial_grants;
DROP FUNCTION platform_trial_complete(),platform_trial_start_guard(),platform_trial_immutable();
