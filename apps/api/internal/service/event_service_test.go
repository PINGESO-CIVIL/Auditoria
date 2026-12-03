package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"auditoria/internal/repository"
	"auditoria/models"
)

type stubEventRepo struct {
	inserted        []models.Event
	insertErr       error
	getEvent        *models.Event
	getErr          error
	listEvents      []models.Event
	listCursor      *string
	listErr         error
	summaryResp     models.DashboardSummaryResponse
	summaryErr      error
	timelineResp    models.DashboardTimelineResponse
	timelineErr     error
	capturedFilter  models.EventFilter
	capturedIntvl   string
	capturedGroupBy string
}

func (s *stubEventRepo) InsertEvent(_ context.Context, event models.Event) error {
	if s.insertErr != nil {
		return s.insertErr
	}
	s.inserted = append(s.inserted, event)
	return nil
}

func (s *stubEventRepo) InsertEventsBatch(_ context.Context, events []models.Event) error {
	if s.insertErr != nil {
		return s.insertErr
	}
	s.inserted = append(s.inserted, events...)
	return nil
}

func (s *stubEventRepo) GetEventByID(_ context.Context, _ string) (*models.Event, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	return s.getEvent, nil
}

func (s *stubEventRepo) ListEvents(_ context.Context, filter models.EventFilter) ([]models.Event, *string, error) {
	s.capturedFilter = filter
	if s.listErr != nil {
		return nil, nil, s.listErr
	}
	return s.listEvents, s.listCursor, nil
}

func (s *stubEventRepo) GetDashboardSummary(_ context.Context, from, to *time.Time) (models.DashboardSummaryResponse, error) {
	if s.summaryErr != nil {
		return models.DashboardSummaryResponse{}, s.summaryErr
	}
	resp := s.summaryResp
	resp.Period = models.DashboardPeriod{From: from, To: to}
	return resp, nil
}

func (s *stubEventRepo) GetDashboardTimeline(_ context.Context, from, to time.Time, interval, groupBy string) (models.DashboardTimelineResponse, error) {
	s.capturedIntvl = interval
	s.capturedGroupBy = groupBy
	if s.timelineErr != nil {
		return models.DashboardTimelineResponse{}, s.timelineErr
	}
	resp := s.timelineResp
	resp.Interval = interval
	resp.GroupBy = groupBy
	resp.Period = models.DashboardPeriod{From: &from, To: &to}
	return resp, nil
}

func validEventReq() models.EventRequest {
	return models.EventRequest{
		Timestamp: time.Date(2026, 10, 30, 14, 30, 0, 0, time.UTC),
		Level:     models.LevelInfo,
		Service:   " servicio-autenticacion ",
		EventType: "user_login",
		Message:   "Inicio de sesión exitoso",
		RequestID: "req_123",
		TraceID:   "trace_456",
		Source:    "auth-controller",
		Metadata:  map[string]any{"user_id": "user-1"},
	}
}

func TestIngestEvent_Success(t *testing.T) {
	repo := &stubEventRepo{}
	svc := NewEventService(repo)
	fixedNow := time.Date(2026, 10, 30, 14, 30, 2, 0, time.UTC)
	svc.now = func() time.Time { return fixedNow }

	resp, err := svc.IngestEvent(context.Background(), validEventReq())
	if err != nil {
		t.Fatalf("no esperaba error, obtuve %v", err)
	}
	if !models.IsUUID(resp.EventID) {
		t.Errorf("esperaba UUID para el evento, obtuve %q", resp.EventID)
	}
	if resp.Status != "accepted" {
		t.Errorf("esperaba status accepted, obtuve %q", resp.Status)
	}
	if !resp.ReceivedAt.Equal(fixedNow) {
		t.Errorf("esperaba received_at %v, obtuve %v", fixedNow, resp.ReceivedAt)
	}
	if len(repo.inserted) != 1 || repo.inserted[0].Service != "servicio-autenticacion" {
		t.Fatalf("el evento no fue normalizado o guardado correctamente: %+v", repo.inserted)
	}
}

func TestLegacyEventServicePreservesInputCompatibility(t *testing.T) {
	storedEvent := &models.Event{EventID: "evt_0123456789abcdef01234567"}
	repo := &stubEventRepo{getEvent: storedEvent}
	legacy := NewLegacyEventService(repo)
	current := NewEventService(repo)
	ctx := context.Background()

	request := validEventReq()
	request.Message = strings.Repeat("a", 2049)
	if _, err := current.IngestEvent(ctx, request); err == nil {
		t.Fatal("la ruta nueva debe rechazar un mensaje de más de 2048 caracteres")
	}
	if _, err := legacy.IngestEvent(ctx, request); err != nil {
		t.Fatalf("la ruta anterior debe aceptar el mensaje: %v", err)
	}
	if _, err := current.GetEventByID(ctx, storedEvent.EventID); err == nil {
		t.Fatal("la ruta nueva debe exigir un UUID")
	}
	if event, err := legacy.GetEventByID(ctx, storedEvent.EventID); err != nil || event != storedEvent {
		t.Fatalf("la ruta anterior debe admitir el identificador existente: %v, %v", event, err)
	}
}

func TestIngestEvent_ValidationErrors(t *testing.T) {
	svc := NewEventService(&stubEventRepo{})

	cases := []struct {
		name   string
		mutate func(*models.EventRequest)
	}{
		{"missing timestamp", func(r *models.EventRequest) { r.Timestamp = time.Time{} }},
		{"invalid level", func(r *models.EventRequest) { r.Level = "critical" }},
		{"empty service", func(r *models.EventRequest) { r.Service = "   " }},
		{"empty event_type", func(r *models.EventRequest) { r.EventType = "" }},
		{"empty message", func(r *models.EventRequest) { r.Message = "" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := validEventReq()
			tc.mutate(&req)
			_, err := svc.IngestEvent(context.Background(), req)
			var valErr *ValidationError
			if !errors.As(err, &valErr) {
				t.Fatalf("esperaba ValidationError para %s, obtuve %v", tc.name, err)
			}
		})
	}
}

func TestIngestEventsBatch(t *testing.T) {
	repo := &stubEventRepo{}
	svc := NewEventService(repo)

	t.Run("empty batch", func(t *testing.T) {
		_, err := svc.IngestEventsBatch(context.Background(), models.EventBatchRequest{})
		var valErr *ValidationError
		if !errors.As(err, &valErr) {
			t.Fatalf("esperaba ValidationError, obtuve %v", err)
		}
	})

	t.Run("batch too large", func(t *testing.T) {
		big := make([]models.EventRequest, MaxBatchSize+1)
		for i := range big {
			big[i] = validEventReq()
		}
		_, err := svc.IngestEventsBatch(context.Background(), models.EventBatchRequest{Events: big})
		var valErr *ValidationError
		if !errors.As(err, &valErr) {
			t.Fatalf("esperaba ValidationError por límite, obtuve %v", err)
		}
	})

	t.Run("invalid item in batch", func(t *testing.T) {
		bad := validEventReq()
		bad.Message = ""
		_, err := svc.IngestEventsBatch(context.Background(), models.EventBatchRequest{
			Events: []models.EventRequest{validEventReq(), bad},
		})
		var valErr *ValidationError
		if !errors.As(err, &valErr) || !strings.Contains(valErr.Message, "evento[1]") {
			t.Fatalf("esperaba ValidationError con índice evento[1], obtuve %v", err)
		}
	})

	t.Run("success", func(t *testing.T) {
		resp, err := svc.IngestEventsBatch(context.Background(), models.EventBatchRequest{
			Events: []models.EventRequest{validEventReq(), validEventReq()},
		})
		if err != nil {
			t.Fatalf("no esperaba error, obtuve %v", err)
		}
		if !models.IsUUID(resp.BatchID) || resp.AcceptedCount != 2 || resp.Status != "accepted" {
			t.Errorf("respuesta batch inesperada: %+v", resp)
		}
	})
}

func TestGetEventByID(t *testing.T) {
	ev := &models.Event{EventID: "550e8400-e29b-41d4-a716-446655440010"}
	svc := NewEventService(&stubEventRepo{getEvent: ev})

	if _, err := svc.GetEventByID(context.Background(), "no-es-un-uuid"); err == nil {
		t.Fatal("esperaba error por UUID inválido")
	}

	got, err := svc.GetEventByID(context.Background(), "550e8400-e29b-41d4-a716-446655440010")
	if err != nil || got.EventID != "550e8400-e29b-41d4-a716-446655440010" {
		t.Fatalf("esperaba evento UUID, obtuve %+v, err=%v", got, err)
	}
}

func TestListEvents(t *testing.T) {
	t0 := time.Date(2026, 10, 30, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)

	repo := &stubEventRepo{}
	svc := NewEventService(repo)

	if _, err := svc.ListEvents(context.Background(), models.EventFilter{From: &t1, To: &t0}); err == nil {
		t.Error("esperaba error cuando from > to")
	}
	if _, err := svc.ListEvents(context.Background(), models.EventFilter{Level: "BAD"}); err == nil {
		t.Error("esperaba error por level inválido")
	}
	if _, err := svc.ListEvents(context.Background(), models.EventFilter{Limit: 501}); err == nil {
		t.Error("esperaba error por limit > 500")
	}
	if _, err := svc.ListEvents(context.Background(), models.EventFilter{Service: strings.Repeat("x", models.MaxServiceLength+1)}); err == nil {
		t.Error("esperaba error por service demasiado largo")
	}
	if _, err := svc.ListEvents(context.Background(), models.EventFilter{EventType: strings.Repeat("x", models.MaxEventTypeLength+1)}); err == nil {
		t.Error("esperaba error por event_type demasiado largo")
	}
	if _, err := svc.ListEvents(context.Background(), models.EventFilter{RequestID: strings.Repeat("x", models.MaxRequestIDLength+1)}); err == nil {
		t.Error("esperaba error por request_id demasiado largo")
	}
	if _, err := svc.ListEvents(context.Background(), models.EventFilter{Cursor: strings.Repeat("a", models.MaxCursorLength+1)}); err == nil {
		t.Error("esperaba error por cursor demasiado largo")
	}
	if _, err := svc.ListEvents(context.Background(), models.EventFilter{Cursor: "not-base64!"}); err == nil {
		t.Error("esperaba error por cursor inválido")
	}

	validCursor := repository.EncodeCursor(t0, "550e8400-e29b-41d4-a716-446655440010")
	resp, err := svc.ListEvents(context.Background(), models.EventFilter{Cursor: validCursor})
	if err != nil {
		t.Fatalf("no esperaba error, obtuve %v", err)
	}
	if resp.Pagination.Limit != DefaultListLimit {
		t.Errorf("esperaba limit por defecto %d, obtuve %d", DefaultListLimit, resp.Pagination.Limit)
	}
	if resp.Data == nil {
		t.Error("esperaba slice vacío en lugar de nil para Data")
	}
}

func TestGetDashboardSummaryAndTimeline(t *testing.T) {
	t0 := time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC)
	t1 := time.Date(2026, 10, 30, 23, 59, 59, 0, time.UTC)
	repo := &stubEventRepo{}
	svc := NewEventService(repo)

	if _, err := svc.GetDashboardSummary(context.Background(), &t1, &t0); err == nil {
		t.Error("esperaba error en summary cuando from > to")
	}
	if _, err := svc.GetDashboardSummary(context.Background(), &t0, &t1); err != nil {
		t.Errorf("no esperaba error en summary válido: %v", err)
	}

	if _, err := svc.GetDashboardTimeline(context.Background(), nil, &t1, "", ""); err == nil {
		t.Error("esperaba error cuando falta from")
	}
	if _, err := svc.GetDashboardTimeline(context.Background(), &t1, &t0, "", ""); err == nil {
		t.Error("esperaba error cuando from > to")
	}
	if _, err := svc.GetDashboardTimeline(context.Background(), &t0, &t1, "week", ""); err == nil {
		t.Error("esperaba error por interval inválido")
	}
	if _, err := svc.GetDashboardTimeline(context.Background(), &t0, &t1, "hour", "user"); err == nil {
		t.Error("esperaba error por group_by inválido")
	}

	resp, err := svc.GetDashboardTimeline(context.Background(), &t0, &t1, "", "")
	if err != nil {
		t.Fatalf("no esperaba error en timeline por defecto: %v", err)
	}
	if resp.Interval != models.IntervalHour || resp.GroupBy != models.GroupByNone {
		t.Errorf("defaults incorrectos en timeline: interval=%s group_by=%s", resp.Interval, resp.GroupBy)
	}
}
