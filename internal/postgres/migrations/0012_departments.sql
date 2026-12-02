ALTER TABLE audit_records DROP CONSTRAINT audit_records_action_check;
ALTER TABLE audit_records ADD CONSTRAINT audit_records_action_check
    CHECK (action IN ('organization_created', 'organization_admin_invited', 'invitation_accepted',
        'organization_settings_changed', 'department_created', 'department_changed'));

CREATE TABLE departments (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL DEFAULT active_organization() REFERENCES organizations (id),
    name text NOT NULL,
    code text NOT NULL,
    created_at timestamptz NOT NULL
);

CREATE UNIQUE INDEX departments_unique_name ON departments (organization_id, lower(name));

ALTER TABLE departments ENABLE ROW LEVEL SECURITY;
ALTER TABLE departments FORCE ROW LEVEL SECURITY;
CREATE POLICY departments_in_scope ON departments USING (in_platform_scope() OR organization_id = active_organization()) WITH CHECK (in_platform_scope() OR organization_id = active_organization());

GRANT SELECT, INSERT, UPDATE (name, code) ON departments TO meet_flow_application;
