CREATE TABLE attempt_events (
    id bigserial PRIMARY KEY,
    scope text NOT NULL,
    subject text NOT NULL,
    occurred_at timestamptz NOT NULL
);

CREATE INDEX attempt_events_lookup ON attempt_events (scope, subject, occurred_at);
