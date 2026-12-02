ALTER TABLE audit_records DROP CONSTRAINT audit_records_action_check;
ALTER TABLE audit_records ADD CONSTRAINT audit_records_action_check
    CHECK (action IN ('organization_created', 'organization_admin_invited', 'invitation_accepted',
        'organization_settings_changed', 'department_created', 'department_changed',
        'member_invited', 'invitation_revoked'));

ALTER TABLE invitations DROP CONSTRAINT invitations_role_check;
ALTER TABLE invitations ADD CONSTRAINT invitations_role_check
    CHECK (role IN ('organization_admin', 'department_manager', 'collaborator', 'department_reader'));
ALTER TABLE invitations ADD COLUMN department_id uuid REFERENCES departments (id);
ALTER TABLE invitations ADD CONSTRAINT invitations_department_role
    CHECK ((role = 'organization_admin') = (department_id IS NULL));

CREATE TABLE department_assignments (
    id uuid PRIMARY KEY,
    membership_id uuid NOT NULL REFERENCES memberships (id),
    department_id uuid NOT NULL REFERENCES departments (id),
    role text NOT NULL CHECK (role IN ('department_manager', 'collaborator', 'department_reader')),
    created_at timestamptz NOT NULL,
    UNIQUE (membership_id, department_id)
);

ALTER TABLE department_assignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE department_assignments FORCE ROW LEVEL SECURITY;
CREATE POLICY department_assignments_in_scope ON department_assignments USING (EXISTS (SELECT 1 FROM departments d WHERE d.id = department_id)) WITH CHECK (EXISTS (SELECT 1 FROM departments d WHERE d.id = department_id));

GRANT SELECT, INSERT ON department_assignments TO meet_flow_application;
