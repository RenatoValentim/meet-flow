DO $$
DECLARE
    definition text;
BEGIN
    SELECT pg_get_constraintdef(oid) INTO definition
    FROM pg_constraint
    WHERE conrelid = 'audit_records'::regclass AND conname = 'audit_records_action_check';
    definition := regexp_replace(definition, '\]\)\)\)$', ', ''audio_expired''::text])))');
    ALTER TABLE audit_records DROP CONSTRAINT audit_records_action_check;
    EXECUTE 'ALTER TABLE audit_records ADD CONSTRAINT audit_records_action_check ' || definition;
END $$;

ALTER TABLE audit_records ALTER COLUMN actor_user_id DROP NOT NULL;

CREATE FUNCTION in_audio_expiry_scope() RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT COALESCE(current_setting('meet_flow.audio_expiry_scope', true), '') = 'on'
$$;

CREATE POLICY meetings_audio_due_for_expiry ON meetings FOR SELECT USING (in_audio_expiry_scope() AND status = 'recorded' AND audio_state = 'available');
