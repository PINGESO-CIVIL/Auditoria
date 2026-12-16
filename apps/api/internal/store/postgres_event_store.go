package store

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

	"auditoria/internal/auth"
	"auditoria/internal/repository"
	"auditoria/models"
)

const dbTimeout = 5 * time.Second

var (
	ErrEventNotFound    = errors.New("evento no encontrado")
	ErrInvalidCursor    = errors.New("cursor de paginación inválido")
	ErrDatabaseNotReady = errors.New("base de datos no inicializada")
)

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

func nullableTime(val *time.Time) sql.NullTime {
	if val == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: val.UTC(), Valid: true}
}

func insertEvent(ctx context.Context, queries *repository.Queries, event models.Event) error {
	metadata, err := marshalMetadata(event.Metadata)
	if err != nil {
		return err
	}
	return queries.InsertEvent(ctx, repository.InsertEventParams{
		EventID:      event.EventID,
		Timestamp:    event.Timestamp.UTC(),
		Level:        event.Level,
		Service:      event.Service,
		EventType:    event.EventType,
		Message:      event.Message,
		RequestID:    nullableString(event.RequestID),
		TraceID:      nullableString(event.TraceID),
		Source:       nullableString(event.Source),
		Metadata:     metadata,
		ReceivedAt:   event.ReceivedAt.UTC(),
		ActorSubject: nullableString(auth.ActorSubject(ctx)),
	})
}

func (r *PostgresEventRepository) InsertEvent(ctx context.Context, event models.Event) error {
	db, err := r.db()
	if err != nil {
		return err
	}

	qCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	return insertEvent(qCtx, repository.New(db), event)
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
	defer func() { _ = tx.Rollback() }()

	queries := repository.New(tx)
	for _, event := range events {
		if err := insertEvent(qCtx, queries, event); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func eventFromRow(row repository.AuditEvent) (models.Event, error) {
	metadata, err := unmarshalMetadata(row.Metadata)
	if err != nil {
		return models.Event{}, err
	}
	return models.Event{
		EventID:      row.EventID,
		Timestamp:    row.Timestamp.UTC(),
		Level:        row.Level,
		Service:      row.Service,
		EventType:    row.EventType,
		Message:      row.Message,
		RequestID:    row.RequestID.String,
		TraceID:      row.TraceID.String,
		Source:       row.Source.String,
		ActorSubject: row.ActorSubject.String,
		Metadata:     metadata,
		ReceivedAt:   row.ReceivedAt.UTC(),
	}, nil
}

func (r *PostgresEventRepository) GetEventByID(ctx context.Context, eventID string) (*models.Event, error) {
	db, err := r.db()
	if err != nil {
		return nil, err
	}

	qCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	row, err := repository.New(db).GetEventByID(qCtx, eventID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrEventNotFound
	}
	if err != nil {
		return nil, err
	}
	event, err := eventFromRow(row)
	if err != nil {
		return nil, err
	}
	return &event, nil
}

func (r *PostgresEventRepository) ListEvents(ctx context.Context, filter models.EventFilter) ([]models.Event, *string, error) {
	db, err := r.db()
	if err != nil {
		return nil, nil, err
	}

	params := repository.ListEventsParams{
		FromTime:        nullableTime(filter.From),
		ToTime:          nullableTime(filter.To),
		FilterLevel:     nullableString(filter.Level),
		FilterService:   nullableString(filter.Service),
		FilterEventType: nullableString(filter.EventType),
		FilterRequestID: nullableString(filter.RequestID),
		FetchLimit:      int64(filter.Limit) + 1,
	}
	if filter.Cursor != "" {
		ts, id, err := DecodeCursor(filter.Cursor)
		if err != nil {
			return nil, nil, err
		}
		params.CursorTime = nullableTime(&ts)
		params.CursorID = nullableString(id)
	}

	qCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	rows, err := repository.New(db).ListEvents(qCtx, params)
	if err != nil {
		return nil, nil, err
	}
	events := make([]models.Event, 0, len(rows))
	for _, row := range rows {
		event, err := eventFromRow(row)
		if err != nil {
			return nil, nil, err
		}
		events = append(events, event)
	}

	var nextCursor *string
	if len(events) > filter.Limit {
		events = events[:filter.Limit]
		last := events[len(events)-1]
		cursor := EncodeCursor(last.Timestamp, last.EventID)
		nextCursor = &cursor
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

	qCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	queries := repository.New(db)
	fromTime, toTime := nullableTime(from), nullableTime(to)
	total, err := queries.CountEvents(qCtx, repository.CountEventsParams{FromTime: fromTime, ToTime: toTime})
	if err != nil {
		return summary, err
	}
	summary.TotalEvents = int(total)

	byLevel, err := queries.CountEventsByLevel(qCtx, repository.CountEventsByLevelParams{FromTime: fromTime, ToTime: toTime})
	if err != nil {
		return summary, err
	}
	for _, row := range byLevel {
		summary.ByLevel = append(summary.ByLevel, models.CountByKey{Key: row.Level, Count: int(row.Count)})
	}

	byService, err := queries.CountEventsByService(qCtx, repository.CountEventsByServiceParams{FromTime: fromTime, ToTime: toTime})
	if err != nil {
		return summary, err
	}
	for _, row := range byService {
		summary.ByService = append(summary.ByService, models.CountByKey{Key: row.Service, Count: int(row.Count)})
	}
	return summary, nil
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
	fromUTC, toUTC := from.UTC(), to.UTC()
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

	qCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	rows, err := repository.New(db).GetEventTimeline(qCtx, repository.GetEventTimelineParams{
		GroupBy:        groupBy,
		BucketInterval: pgInterval,
		FromTime:       fromUTC,
		ToTime:         toUTC,
	})
	if err != nil {
		return resp, err
	}

	for _, row := range rows {
		last := len(resp.Series) - 1
		if last < 0 || resp.Series[last].Group != row.GroupKey {
			resp.Series = append(resp.Series, models.TimeSeries{Group: row.GroupKey})
			last++
		}
		resp.Series[last].Points = append(resp.Series[last].Points, models.TimelinePoint{
			Timestamp: row.Bucket.UTC(),
			Count:     int(row.Count),
		})
	}
	sort.Slice(resp.Series, func(i, j int) bool { return resp.Series[i].Group < resp.Series[j].Group })
	return resp, nil
}
