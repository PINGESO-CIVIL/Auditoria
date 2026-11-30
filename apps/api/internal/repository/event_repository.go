package repository

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"auditoria/models"
)

const dbTimeout = 5 * time.Second

var (
	ErrEventNotFound    = errors.New("evento no encontrado")
	ErrInvalidCursor    = errors.New("cursor de paginación inválido")
	ErrDatabaseNotReady = errors.New("base de datos no inicializada")
)

type EventRepository interface {
	InsertEvent(ctx context.Context, event models.Event) error
	InsertEventsBatch(ctx context.Context, events []models.Event) error
	GetEventByID(ctx context.Context, eventID string) (*models.Event, error)
	ListEvents(ctx context.Context, filter models.EventFilter) ([]models.Event, *string, error)
	GetDashboardSummary(ctx context.Context, from, to *time.Time) (models.DashboardSummaryResponse, error)
	GetDashboardTimeline(ctx context.Context, from, to time.Time, interval, groupBy string) (models.DashboardTimelineResponse, error)
}

type PostgresEventRepository struct {
	dbProvider func() *sql.DB
}

func NewPostgresEventRepository(dbProvider func() *sql.DB) *PostgresEventRepository {
	return &PostgresEventRepository{dbProvider: dbProvider}
}

func (r *PostgresEventRepository) db() (*sql.DB, error) {
	if r.dbProvider == nil {
		return nil, ErrDatabaseNotReady
	}
	db := r.dbProvider()
	if db == nil {
		return nil, ErrDatabaseNotReady
	}
	return db, nil
}

func EncodeCursor(ts time.Time, eventID string) string {
	raw := ts.UTC().Format(time.RFC3339Nano) + "|" + eventID
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func DecodeCursor(cursor string) (time.Time, string, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, "", ErrInvalidCursor
	}
	parts := strings.SplitN(string(decoded), "|", 2)
	if len(parts) != 2 || parts[1] == "" {
		return time.Time{}, "", ErrInvalidCursor
	}
	ts, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, "", ErrInvalidCursor
	}
	return ts.UTC(), parts[1], nil
}

func marshalMetadata(meta map[string]any) ([]byte, error) {
	if len(meta) == 0 {
		return []byte("{}"), nil
	}
	return json.Marshal(meta)
}

func unmarshalMetadata(raw []byte) (map[string]any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if len(m) == 0 {
		return nil, nil
	}
	return m, nil
}

func nullableString(val string) sql.NullString {
	if val == "" {
		return sql.NullString{Valid: false}
	}
	return sql.NullString{String: val, Valid: true}
}

func (r *PostgresEventRepository) InsertEvent(ctx context.Context, event models.Event) error {
	db, err := r.db()
	if err != nil {
		return err
	}
	metaBytes, err := marshalMetadata(event.Metadata)
	if err != nil {
		return err
	}

	qCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	const query = `
		INSERT INTO audit_events (
			event_id, timestamp, level, service, event_type, message,
			request_id, trace_id, source, metadata, received_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`

	_, err = db.ExecContext(
		qCtx,
		query,
		event.EventID,
		event.Timestamp.UTC(),
		event.Level,
		event.Service,
		event.EventType,
		event.Message,
		nullableString(event.RequestID),
		nullableString(event.TraceID),
		nullableString(event.Source),
		metaBytes,
		event.ReceivedAt.UTC(),
	)
	return err
}

func (r *PostgresEventRepository) InsertEventsBatch(ctx context.Context, events []models.Event) error {
	db, err := r.db()
	if err != nil {
		return err
	}

	qCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	tx, err := db.BeginTx(qCtx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	const query = `
		INSERT INTO audit_events (
			event_id, timestamp, level, service, event_type, message,
			request_id, trace_id, source, metadata, received_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`

	stmt, err := tx.PrepareContext(qCtx, query)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, event := range events {
		metaBytes, err := marshalMetadata(event.Metadata)
		if err != nil {
			return err
		}
		if _, err := stmt.ExecContext(
			qCtx,
			event.EventID,
			event.Timestamp.UTC(),
			event.Level,
			event.Service,
			event.EventType,
			event.Message,
			nullableString(event.RequestID),
			nullableString(event.TraceID),
			nullableString(event.Source),
			metaBytes,
			event.ReceivedAt.UTC(),
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func scanEventRow(scanner interface{ Scan(dest ...any) error }) (models.Event, error) {
	var e models.Event
	var reqID, traceID, source sql.NullString
	var metaRaw []byte

	err := scanner.Scan(
		&e.EventID,
		&e.Timestamp,
		&e.Level,
		&e.Service,
		&e.EventType,
		&e.Message,
		&reqID,
		&traceID,
		&source,
		&metaRaw,
		&e.ReceivedAt,
	)
	if err != nil {
		return e, err
	}

	e.Timestamp = e.Timestamp.UTC()
	e.ReceivedAt = e.ReceivedAt.UTC()
	if reqID.Valid {
		e.RequestID = reqID.String
	}
	if traceID.Valid {
		e.TraceID = traceID.String
	}
	if source.Valid {
		e.Source = source.String
	}
	meta, err := unmarshalMetadata(metaRaw)
	if err != nil {
		return e, err
	}
	e.Metadata = meta
	return e, nil
}

func (r *PostgresEventRepository) GetEventByID(ctx context.Context, eventID string) (*models.Event, error) {
	db, err := r.db()
	if err != nil {
		return nil, err
	}

	qCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	const query = `
		SELECT event_id, timestamp, level, service, event_type, message,
		       request_id, trace_id, source, metadata, received_at
		FROM audit_events
		WHERE event_id = $1`

	event, err := scanEventRow(db.QueryRowContext(qCtx, query, eventID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrEventNotFound
	}
	if err != nil {
		return nil, err
	}
	return &event, nil
}

func buildWhereClauses(filter models.EventFilter) ([]string, []any, error) {
	var clauses []string
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if filter.From != nil {
		clauses = append(clauses, "timestamp >= "+addArg(filter.From.UTC()))
	}
	if filter.To != nil {
		clauses = append(clauses, "timestamp <= "+addArg(filter.To.UTC()))
	}
	if filter.Level != "" {
		clauses = append(clauses, "level = "+addArg(filter.Level))
	}
	if filter.Service != "" {
		clauses = append(clauses, "service = "+addArg(filter.Service))
	}
	if filter.EventType != "" {
		clauses = append(clauses, "event_type = "+addArg(filter.EventType))
	}
	if filter.RequestID != "" {
		clauses = append(clauses, "request_id = "+addArg(filter.RequestID))
	}
	if filter.Cursor != "" {
		ts, id, err := DecodeCursor(filter.Cursor)
		if err != nil {
			return nil, nil, err
		}
		pTs := addArg(ts)
		pID := addArg(id)
		clauses = append(clauses, fmt.Sprintf("(timestamp, event_id) < (%s, %s)", pTs, pID))
	}

	return clauses, args, nil
}

func (r *PostgresEventRepository) ListEvents(ctx context.Context, filter models.EventFilter) ([]models.Event, *string, error) {
	db, err := r.db()
	if err != nil {
		return nil, nil, err
	}

	clauses, args, err := buildWhereClauses(filter)
	if err != nil {
		return nil, nil, err
	}

	var queryBuilder strings.Builder
	queryBuilder.WriteString(`
		SELECT event_id, timestamp, level, service, event_type, message,
		       request_id, trace_id, source, metadata, received_at
		FROM audit_events`)
	if len(clauses) > 0 {
		queryBuilder.WriteString(" WHERE ")
		queryBuilder.WriteString(strings.Join(clauses, " AND "))
	}
	args = append(args, filter.Limit+1)
	queryBuilder.WriteString(fmt.Sprintf(" ORDER BY timestamp DESC, event_id DESC LIMIT $%d", len(args)))

	qCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	rows, err := db.QueryContext(qCtx, queryBuilder.String(), args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	events := make([]models.Event, 0, filter.Limit)
	for rows.Next() {
		ev, err := scanEventRow(rows)
		if err != nil {
			return nil, nil, err
		}
		events = append(events, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	var nextCursor *string
	if len(events) > filter.Limit {
		events = events[:filter.Limit]
		last := events[len(events)-1]
		c := EncodeCursor(last.Timestamp, last.EventID)
		nextCursor = &c
	}

	return events, nextCursor, nil
}

func (r *PostgresEventRepository) GetDashboardSummary(ctx context.Context, from, to *time.Time) (models.DashboardSummaryResponse, error) {
	summary := models.DashboardSummaryResponse{
		GeneratedAt: time.Now().UTC(),
		Period:      models.DashboardPeriod{From: from, To: to},
		ByLevel:     []models.CountByKey{},
		ByService:   []models.CountByKey{},
	}

	db, err := r.db()
	if err != nil {
		return summary, err
	}

	clauses, args, err := buildWhereClauses(models.EventFilter{From: from, To: to})
	if err != nil {
		return summary, err
	}
	whereSQL := ""
	if len(clauses) > 0 {
		whereSQL = " WHERE " + strings.Join(clauses, " AND ")
	}

	qCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	if err := db.QueryRowContext(qCtx, "SELECT COUNT(*) FROM audit_events"+whereSQL, args...).Scan(&summary.TotalEvents); err != nil {
		return summary, err
	}

	byLevel, err := queryGroupedCounts(qCtx, db, "SELECT level, COUNT(*) FROM audit_events"+whereSQL+" GROUP BY level ORDER BY COUNT(*) DESC, level ASC", args)
	if err != nil {
		return summary, err
	}
	summary.ByLevel = byLevel

	byService, err := queryGroupedCounts(qCtx, db, "SELECT service, COUNT(*) FROM audit_events"+whereSQL+" GROUP BY service ORDER BY COUNT(*) DESC, service ASC", args)
	if err != nil {
		return summary, err
	}
	summary.ByService = byService

	return summary, nil
}

func queryGroupedCounts(ctx context.Context, db *sql.DB, query string, args []any) ([]models.CountByKey, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []models.CountByKey{}
	for rows.Next() {
		var item models.CountByKey
		if err := rows.Scan(&item.Key, &item.Count); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// IntervalToSQL convierte el enum del contrato OpenAPI en un literal seguro de intervalo PostgreSQL.
func IntervalToSQL(interval string) (string, bool) {
	switch interval {
	case models.IntervalMinute:
		return "1 minute", true
	case models.IntervalFiveMinutes:
		return "5 minutes", true
	case models.IntervalFifteenMinutes:
		return "15 minutes", true
	case models.IntervalHour:
		return "1 hour", true
	case models.IntervalDay:
		return "1 day", true
	default:
		return "", false
	}
}

func (r *PostgresEventRepository) GetDashboardTimeline(ctx context.Context, from, to time.Time, interval, groupBy string) (models.DashboardTimelineResponse, error) {
	fromUTC := from.UTC()
	toUTC := to.UTC()
	resp := models.DashboardTimelineResponse{
		Period:   models.DashboardPeriod{From: &fromUTC, To: &toUTC},
		Interval: interval,
		GroupBy:  groupBy,
		Series:   []models.TimeSeries{},
	}

	db, err := r.db()
	if err != nil {
		return resp, err
	}

	pgInterval, ok := IntervalToSQL(interval)
	if !ok {
		return resp, fmt.Errorf("intervalo inválido: %s", interval)
	}

	var query string
	switch groupBy {
	case models.GroupByLevel:
		query = `
			SELECT level AS grp,
			       date_bin($1::interval, timestamp, TIMESTAMPTZ '1970-01-01T00:00:00Z') AS bucket,
			       COUNT(*) AS cnt
			FROM audit_events
			WHERE timestamp >= $2 AND timestamp <= $3
			GROUP BY grp, bucket
			ORDER BY grp ASC, bucket ASC`
	case models.GroupByService:
		query = `
			SELECT service AS grp,
			       date_bin($1::interval, timestamp, TIMESTAMPTZ '1970-01-01T00:00:00Z') AS bucket,
			       COUNT(*) AS cnt
			FROM audit_events
			WHERE timestamp >= $2 AND timestamp <= $3
			GROUP BY grp, bucket
			ORDER BY grp ASC, bucket ASC`
	default:
		query = `
			SELECT 'all' AS grp,
			       date_bin($1::interval, timestamp, TIMESTAMPTZ '1970-01-01T00:00:00Z') AS bucket,
			       COUNT(*) AS cnt
			FROM audit_events
			WHERE timestamp >= $2 AND timestamp <= $3
			GROUP BY bucket
			ORDER BY bucket ASC`
	}

	qCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	rows, err := db.QueryContext(qCtx, query, pgInterval, fromUTC, toUTC)
	if err != nil {
		return resp, err
	}
	defer rows.Close()

	grouped := make(map[string][]models.TimelinePoint)
	for rows.Next() {
		var grp string
		var bucket time.Time
		var cnt int
		if err := rows.Scan(&grp, &bucket, &cnt); err != nil {
			return resp, err
		}
		grouped[grp] = append(grouped[grp], models.TimelinePoint{
			Timestamp: bucket.UTC(),
			Count:     cnt,
		})
	}
	if err := rows.Err(); err != nil {
		return resp, err
	}

	keys := make([]string, 0, len(grouped))
	for k := range grouped {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		resp.Series = append(resp.Series, models.TimeSeries{
			Group:  k,
			Points: grouped[k],
		})
	}
	return resp, nil
}
