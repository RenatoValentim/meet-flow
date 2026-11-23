DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'meet_flow_application') THEN
        CREATE ROLE meet_flow_application NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
EXCEPTION WHEN duplicate_object OR unique_violation THEN
    NULL;
END;
$$;

GRANT USAGE ON SCHEMA public TO meet_flow_application;
GRANT SELECT, INSERT ON users TO meet_flow_application;
GRANT UPDATE (last_accepted_second_factor_step) ON users TO meet_flow_application;
GRANT SELECT ON platform_admins TO meet_flow_application;
GRANT SELECT, INSERT, UPDATE, DELETE ON login_attempts, sessions TO meet_flow_application;
GRANT SELECT, INSERT, UPDATE ON organizations, invitations TO meet_flow_application;
GRANT SELECT, INSERT ON memberships, audit_records, attempt_events TO meet_flow_application;
GRANT USAGE ON SEQUENCE attempt_events_id_seq TO meet_flow_application;
