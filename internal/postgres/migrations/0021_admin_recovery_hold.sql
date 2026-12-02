ALTER TABLE audit_records DROP CONSTRAINT audit_records_action_check;
ALTER TABLE audit_records ADD CONSTRAINT audit_records_action_check
    CHECK (action IN ('organization_created', 'organization_admin_invited', 'invitation_accepted',
        'organization_settings_changed', 'department_created', 'department_changed',
        'member_invited', 'invitation_revoked',
        'department_assignment_changed', 'department_assignment_removed', 'organization_role_changed',
        'membership_suspended', 'membership_reactivated', 'membership_ended', 'membership_end_date_set',
        'department_inactivated', 'department_reactivated', 'organization_suspended', 'organization_reactivated',
        'admin_recovery_hold_started', 'admin_recovery_hold_cancelled'));

CREATE TABLE admin_recovery_holds (
    token_hash bytea PRIMARY KEY,
    membership_id uuid NOT NULL REFERENCES memberships (id),
    until timestamptz NOT NULL,
    cancelled_at timestamptz
);

ALTER TABLE admin_recovery_holds ENABLE ROW LEVEL SECURITY;
ALTER TABLE admin_recovery_holds FORCE ROW LEVEL SECURITY;
CREATE POLICY admin_recovery_holds_in_scope ON admin_recovery_holds USING (EXISTS (SELECT 1 FROM memberships m WHERE m.id = membership_id)) WITH CHECK (EXISTS (SELECT 1 FROM memberships m WHERE m.id = membership_id));

GRANT SELECT, INSERT ON admin_recovery_holds TO meet_flow_application;
GRANT UPDATE (cancelled_at) ON admin_recovery_holds TO meet_flow_application;

ALTER TABLE password_recoveries ADD COLUMN staged_password_hash text, ADD COLUMN staged_secret bytea;
