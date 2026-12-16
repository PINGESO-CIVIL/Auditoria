package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"auditoria/internal/auth"
	"auditoria/models"

	_ "github.com/jackc/pgx/v5/stdlib"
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
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL no configurada")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("PostgreSQL de pruebas no disponible: %v", err)
	}
	return db
}

func TestPostgresEventRepository_Integration(t *testing.T) {
	db := getIntegrationDB(t)
	repo := NewPostgresEventRepository(func() *sql.DB { return db })

	baseTS := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	ev1 := models.Event{
		EventID:    "evt_sqlc_legacy",
		Timestamp:  baseTS,
		Level:      models.LevelInfo,
		Service:    "svc-test-int",
		EventType:  "login",
		Message:    "evento 1",
		RequestID:  "req_test_1",
		Metadata:   map[string]any{"ok": true, "actor_subject": "suplantado"},
		ReceivedAt: baseTS.Add(time.Second),
	}
	ev2 := models.Event{
		EventID:    "550e8400-e29b-41d4-a716-446655440013",
		Timestamp:  baseTS,
		Level:      models.LevelError,
		Service:    "svc-test-int",
		EventType:  "login_fail",
		Message:    "evento 2",
		Metadata:   map[string]any{"actor_subject": "suplantado"},
		ReceivedAt: baseTS.Add(10*time.Minute + time.Second),
	}

	const subject = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	ctx := auth.WithActorSubject(context.Background(), subject)
	if err := repo.InsertEvent(ctx, ev1); err != nil {
		t.Fatalf("error en InsertEvent: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec("DELETE FROM audit_events WHERE event_id = $1", ev1.EventID)
	})
	if err := repo.InsertEventsBatch(ctx, []models.Event{ev2}); err != nil {
		t.Fatalf("error en InsertEventsBatch: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec("DELETE FROM audit_events WHERE event_id = $1", ev2.EventID)
	})

	for _, id := range []string{ev1.EventID, ev2.EventID} {
		var actor sql.NullString
		err := db.QueryRowContext(ctx, "SELECT actor_subject FROM audit_events WHERE event_id = $1", id).Scan(&actor)
		if err != nil || !actor.Valid || actor.String != subject {
			t.Fatalf("actor inesperado para %s: %v, error: %v", id, actor, err)
		}
	}

	got, err := repo.GetEventByID(context.Background(), ev1.EventID)
	if err != nil {
		t.Fatalf("error en GetEventByID: %v", err)
	}
	if got.Service != ev1.Service || got.RequestID != ev1.RequestID || got.Metadata["ok"] != true || got.ActorSubject != subject {
		t.Errorf("evento persistido inesperado: %+v", got)
	}

	rejected := ev1
	rejected.EventID = "evt_sqlc_rollback"
	if err := repo.InsertEventsBatch(context.Background(), []models.Event{rejected, ev2}); err == nil {
		t.Fatal("se esperaba un rechazo por el ID duplicado de la segunda fila")
	}
	if _, err := repo.GetEventByID(context.Background(), rejected.EventID); !errors.Is(err, ErrEventNotFound) {
		t.Fatalf("la primera fila del lote rechazado debe revertirse: %v", err)
	}

	list, nextCursor, err := repo.ListEvents(context.Background(), models.EventFilter{
		Service: "svc-test-int",
		Limit:   1,
	})
	if err != nil {
		t.Fatalf("error en ListEvents: %v", err)
	}
	if len(list) != 1 || list[0].EventID != ev1.EventID || nextCursor == nil {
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
	if len(page2) != 1 || page2[0].EventID != ev2.EventID || next2 != nil {
		t.Fatalf("página 2 inesperada: %+v next2=%v", page2, next2)
	}

	filtered, _, err := repo.ListEvents(context.Background(), models.EventFilter{
		From: &baseTS, To: &baseTS, Level: ev1.Level, Service: ev1.Service,
		EventType: ev1.EventType, RequestID: ev1.RequestID, Limit: 1,
	})
	if err != nil || len(filtered) != 1 || filtered[0].EventID != ev1.EventID {
		t.Fatalf("filtros combinados inesperados: %+v, error: %v", filtered, err)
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

	for groupBy, expectedGroup := range map[string]string{
		models.GroupByLevel:   models.LevelError,
		models.GroupByService: ev1.Service,
		models.GroupByNone:    "all",
	} {
		timeline, err := repo.GetDashboardTimeline(context.Background(), baseTS, baseTS, models.IntervalHour, groupBy)
		if err != nil || len(timeline.Series) == 0 || timeline.Series[0].Group != expectedGroup {
			t.Fatalf("timeline inesperado para %s: %+v, error: %v", groupBy, timeline, err)
		}
	}
}
