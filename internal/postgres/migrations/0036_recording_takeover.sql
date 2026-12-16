DO $$
DECLARE
    definition text;
BEGIN
    SELECT pg_get_constraintdef(oid) INTO definition
    FROM pg_constraint
    WHERE conrelid = 'audit_records'::regclass AND conname = 'audit_records_action_check';
    definition := regexp_replace(definition, '\]\)\)\)$', ', ''recording_taken_over''::text])))');
    ALTER TABLE audit_records DROP CONSTRAINT audit_records_action_check;
    EXECUTE 'ALTER TABLE audit_records ADD CONSTRAINT audit_records_action_check ' || definition;
END $$;

GRANT UPDATE (secret_hash) ON recording_devices TO meet_flow_application;
