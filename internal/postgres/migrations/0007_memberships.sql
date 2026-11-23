CREATE TABLE memberships (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    name text NOT NULL,
    job_title text NOT NULL,
    organization_role text CHECK (organization_role IN ('organization_admin', 'organization_auditor')),
    status text NOT NULL CHECK (status IN ('active', 'suspended', 'ended')),
    created_at timestamptz NOT NULL
);

CREATE UNIQUE INDEX memberships_one_open_per_user_organization
    ON memberships (user_id, organization_id) WHERE status <> 'ended';

CREATE FUNCTION refuse_platform_admin_membership() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_TABLE_NAME = 'memberships' AND EXISTS (SELECT 1 FROM platform_admins WHERE user_id = NEW.user_id)
        OR TG_TABLE_NAME = 'platform_admins' AND EXISTS (SELECT 1 FROM memberships WHERE user_id = NEW.user_id) THEN
        RAISE EXCEPTION 'a platform admin never holds a membership'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'platform_admin_holds_no_membership';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER memberships_never_for_platform_admins
    BEFORE INSERT OR UPDATE OF user_id ON memberships
    FOR EACH ROW EXECUTE FUNCTION refuse_platform_admin_membership();

CREATE TRIGGER platform_admins_never_hold_memberships
    BEFORE INSERT OR UPDATE OF user_id ON platform_admins
    FOR EACH ROW EXECUTE FUNCTION refuse_platform_admin_membership();
