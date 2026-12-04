-- +goose Up
-- Some checkouts applied version 1 with VARCHAR(36). Restore its original
-- capacity in those databases without truncating any IDs.
ALTER TABLE audit_events ALTER COLUMN event_id TYPE VARCHAR(64);

-- +goose Down
-- The canonical version 1 already uses VARCHAR(64).
SELECT 1;
