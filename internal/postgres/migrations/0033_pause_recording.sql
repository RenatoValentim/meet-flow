DO $$
DECLARE
    definition text;
BEGIN
    SELECT pg_get_constraintdef(oid) INTO definition
    FROM pg_constraint
    WHERE conrelid = 'meetings'::regclass AND conname = 'meetings_status_check';
    definition := regexp_replace(definition, '\]\)\)\)$', ', ''paused''::text])))');
    ALTER TABLE meetings DROP CONSTRAINT meetings_status_check;
    EXECUTE 'ALTER TABLE meetings ADD CONSTRAINT meetings_status_check ' || definition;
END $$;

CREATE TABLE recording_pauses (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL DEFAULT active_organization() REFERENCES organizations (id),
    meeting_id uuid NOT NULL REFERENCES meetings (id),
    paused_at timestamptz NOT NULL,
    resumed_at timestamptz,
    CHECK (resumed_at IS NULL OR resumed_at >= paused_at)
);

CREATE UNIQUE INDEX recording_pauses_one_open_per_meeting ON recording_pauses (meeting_id) WHERE resumed_at IS NULL;

ALTER TABLE recording_pauses ENABLE ROW LEVEL SECURITY;
ALTER TABLE recording_pauses FORCE ROW LEVEL SECURITY;
CREATE POLICY recording_pauses_in_scope ON recording_pauses USING (organization_id = active_organization()) WITH CHECK (organization_id = active_organization());

GRANT SELECT, INSERT ON recording_pauses TO meet_flow_application;
GRANT UPDATE (resumed_at) ON recording_pauses TO meet_flow_application;
