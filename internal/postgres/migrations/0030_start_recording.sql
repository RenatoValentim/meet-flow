DO $$
DECLARE
    definition text;
BEGIN
    SELECT pg_get_constraintdef(oid) INTO definition
    FROM pg_constraint
    WHERE conrelid = 'meetings'::regclass AND conname = 'meetings_status_check';
    IF definition ~ '\]\)\)\)$' THEN
        definition := regexp_replace(definition, '\]\)\)\)$', ', ''recording''::text])))');
    ELSE
        definition := regexp_replace(definition, '^CHECK \(\(status = (''[a-z_]+''::text)\)\)$', 'CHECK ((status = ANY (ARRAY[\1, ''recording''::text])))');
    END IF;
    ALTER TABLE meetings DROP CONSTRAINT meetings_status_check;
    EXECUTE 'ALTER TABLE meetings ADD CONSTRAINT meetings_status_check ' || definition;
END $$;

GRANT UPDATE (status) ON meetings TO meet_flow_application;

DO $$
DECLARE
    definition text;
BEGIN
    SELECT pg_get_constraintdef(oid) INTO definition
    FROM pg_constraint
    WHERE conrelid = 'audit_records'::regclass AND conname = 'audit_records_action_check';
    definition := regexp_replace(definition, '\]\)\)\)$', ', ''meeting_participant_added''::text])))');
    ALTER TABLE audit_records DROP CONSTRAINT audit_records_action_check;
    EXECUTE 'ALTER TABLE audit_records ADD CONSTRAINT audit_records_action_check ' || definition;
END $$;

ALTER TABLE audit_records
    ADD COLUMN meeting_id uuid REFERENCES meetings (id),
    ADD COLUMN changed_fields text[],
    ADD CONSTRAINT audit_records_meeting_fields CHECK ((meeting_id IS NULL) = (changed_fields IS NULL));

CREATE TABLE recording_confirmations (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL DEFAULT active_organization() REFERENCES organizations (id),
    meeting_id uuid NOT NULL UNIQUE REFERENCES meetings (id),
    membership_id uuid NOT NULL REFERENCES memberships (id),
    platform_notice_id uuid REFERENCES platform_recording_notices (id),
    organization_notice_id uuid REFERENCES organization_recording_notices (id),
    notice_version integer NOT NULL CHECK (notice_version >= 1),
    confirmed_at timestamptz NOT NULL,
    CHECK ((platform_notice_id IS NULL) <> (organization_notice_id IS NULL))
);

ALTER TABLE recording_confirmations ENABLE ROW LEVEL SECURITY;
ALTER TABLE recording_confirmations FORCE ROW LEVEL SECURITY;
CREATE POLICY recording_confirmations_in_scope ON recording_confirmations USING (organization_id = active_organization()) WITH CHECK (organization_id = active_organization());

CREATE TABLE recording_attendances (
    confirmation_id uuid NOT NULL REFERENCES recording_confirmations (id),
    organization_id uuid NOT NULL DEFAULT active_organization() REFERENCES organizations (id),
    participant_id uuid NOT NULL REFERENCES meeting_participants (id),
    PRIMARY KEY (confirmation_id, participant_id)
);

ALTER TABLE recording_attendances ENABLE ROW LEVEL SECURITY;
ALTER TABLE recording_attendances FORCE ROW LEVEL SECURITY;
CREATE POLICY recording_attendances_in_scope ON recording_attendances USING (organization_id = active_organization()) WITH CHECK (organization_id = active_organization());

GRANT SELECT, INSERT ON recording_confirmations TO meet_flow_application;
GRANT SELECT, INSERT ON recording_attendances TO meet_flow_application;
