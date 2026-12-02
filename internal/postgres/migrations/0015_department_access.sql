ALTER TABLE audit_records DROP CONSTRAINT audit_records_action_check;
ALTER TABLE audit_records ADD CONSTRAINT audit_records_action_check
    CHECK (action IN ('organization_created', 'organization_admin_invited', 'invitation_accepted',
        'organization_settings_changed', 'department_created', 'department_changed',
        'member_invited', 'invitation_revoked',
        'department_assignment_changed', 'department_assignment_removed'));

GRANT UPDATE (role), DELETE ON department_assignments TO meet_flow_application;
