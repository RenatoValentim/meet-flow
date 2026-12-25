DO $$
DECLARE
    definition text;
BEGIN
    SELECT pg_get_constraintdef(oid) INTO definition
    FROM pg_constraint
    WHERE conrelid = 'audit_records'::regclass AND conname = 'audit_records_action_check';
    definition := regexp_replace(definition, '\]\)\)\)$', ', ''transcript_reviewed''::text])))');
    ALTER TABLE audit_records DROP CONSTRAINT audit_records_action_check;
    EXECUTE 'ALTER TABLE audit_records ADD CONSTRAINT audit_records_action_check ' || definition;
END $$;

ALTER TABLE transcripts
    ADD COLUMN revision integer NOT NULL DEFAULT 0 CHECK (revision >= 0),
    ADD COLUMN reviewed_by uuid REFERENCES users (id),
    ADD COLUMN reviewed_at timestamptz,
    ADD COLUMN needs_new_review boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT transcripts_review_check CHECK ((reviewed_by IS NULL) = (reviewed_at IS NULL)),
    ADD CONSTRAINT transcripts_reviewed_ready_check CHECK (reviewed_at IS NULL OR status = 'ready');

GRANT UPDATE (revision, reviewed_by, reviewed_at, needs_new_review) ON transcripts TO meet_flow_application;
