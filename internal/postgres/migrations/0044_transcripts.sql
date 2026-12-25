DO $$
DECLARE
    definition text;
BEGIN
    SELECT pg_get_constraintdef(oid) INTO definition
    FROM pg_constraint
    WHERE conrelid = 'audit_records'::regclass AND conname = 'audit_records_action_check';
    definition := regexp_replace(definition, '\]\)\)\)$', ', ''transcript_ready''::text])))');
    ALTER TABLE audit_records DROP CONSTRAINT audit_records_action_check;
    EXECUTE 'ALTER TABLE audit_records ADD CONSTRAINT audit_records_action_check ' || definition;
END $$;

CREATE FUNCTION in_transcription_scope() RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT COALESCE(current_setting('meet_flow.transcription_scope', true), '') = 'on'
$$;

CREATE TABLE transcripts (
    meeting_id uuid PRIMARY KEY REFERENCES meetings (id),
    organization_id uuid NOT NULL DEFAULT active_organization() REFERENCES organizations (id),
    status text NOT NULL CHECK (status IN ('in_progress', 'ready', 'failed')),
    requested_at timestamptz NOT NULL,
    job_id uuid,
    held_until timestamptz,
    ready_at timestamptz,
    voices_need_checking boolean NOT NULL DEFAULT false,
    CHECK ((status = 'ready') = (ready_at IS NOT NULL))
);

ALTER TABLE transcripts ENABLE ROW LEVEL SECURITY;
ALTER TABLE transcripts FORCE ROW LEVEL SECURITY;
CREATE POLICY transcripts_in_scope ON transcripts USING (organization_id = active_organization()) WITH CHECK (organization_id = active_organization());
CREATE POLICY transcripts_waiting ON transcripts FOR SELECT USING (in_transcription_scope() AND status = 'in_progress');

GRANT SELECT, INSERT, DELETE ON transcripts TO meet_flow_application;
GRANT UPDATE (status, job_id, held_until, ready_at, voices_need_checking) ON transcripts TO meet_flow_application;

CREATE TABLE transcript_turns (
    meeting_id uuid NOT NULL REFERENCES transcripts (meeting_id),
    position integer NOT NULL CHECK (position >= 1),
    organization_id uuid NOT NULL DEFAULT active_organization() REFERENCES organizations (id),
    start_ms bigint NOT NULL CHECK (start_ms >= 0),
    end_ms bigint NOT NULL,
    segment integer NOT NULL CHECK (segment >= 1),
    audio_offset_ms bigint NOT NULL CHECK (audio_offset_ms >= 0),
    voice integer NOT NULL CHECK (voice >= 1),
    sealed_text bytea NOT NULL,
    overlapping boolean NOT NULL,
    unintelligible boolean NOT NULL,
    PRIMARY KEY (meeting_id, position),
    CHECK (end_ms >= start_ms)
);

ALTER TABLE transcript_turns ENABLE ROW LEVEL SECURITY;
ALTER TABLE transcript_turns FORCE ROW LEVEL SECURITY;
CREATE POLICY transcript_turns_in_scope ON transcript_turns USING (organization_id = active_organization()) WITH CHECK (organization_id = active_organization());

GRANT SELECT, INSERT ON transcript_turns TO meet_flow_application;
