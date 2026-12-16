DO $$
DECLARE
    definition text;
BEGIN
    SELECT pg_get_constraintdef(oid) INTO definition
    FROM pg_constraint
    WHERE conrelid = 'meetings'::regclass AND conname = 'meetings_status_check';
    definition := regexp_replace(definition, '\]\)\)\)$', ', ''uploading''::text, ''recorded''::text])))');
    ALTER TABLE meetings DROP CONSTRAINT meetings_status_check;
    EXECUTE 'ALTER TABLE meetings ADD CONSTRAINT meetings_status_check ' || definition;
END $$;

DO $$
DECLARE
    definition text;
BEGIN
    SELECT pg_get_constraintdef(oid) INTO definition
    FROM pg_constraint
    WHERE conrelid = 'audit_records'::regclass AND conname = 'audit_records_action_check';
    definition := regexp_replace(definition, '\]\)\)\)$', ', ''recording_finished''::text])))');
    ALTER TABLE audit_records DROP CONSTRAINT audit_records_action_check;
    EXECUTE 'ALTER TABLE audit_records ADD CONSTRAINT audit_records_action_check ' || definition;
END $$;

ALTER TABLE meetings ADD COLUMN audio_state text CHECK (audio_state IN ('available', 'expired', 'discarded'));
ALTER TABLE meetings ADD COLUMN recorded_at timestamptz;
ALTER TABLE meetings ADD CONSTRAINT meetings_recorded_has_audio_state
    CHECK ((status = 'recorded') = (audio_state IS NOT NULL AND recorded_at IS NOT NULL));

GRANT UPDATE (audio_state, recorded_at) ON meetings TO meet_flow_application;

CREATE TABLE recording_segments (
    meeting_id uuid NOT NULL REFERENCES meetings (id),
    segment integer NOT NULL CHECK (segment BETWEEN 1 AND 1000),
    organization_id uuid NOT NULL DEFAULT active_organization() REFERENCES organizations (id),
    chunks integer NOT NULL CHECK (chunks BETWEEN 1 AND 100000),
    end_offset_ms bigint NOT NULL CHECK (end_offset_ms BETWEEN 1 AND 5400000),
    PRIMARY KEY (meeting_id, segment)
);

ALTER TABLE recording_segments ENABLE ROW LEVEL SECURITY;
ALTER TABLE recording_segments FORCE ROW LEVEL SECURITY;
CREATE POLICY recording_segments_in_scope ON recording_segments USING (organization_id = active_organization()) WITH CHECK (organization_id = active_organization());

GRANT SELECT, INSERT ON recording_segments TO meet_flow_application;
