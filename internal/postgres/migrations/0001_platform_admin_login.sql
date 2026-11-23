CREATE TABLE users (
    id uuid PRIMARY KEY,
    email text NOT NULL UNIQUE CHECK (email = lower(email)),
    password_hash text NOT NULL,
    sealed_second_factor_secret bytea NOT NULL,
    last_accepted_second_factor_step bigint NOT NULL DEFAULT 0
);

CREATE TABLE platform_admins (
    user_id uuid PRIMARY KEY REFERENCES users (id)
);

CREATE TABLE login_attempts (
    token_hash bytea PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id),
    second_factor_tries integer NOT NULL DEFAULT 0,
    expires_at timestamptz NOT NULL
);

CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id),
    expires_at timestamptz NOT NULL
);
