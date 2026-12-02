ALTER TABLE audit_records DROP CONSTRAINT audit_records_action_check;
ALTER TABLE audit_records ADD CONSTRAINT audit_records_action_check
    CHECK (action IN ('organization_created', 'organization_admin_invited', 'invitation_accepted',
        'organization_settings_changed', 'department_created', 'department_changed',
        'member_invited', 'invitation_revoked',
        'department_assignment_changed', 'department_assignment_removed', 'organization_role_changed',
        'membership_suspended', 'membership_reactivated', 'membership_ended', 'membership_end_date_set',
        'department_inactivated', 'department_reactivated', 'organization_suspended', 'organization_reactivated',
        'admin_recovery_hold_started', 'admin_recovery_hold_cancelled',
        'organization_admin_left', 'admin_appointment_requested', 'organization_contact_change_requested'));

ALTER TABLE invitations ADD COLUMN appointment boolean NOT NULL DEFAULT false;
ALTER TABLE organizations ADD COLUMN pending_contact_email text CHECK (pending_contact_email = lower(pending_contact_email)),
    ADD COLUMN contact_change_at timestamptz;

CREATE TABLE admin_appointments (
    token_hash bytea PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    email text NOT NULL CHECK (email = lower(email)),
    requested_by uuid NOT NULL REFERENCES users (id),
    expires_at timestamptz NOT NULL,
    confirmed_at timestamptz
);

ALTER TABLE admin_appointments ENABLE ROW LEVEL SECURITY;
ALTER TABLE admin_appointments FORCE ROW LEVEL SECURITY;
CREATE POLICY admin_appointments_in_scope ON admin_appointments USING (in_platform_scope() OR organization_id = active_organization()) WITH CHECK (in_platform_scope() OR organization_id = active_organization());

GRANT SELECT, INSERT, UPDATE (confirmed_at) ON admin_appointments TO meet_flow_application;

CREATE FUNCTION effective_contact(o organizations, now timestamptz) RETURNS text LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN o.contact_change_at <= now THEN o.pending_contact_email ELSE o.contact_email END
$$;

CREATE OR REPLACE FUNCTION refuse_organization_identity_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.id IS DISTINCT FROM OLD.id
        OR NEW.contact_email IS DISTINCT FROM OLD.contact_email AND NEW.contact_email IS DISTINCT FROM OLD.pending_contact_email THEN
        RAISE EXCEPTION 'an organization identifier and contact cannot be changed here';
    END IF;
    RETURN NEW;
END;
$$;
