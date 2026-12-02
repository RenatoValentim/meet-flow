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
        'platform_admin_invited', 'platform_admin_created', 'platform_recovery_authorized'));

ALTER TABLE audit_records ALTER COLUMN organization_id DROP NOT NULL;

CREATE TABLE platform_admin_invitations (
    token_hash bytea PRIMARY KEY,
    email text NOT NULL CHECK (email = lower(email)),
    user_id uuid NOT NULL UNIQUE,
    invited_by uuid NOT NULL REFERENCES users (id),
    expires_at timestamptz NOT NULL,
    staged_password_hash text,
    staged_secret bytea,
    consumed_at timestamptz
);

ALTER TABLE platform_admins ADD COLUMN recovery_authorized_until timestamptz,
    ADD COLUMN recovery_authorized_by uuid REFERENCES users (id);

GRANT SELECT, INSERT, UPDATE ON platform_admin_invitations TO meet_flow_application;
GRANT INSERT ON platform_admins TO meet_flow_application;
GRANT UPDATE (recovery_authorized_until, recovery_authorized_by) ON platform_admins TO meet_flow_application;
