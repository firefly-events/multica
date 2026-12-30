ALTER TABLE autopilot
    DROP COLUMN IF EXISTS paused_by,
    DROP COLUMN IF EXISTS paused_at;
