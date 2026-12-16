CREATE TABLE audio_chunks (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL DEFAULT active_organization() REFERENCES organizations (id),
    meeting_id uuid NOT NULL REFERENCES meetings (id),
    segment integer NOT NULL CHECK (segment BETWEEN 1 AND 1000),
    number integer NOT NULL CHECK (number BETWEEN 1 AND 100000),
    offset_ms bigint NOT NULL CHECK (offset_ms >= 0),
    media_type text NOT NULL CHECK (media_type IN ('audio/mp4', 'audio/webm')),
    size_bytes integer NOT NULL CHECK (size_bytes BETWEEN 1 AND 5242880),
    checksum bytea NOT NULL CHECK (octet_length(checksum) = 32),
    received_at timestamptz NOT NULL,
    UNIQUE (meeting_id, segment, number)
);

ALTER TABLE audio_chunks ENABLE ROW LEVEL SECURITY;
ALTER TABLE audio_chunks FORCE ROW LEVEL SECURITY;
CREATE POLICY audio_chunks_in_scope ON audio_chunks USING (organization_id = active_organization()) WITH CHECK (organization_id = active_organization());

GRANT SELECT, INSERT ON audio_chunks TO meet_flow_application;
