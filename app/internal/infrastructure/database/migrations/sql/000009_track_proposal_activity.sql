-- +goose Up
ALTER TABLE curriculum_proposals ADD COLUMN authored_at TIMESTAMPTZ;
-- Existing proposals retain their creation time as the activity fallback.
ALTER TABLE curriculum_proposals ALTER COLUMN authored_at SET DEFAULT clock_timestamp();

-- +goose Down
ALTER TABLE curriculum_proposals DROP COLUMN authored_at;
