-- Autopilot pause attribution (PANT-3989).
-- Store who paused an autopilot and when, alongside pause_reason.
ALTER TABLE autopilot ADD COLUMN IF NOT EXISTS paused_at TIMESTAMPTZ DEFAULT NULL;
ALTER TABLE autopilot ADD COLUMN IF NOT EXISTS paused_by UUID DEFAULT NULL;
