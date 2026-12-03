package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"auditoria/config"
	"auditoria/models"
)

func TestEncodeDecodeCursor(t *testing.T) {
	ts := time.Date(2026, 10, 30, 14, 30, 12, 123456000, time.UTC)
	cursor := EncodeCursor(ts, "550e8400-e29b-41d4-a716-446655440010")

	gotTS, gotID, err := DecodeCursor(cursor)
	if err != nil {
		t.Fatalf("no esperaba error decodificando cursor: %v", err)
	}
	if !gotTS.Equal(ts) || gotID != "550e8400-e29b-41d4-a716-446655440010" {
		t.Errorf("cursor decodificado incorrecto: ts=%v id=%s", gotTS, gotID)
	}

	for _, bad := range []string{"", "!!!", "bm9fcGlwZQ", "bm90LWEtdGltZXN0YW1wfGV2dF8x"} {
		if _, _, err := DecodeCursor(bad); !errors.Is(err, ErrInvalidCursor) {
			t.Errorf("esperaba ErrInvalidCursor para %q, obtuve %v", bad, err)
		}
	}
}

func TestIntervalToSQL(t *testing.T) {
	cases := map[string]string{
		models.IntervalMinute:         "1 minute",
		models.IntervalFiveMinutes:    "5 minutes",
		models.IntervalFifteenMinutes: "15 minutes",
		models.IntervalHour:           "1 hour",
		models.IntervalDay:            "1 day",
	}
	for in, want := range cases {
		got, ok := IntervalToSQL(in)
		if !ok || got != want {
			t.Errorf("IntervalToSQL(%q) = (%q, %v), esperaba (%q, true)", in, got, ok, want)
		}
	}
	if _, ok := IntervalToSQL("year"); ok {
		t.Error("esperaba false para intervalo inválido")
	}
}

func TestPostgresEventRepository_NilDB(t *testing.T) {
	repo := NewPostgresEventRepository(func() *sql.DB { return nil })
	if err := repo.InsertEvent(context.Background(), models.Event{}); !errors.Is(err, ErrDatabaseNotReady) {
		t.Errorf("esperaba ErrDatabaseNotReady, obtuve %v", err)
	}
}

func getIntegrationDB(t *testing.T) *sql.DB {
	t.Helper()
	if config.DB == nil {
		config.ConnectDB()
	}
	if config.DB == nil {
		t.Skip("PostgreSQL no disponible en entorno local")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()
	if err := config.DB.PingContext(ctx); err != nil {
		t.Skipf("PostgreSQL no disponible en entorno local: %v", err)
	}
	if err := config.InitAuditSchema(config.DB); err != nil {
		t.Fatalf("error inicializando esquema de auditoría: %v", err)
	}
	return config.DB
}

func TestPostgresEventRepository_Integration(t *testing.T) {
	db := getIntegrationDB(t)
	repo := NewPostgresEventRepository(func() *sql.DB { return db })

	baseTS := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	ev1 := models.Event{
		EventID:    "550e8400-e29b-41d4-a716-446655440012",
		Timestamp:  baseTS,
		Level:      models.LevelInfo,
		Service:    "svc-test-int",
		EventType:  "login",
		Message:    "evento 1",
		RequestID:  "req_test_1",
		Metadata:   map[string]any{"ok": true},
		ReceivedAt: baseTS.Add(time.Second),
	}
	ev2 := models.Event{
		EventID:    "550e8400-e29b-41d4-a716-446655440013",
		Timestamp:  baseTS.Add(10 * time.Minute),
		Level:      models.LevelError,
		Service:    "svc-test-int",
		EventType:  "login_fail",
		Message:    "evento 2",
		ReceivedAt: baseTS.Add(10*time.Minute + time.Second),
	}

	t.Cleanup(func() {
		_, _ = db.Exec("DELETE FROM audit_events WHERE event_id IN ($1, $2)", ev1.EventID, ev2.EventID)
	})

	if err := repo.InsertEvent(context.Background(), ev1); err != nil {
		t.Fatalf("error en InsertEvent: %v", err)
	}
	if err := repo.InsertEventsBatch(context.Background(), []models.Event{ev2}); err != nil {
		t.Fatalf("error en InsertEventsBatch: %v", err)
	}

	got, err := repo.GetEventByID(context.Background(), ev1.EventID)
	if err != nil {
		t.Fatalf("error en GetEventByID: %v", err)
	}
	if got.Service != ev1.Service {
		t.Errorf("servicio inesperado: %s", got.Service)
	}

	list, nextCursor, err := repo.ListEvents(context.Background(), models.EventFilter{
		Service: "svc-test-int",
		Limit:   1,
	})
	if err != nil {
		t.Fatalf("error en ListEvents: %v", err)
	}
	if len(list) != 1 || list[0].EventID != ev2.EventID || nextCursor == nil {
		t.Fatalf("paginación inicial inesperada: len=%d cursor=%v", len(list), nextCursor)
	}

	page2, next2, err := repo.ListEvents(context.Background(), models.EventFilter{
		Service: "svc-test-int",
		Limit:   1,
		Cursor:  *nextCursor,
	})
	if err != nil {
		t.Fatalf("error en ListEvents página 2: %v", err)
	}
	if len(page2) != 1 || page2[0].EventID != ev1.EventID || next2 != nil {
		t.Fatalf("página 2 inesperada: %+v next2=%v", page2, next2)
	}

	from := baseTS.Add(-time.Minute)
	to := baseTS.Add(time.Hour)
	summary, err := repo.GetDashboardSummary(context.Background(), &from, &to)
	if err != nil {
		t.Fatalf("error en GetDashboardSummary: %v", err)
	}
	if summary.TotalEvents < 2 {
		t.Errorf("esperaba al menos 2 eventos en summary, obtuve %d", summary.TotalEvents)
	}

	timeline, err := repo.GetDashboardTimeline(context.Background(), from, to, models.IntervalHour, models.GroupByLevel)
	if err != nil {
		t.Fatalf("error en GetDashboardTimeline: %v", err)
	}
	if len(timeline.Series) == 0 {
		t.Error("esperaba al menos una serie en timeline")
	}
}
