ALTER TABLE audit_records DROP CONSTRAINT audit_records_action_check;
ALTER TABLE audit_records ADD CONSTRAINT audit_records_action_check
    CHECK (action IN ('organization_created', 'organization_admin_invited', 'invitation_accepted',
        'organization_settings_changed', 'department_created', 'department_changed',
        'member_invited', 'invitation_revoked',
        'department_assignment_changed', 'department_assignment_removed', 'organization_role_changed',
        'membership_suspended', 'membership_reactivated', 'membership_ended', 'membership_end_date_set',
        'department_inactivated', 'department_reactivated', 'organization_suspended', 'organization_reactivated',
        'admin_recovery_hold_started', 'admin_recovery_hold_cancelled',
        'organization_admin_left', 'admin_appointment_requested', 'organization_contact_change_requested',
        'platform_admin_invited', 'platform_admin_created', 'platform_recovery_authorized',
        'user_blocked', 'user_unblocked'));

ALTER TABLE users ADD COLUMN blocked_at timestamptz;
GRANT UPDATE (blocked_at) ON users TO meet_flow_application;
