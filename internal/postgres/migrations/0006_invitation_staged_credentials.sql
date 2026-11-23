ALTER TABLE invitations
    ADD COLUMN staged_name text,
    ADD COLUMN staged_job_title text,
    ADD COLUMN staged_password_hash text,
    ADD COLUMN staged_sealed_secret bytea;
