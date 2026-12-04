-- +goose Up
ALTER TABLE audit_events ADD COLUMN actor_subject TEXT;

-- +goose Down
ALTER TABLE audit_events DROP COLUMN actor_subject;
