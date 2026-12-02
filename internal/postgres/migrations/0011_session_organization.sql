ALTER TABLE sessions ADD COLUMN active_organization_id uuid REFERENCES organizations (id);

CREATE VIEW usable_memberships WITH (security_invoker = true) AS
    SELECT m.user_id, m.organization_id, o.name
    FROM memberships m JOIN organizations o ON o.id = m.organization_id
    WHERE m.status = 'active' AND o.status = 'active';

GRANT SELECT ON usable_memberships TO meet_flow_application;
