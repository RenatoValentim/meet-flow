CREATE TABLE meetings (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL DEFAULT active_organization() REFERENCES organizations (id),
    department_id uuid NOT NULL REFERENCES departments (id),
    organizer_membership_id uuid NOT NULL REFERENCES memberships (id),
    title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
    agenda text NOT NULL CHECK (char_length(agenda) <= 10000),
    scheduled_at timestamptz,
    status text NOT NULL CHECK (status IN ('scheduled')),
    created_at timestamptz NOT NULL
);

ALTER TABLE meetings ENABLE ROW LEVEL SECURITY;
ALTER TABLE meetings FORCE ROW LEVEL SECURITY;
CREATE POLICY meetings_in_scope ON meetings USING (organization_id = active_organization()) WITH CHECK (organization_id = active_organization());

GRANT SELECT, INSERT ON meetings TO meet_flow_application;
