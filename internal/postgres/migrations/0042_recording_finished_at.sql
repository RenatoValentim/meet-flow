ALTER TABLE meetings ADD COLUMN finished_at timestamptz;

GRANT UPDATE (finished_at) ON meetings TO meet_flow_application;
