ALTER TABLE invitations
    ADD COLUMN code_hash bytea,
    ADD COLUMN code_expires_at timestamptz,
    ADD COLUMN code_tries integer NOT NULL DEFAULT 0,
    ADD COLUMN proof_hash bytea;
