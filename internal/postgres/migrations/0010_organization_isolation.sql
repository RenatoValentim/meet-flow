CREATE FUNCTION active_organization() RETURNS uuid LANGUAGE sql STABLE AS $$
    SELECT NULLIF(current_setting('meet_flow.active_organization', true), '')::uuid
$$;

CREATE FUNCTION acting_user() RETURNS uuid LANGUAGE sql STABLE AS $$
    SELECT NULLIF(current_setting('meet_flow.acting_user', true), '')::uuid
$$;

CREATE FUNCTION in_platform_scope() RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT COALESCE(current_setting('meet_flow.platform_scope', true), '') = 'on'
$$;

ALTER TABLE organizations ENABLE ROW LEVEL SECURITY;
ALTER TABLE organizations FORCE ROW LEVEL SECURITY;
ALTER TABLE memberships ENABLE ROW LEVEL SECURITY;
ALTER TABLE memberships FORCE ROW LEVEL SECURITY;
ALTER TABLE invitations ENABLE ROW LEVEL SECURITY;
ALTER TABLE invitations FORCE ROW LEVEL SECURITY;
ALTER TABLE audit_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_records FORCE ROW LEVEL SECURITY;

CREATE POLICY organizations_in_scope ON organizations USING (in_platform_scope() OR id = active_organization()) WITH CHECK (in_platform_scope() OR id = active_organization());
CREATE POLICY memberships_in_scope ON memberships USING (in_platform_scope() OR organization_id = active_organization()) WITH CHECK (in_platform_scope() OR organization_id = active_organization());
CREATE POLICY invitations_in_scope ON invitations USING (in_platform_scope() OR organization_id = active_organization()) WITH CHECK (in_platform_scope() OR organization_id = active_organization());
CREATE POLICY audit_records_in_scope ON audit_records USING (in_platform_scope() OR organization_id = active_organization()) WITH CHECK (in_platform_scope() OR organization_id = active_organization());

CREATE POLICY memberships_of_acting_user ON memberships FOR SELECT USING (user_id = acting_user());
CREATE POLICY organizations_of_acting_user ON organizations FOR SELECT USING (id IN (SELECT organization_id FROM memberships WHERE user_id = acting_user()));
