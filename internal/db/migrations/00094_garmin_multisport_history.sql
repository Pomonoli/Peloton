-- +goose Up
-- The activity page now contains all supported sports. Old offsets refer
-- to a cycling-only page. Replay discovery under the existing source keys.
UPDATE garmin_connections
SET lease = NULL,
    lease_until = NULL,
    window_start = NULL,
    watermark = NULL,
    cursor_day = NULL,
    next_run = CASE WHEN needs_key THEN NULL ELSE GREATEST(now(), next_run) END,
    page_offset = 0,
    history_complete = false,
    history_rides = 0,
    summary_only = 0,
    skipped = 0;
