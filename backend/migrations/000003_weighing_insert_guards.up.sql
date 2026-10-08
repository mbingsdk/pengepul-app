-- Protect closed sessions even when a caller bypasses application validation.
CREATE FUNCTION weighing_guard_insert() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE session_state TEXT;
BEGIN
    SELECT state INTO session_state FROM weighing_sessions
      WHERE business_id=NEW.business_id AND id=NEW.session_id FOR UPDATE;
    IF session_state IS NULL OR
       (TG_TABLE_NAME='weighing_entries' AND session_state NOT IN ('DRAFT','IN_PROGRESS')) OR
       (TG_TABLE_NAME='weighing_corrections' AND session_state='CANCELED') THEN
        RAISE EXCEPTION 'weighing session does not permit this record' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER weighing_entries_insert_guard BEFORE INSERT ON weighing_entries
    FOR EACH ROW EXECUTE FUNCTION weighing_guard_insert();
CREATE TRIGGER weighing_corrections_insert_guard BEFORE INSERT ON weighing_corrections
    FOR EACH ROW EXECUTE FUNCTION weighing_guard_insert();
