CREATE TABLE password_recoveries (
    token_hash bytea PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id),
    expires_at timestamptz NOT NULL,
    tries integer NOT NULL DEFAULT 0,
    consumed_at timestamptz
);

GRANT SELECT, INSERT, UPDATE ON password_recoveries TO meet_flow_application;
GRANT UPDATE (password_hash) ON users TO meet_flow_application;
