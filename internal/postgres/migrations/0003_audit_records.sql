CREATE TABLE audit_records (
    id uuid PRIMARY KEY,
    actor_user_id uuid NOT NULL REFERENCES users (id),
    action text NOT NULL CHECK (action IN ('organization_created')),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    occurred_at timestamptz NOT NULL
);

CREATE FUNCTION refuse_audit_record_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit records are append-only';
END;
$$;

CREATE TRIGGER audit_records_append_only
    BEFORE UPDATE OR DELETE ON audit_records
    FOR EACH ROW EXECUTE FUNCTION refuse_audit_record_change();

CREATE TRIGGER audit_records_no_truncate
    BEFORE TRUNCATE ON audit_records
    FOR EACH STATEMENT EXECUTE FUNCTION refuse_audit_record_change();

CREATE FUNCTION refuse_organization_identity_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.id IS DISTINCT FROM OLD.id OR NEW.contact_email IS DISTINCT FROM OLD.contact_email THEN
        RAISE EXCEPTION 'an organization identifier and contact cannot be changed here';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER organizations_protect_identity
    BEFORE UPDATE ON organizations
    FOR EACH ROW EXECUTE FUNCTION refuse_organization_identity_change();
