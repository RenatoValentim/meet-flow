ALTER TABLE audit_records DROP CONSTRAINT audit_records_action_check;
ALTER TABLE audit_records ADD CONSTRAINT audit_records_action_check
    CHECK (action IN ('organization_created', 'organization_admin_invited', 'invitation_accepted',
        'organization_settings_changed', 'department_created', 'department_changed',
        'member_invited', 'invitation_revoked',
        'department_assignment_changed', 'department_assignment_removed', 'organization_role_changed'));

ALTER TABLE sessions ADD COLUMN second_factor_at timestamptz;
ALTER TABLE users ADD COLUMN pending_second_factor_secret bytea;

GRANT UPDATE (organization_role) ON memberships TO meet_flow_application;
GRANT UPDATE (sealed_second_factor_secret, pending_second_factor_secret) ON users TO meet_flow_application;

CREATE FUNCTION refuse_auditor_department() RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'an organization auditor holds no department assignment'
        USING ERRCODE = 'check_violation', CONSTRAINT = 'auditor_holds_no_department';
END;
$$;

CREATE FUNCTION refuse_assignment_of_auditor() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM memberships WHERE id = NEW.membership_id AND organization_role = 'organization_auditor') THEN
        PERFORM refuse_auditor_department();
    END IF;
    RETURN NEW;
END;
$$;

CREATE FUNCTION refuse_auditor_with_assignment() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.organization_role = 'organization_auditor'
        AND EXISTS (SELECT 1 FROM department_assignments WHERE membership_id = NEW.id) THEN
        PERFORM refuse_auditor_department();
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER department_assignments_never_for_auditors
    BEFORE INSERT OR UPDATE ON department_assignments
    FOR EACH ROW EXECUTE FUNCTION refuse_assignment_of_auditor();

CREATE TRIGGER auditors_never_hold_departments
    BEFORE UPDATE OF organization_role ON memberships
    FOR EACH ROW EXECUTE FUNCTION refuse_auditor_with_assignment();
