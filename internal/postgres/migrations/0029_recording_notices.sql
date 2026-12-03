DO $$
DECLARE
    definition text;
BEGIN
    SELECT pg_get_constraintdef(oid) INTO definition
    FROM pg_constraint
    WHERE conrelid = 'audit_records'::regclass AND conname = 'audit_records_action_check';
    definition := regexp_replace(definition, '\]\)\)\)$',
        ', ''default_recording_notice_published''::text, ''recording_notice_published''::text])))');
    ALTER TABLE audit_records DROP CONSTRAINT audit_records_action_check;
    EXECUTE 'ALTER TABLE audit_records ADD CONSTRAINT audit_records_action_check ' || definition;
END $$;

CREATE TABLE platform_recording_notices (
    id uuid PRIMARY KEY,
    version integer NOT NULL UNIQUE CHECK (version >= 1),
    body text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 20000),
    published_by uuid NOT NULL REFERENCES users (id),
    published_at timestamptz NOT NULL
);

ALTER TABLE platform_recording_notices ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_recording_notices FORCE ROW LEVEL SECURITY;
CREATE POLICY platform_recording_notices_readable ON platform_recording_notices FOR SELECT USING (true);
CREATE POLICY platform_recording_notices_published_by_platform ON platform_recording_notices FOR INSERT WITH CHECK (in_platform_scope());

CREATE TABLE organization_recording_notices (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL DEFAULT active_organization() REFERENCES organizations (id),
    version integer NOT NULL CHECK (version >= 1),
    body text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 20000),
    published_by uuid NOT NULL REFERENCES users (id),
    published_at timestamptz NOT NULL,
    UNIQUE (organization_id, version)
);

ALTER TABLE organization_recording_notices ENABLE ROW LEVEL SECURITY;
ALTER TABLE organization_recording_notices FORCE ROW LEVEL SECURITY;
CREATE POLICY organization_recording_notices_in_scope ON organization_recording_notices USING (organization_id = active_organization()) WITH CHECK (organization_id = active_organization());

GRANT SELECT, INSERT ON platform_recording_notices TO meet_flow_application;
GRANT SELECT, INSERT ON organization_recording_notices TO meet_flow_application;
