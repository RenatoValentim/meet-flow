ALTER TABLE recording_segments ADD COLUMN missing_chunks integer[] NOT NULL DEFAULT '{}';
