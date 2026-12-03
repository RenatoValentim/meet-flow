CREATE TABLE meeting_participants (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL DEFAULT active_organization() REFERENCES organizations (id),
    meeting_id uuid NOT NULL REFERENCES meetings (id),
    membership_id uuid REFERENCES memberships (id),
    name text CHECK (char_length(name) BETWEEN 1 AND 200),
    role text NOT NULL DEFAULT '' CHECK (char_length(role) <= 200),
    created_at timestamptz NOT NULL,
    CHECK ((membership_id IS NOT NULL AND name IS NULL AND role = '') OR (membership_id IS NULL AND name IS NOT NULL))
);

CREATE UNIQUE INDEX meeting_participants_membership ON meeting_participants (meeting_id, membership_id) WHERE membership_id IS NOT NULL;
CREATE INDEX meeting_participants_meeting ON meeting_participants (meeting_id, created_at);

ALTER TABLE meeting_participants ENABLE ROW LEVEL SECURITY;
ALTER TABLE meeting_participants FORCE ROW LEVEL SECURITY;
CREATE POLICY meeting_participants_in_scope ON meeting_participants USING (organization_id = active_organization()) WITH CHECK (organization_id = active_organization());

GRANT SELECT, INSERT ON meeting_participants TO meet_flow_application;
