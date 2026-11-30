-- +goose Up
CREATE TABLE IF NOT EXISTS audit_events (
    event_id VARCHAR(64) PRIMARY KEY,
    timestamp TIMESTAMP WITH TIME ZONE NOT NULL,
    level VARCHAR(16) NOT NULL,
    service VARCHAR(128) NOT NULL,
    event_type VARCHAR(128) NOT NULL,
    message TEXT NOT NULL,
    request_id VARCHAR(128),
    trace_id VARCHAR(128),
    source VARCHAR(128),
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    received_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_audit_events_timestamp_id
    ON audit_events (timestamp DESC, event_id DESC);
CREATE INDEX IF NOT EXISTS idx_audit_events_service ON audit_events (service);
CREATE INDEX IF NOT EXISTS idx_audit_events_level ON audit_events (level);
CREATE INDEX IF NOT EXISTS idx_audit_events_event_type ON audit_events (event_type);
CREATE INDEX IF NOT EXISTS idx_audit_events_request_id
    ON audit_events (request_id)
    WHERE request_id IS NOT NULL AND request_id <> '';

-- +goose Down
DROP TABLE IF EXISTS audit_events;
