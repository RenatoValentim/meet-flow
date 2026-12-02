ALTER TABLE users ALTER COLUMN sealed_second_factor_secret DROP NOT NULL;
ALTER TABLE login_attempts ADD COLUMN email_code_hash bytea;
