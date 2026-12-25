DO $$
DECLARE
    definition text;
BEGIN
    SELECT pg_get_constraintdef(oid) INTO definition
    FROM pg_constraint
    WHERE conrelid = 'audit_records'::regclass AND conname = 'audit_records_action_check';
    definition := regexp_replace(definition, '\]\)\)\)$', ', ''transcript_corrected''::text])))');
    ALTER TABLE audit_records DROP CONSTRAINT audit_records_action_check;
    EXECUTE 'ALTER TABLE audit_records ADD CONSTRAINT audit_records_action_check ' || definition;
END $$;

CREATE TABLE transcript_corrections (
    meeting_id uuid NOT NULL,
    turn integer NOT NULL,
    version integer NOT NULL CHECK (version >= 1),
    organization_id uuid NOT NULL DEFAULT active_organization() REFERENCES organizations (id),
    sealed_text bytea NOT NULL,
    corrected_by uuid NOT NULL REFERENCES users (id),
    corrected_at timestamptz NOT NULL,
    PRIMARY KEY (meeting_id, turn, version),
    FOREIGN KEY (meeting_id, turn) REFERENCES transcript_turns (meeting_id, position) ON DELETE CASCADE
);

ALTER TABLE transcript_corrections ENABLE ROW LEVEL SECURITY;
ALTER TABLE transcript_corrections FORCE ROW LEVEL SECURITY;
CREATE POLICY transcript_corrections_in_scope ON transcript_corrections USING (organization_id = active_organization()) WITH CHECK (organization_id = active_organization());

GRANT SELECT, INSERT ON transcript_corrections TO meet_flow_application;
