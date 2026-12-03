ALTER TABLE meetings DROP CONSTRAINT meetings_status_check;
ALTER TABLE meetings ADD CONSTRAINT meetings_status_check CHECK (status IN ('scheduled', 'cancelled'));

GRANT UPDATE (title, agenda, scheduled_at, status) ON meetings TO meet_flow_application;

ALTER TABLE audit_records ADD COLUMN meeting_id uuid REFERENCES meetings (id);
ALTER TABLE audit_records ADD COLUMN changed_fields text[];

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
        'user_blocked', 'user_unblocked', 'meeting_changed', 'meeting_cancelled'));
