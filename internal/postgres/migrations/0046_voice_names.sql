DO $$
DECLARE
    definition text;
BEGIN
    SELECT pg_get_constraintdef(oid) INTO definition
    FROM pg_constraint
    WHERE conrelid = 'audit_records'::regclass AND conname = 'audit_records_action_check';
    definition := regexp_replace(definition, '\]\)\)\)$', ', ''voice_named''::text, ''voice_unnamed''::text])))');
    ALTER TABLE audit_records DROP CONSTRAINT audit_records_action_check;
    EXECUTE 'ALTER TABLE audit_records ADD CONSTRAINT audit_records_action_check ' || definition;
END $$;

ALTER TABLE transcript_turns
    DROP CONSTRAINT transcript_turns_meeting_id_fkey,
    ADD CONSTRAINT transcript_turns_meeting_id_fkey FOREIGN KEY (meeting_id) REFERENCES transcripts (meeting_id) ON DELETE CASCADE;

CREATE TABLE transcript_voice_names (
    meeting_id uuid NOT NULL REFERENCES transcripts (meeting_id) ON DELETE CASCADE,
    voice integer NOT NULL CHECK (voice >= 1),
    organization_id uuid NOT NULL DEFAULT active_organization() REFERENCES organizations (id),
    sealed_name bytea NOT NULL,
    PRIMARY KEY (meeting_id, voice)
);

ALTER TABLE transcript_voice_names ENABLE ROW LEVEL SECURITY;
ALTER TABLE transcript_voice_names FORCE ROW LEVEL SECURITY;
CREATE POLICY transcript_voice_names_in_scope ON transcript_voice_names USING (organization_id = active_organization()) WITH CHECK (organization_id = active_organization());

GRANT SELECT, INSERT, DELETE ON transcript_voice_names TO meet_flow_application;
GRANT UPDATE (sealed_name) ON transcript_voice_names TO meet_flow_application;
