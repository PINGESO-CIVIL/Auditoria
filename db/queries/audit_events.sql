-- name: InsertEvent :exec
INSERT INTO audit_events (
    event_id, timestamp, level, service, event_type, message,
    request_id, trace_id, source, metadata, received_at, actor_subject
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);

-- name: GetEventByID :one
SELECT * FROM audit_events
WHERE event_id = $1;

-- name: ListEvents :many
SELECT * FROM audit_events
WHERE (sqlc.narg(from_time)::timestamptz IS NULL OR timestamp >= sqlc.narg(from_time))
  AND (sqlc.narg(to_time)::timestamptz IS NULL OR timestamp <= sqlc.narg(to_time))
  AND (sqlc.narg(filter_level)::text IS NULL OR level = sqlc.narg(filter_level))
  AND (sqlc.narg(filter_service)::text IS NULL OR service = sqlc.narg(filter_service))
  AND (sqlc.narg(filter_event_type)::text IS NULL OR event_type = sqlc.narg(filter_event_type))
  AND (sqlc.narg(filter_request_id)::text IS NULL OR request_id = sqlc.narg(filter_request_id))
  AND (
      sqlc.narg(cursor_time)::timestamptz IS NULL
      OR (timestamp, event_id) < (sqlc.narg(cursor_time), sqlc.narg(cursor_id)::varchar)
  )
ORDER BY timestamp DESC, event_id DESC
LIMIT sqlc.arg(fetch_limit)::bigint;

-- name: CountEvents :one
SELECT count(*) FROM audit_events
WHERE (sqlc.narg(from_time)::timestamptz IS NULL OR timestamp >= sqlc.narg(from_time))
  AND (sqlc.narg(to_time)::timestamptz IS NULL OR timestamp <= sqlc.narg(to_time));

-- name: CountEventsByLevel :many
SELECT level, count(*) AS count
FROM audit_events
WHERE (sqlc.narg(from_time)::timestamptz IS NULL OR timestamp >= sqlc.narg(from_time))
  AND (sqlc.narg(to_time)::timestamptz IS NULL OR timestamp <= sqlc.narg(to_time))
GROUP BY level
ORDER BY count DESC, level ASC;

-- name: CountEventsByService :many
SELECT service, count(*) AS count
FROM audit_events
WHERE (sqlc.narg(from_time)::timestamptz IS NULL OR timestamp >= sqlc.narg(from_time))
  AND (sqlc.narg(to_time)::timestamptz IS NULL OR timestamp <= sqlc.narg(to_time))
GROUP BY service
ORDER BY count DESC, service ASC;

-- name: GetEventTimeline :many
SELECT
    (CASE sqlc.arg(group_by)::text
        WHEN 'level' THEN level
        WHEN 'service' THEN service
        ELSE 'all'
    END)::text AS group_key,
    date_bin(
        (sqlc.arg(bucket_interval)::text)::interval,
        timestamp,
        TIMESTAMPTZ '1970-01-01T00:00:00Z'
    )::timestamptz AS bucket,
    count(*) AS count
FROM audit_events
WHERE timestamp >= sqlc.arg(from_time)::timestamptz
  AND timestamp <= sqlc.arg(to_time)::timestamptz
GROUP BY group_key, bucket
ORDER BY group_key ASC, bucket ASC;
