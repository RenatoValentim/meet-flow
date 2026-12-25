ALTER TABLE transcript_corrections
    DROP CONSTRAINT transcript_corrections_meeting_id_turn_fkey,
    ADD CONSTRAINT transcript_corrections_meeting_id_fkey FOREIGN KEY (meeting_id) REFERENCES transcripts (meeting_id) ON DELETE CASCADE,
    ADD CONSTRAINT transcript_corrections_turn_check CHECK (turn >= 1),
    ADD COLUMN start_ms bigint CHECK (start_ms >= 0),
    ADD COLUMN end_ms bigint,
    ADD COLUMN segment integer CHECK (segment >= 1),
    ADD COLUMN audio_offset_ms bigint CHECK (audio_offset_ms >= 0),
    ADD COLUMN voice integer CHECK (voice >= 1),
    ADD COLUMN overlapping boolean,
    ADD COLUMN unintelligible boolean,
    ADD COLUMN removed boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT transcript_corrections_times_check CHECK (end_ms >= start_ms);
