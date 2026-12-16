CREATE TABLE recording_devices (
    meeting_id uuid PRIMARY KEY REFERENCES meetings (id),
    organization_id uuid NOT NULL DEFAULT active_organization() REFERENCES organizations (id),
    secret_hash bytea NOT NULL CHECK (octet_length(secret_hash) = 32),
    created_at timestamptz NOT NULL
);

ALTER TABLE recording_devices ENABLE ROW LEVEL SECURITY;
ALTER TABLE recording_devices FORCE ROW LEVEL SECURITY;
CREATE POLICY recording_devices_in_scope ON recording_devices USING (organization_id = active_organization()) WITH CHECK (organization_id = active_organization());

GRANT SELECT, INSERT ON recording_devices TO meet_flow_application;
