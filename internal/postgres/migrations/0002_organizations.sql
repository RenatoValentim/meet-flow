CREATE TABLE organizations (
    id uuid PRIMARY KEY,
    name text NOT NULL,
    time_zone text NOT NULL,
    contact_email text NOT NULL CHECK (contact_email = lower(contact_email)),
    status text NOT NULL CHECK (status IN ('pending')),
    created_at timestamptz NOT NULL
);
