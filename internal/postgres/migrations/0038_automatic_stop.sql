DO $$
DECLARE
    definition text;
BEGIN
    SELECT pg_get_constraintdef(oid) INTO definition
    FROM pg_constraint
    WHERE conrelid = 'audit_records'::regclass AND conname = 'audit_records_action_check';
    definition := regexp_replace(definition, '\]\)\)\)$', ', ''recording_stopped_automatically''::text])))');
    ALTER TABLE audit_records DROP CONSTRAINT audit_records_action_check;
    EXECUTE 'ALTER TABLE audit_records ADD CONSTRAINT audit_records_action_check ' || definition;
END $$;

CREATE POLICY meetings_recording_in_platform_scope ON meetings FOR SELECT USING (in_platform_scope() AND status IN ('recording', 'paused'));
CREATE POLICY recording_confirmations_in_platform_scope ON recording_confirmations FOR SELECT USING (in_platform_scope());
