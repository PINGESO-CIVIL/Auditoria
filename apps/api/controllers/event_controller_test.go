package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"auditoria/internal/repository"
	"auditoria/internal/service"
	"auditoria/models"
)

type mockRepo struct {
	events       []models.Event
	err          error
	notFound     bool
	summaryResp  models.DashboardSummaryResponse
	timelineResp models.DashboardTimelineResponse
}

func (m *mockRepo) InsertEvent(_ context.Context, event models.Event) error {
	if m.err != nil {
		return m.err
	}
	m.events = append(m.events, event)
	return nil
}

func (m *mockRepo) InsertEventsBatch(_ context.Context, events []models.Event) error {
	if m.err != nil {
		return m.err
	}
	m.events = append(m.events, events...)
	return nil
}

func (m *mockRepo) GetEventByID(_ context.Context, eventID string) (*models.Event, error) {
	if m.err != nil {
		return nil, m.err
	}
	if m.notFound {
		return nil, repository.ErrEventNotFound
	}
	for i := range m.events {
		if m.events[i].EventID == eventID {
			return &m.events[i], nil
		}
	}
	return nil, repository.ErrEventNotFound
}

func (m *mockRepo) ListEvents(_ context.Context, _ models.EventFilter) ([]models.Event, *string, error) {
	if m.err != nil {
		return nil, nil, m.err
	}
	return m.events, nil, nil
}

func (m *mockRepo) GetDashboardSummary(_ context.Context, from, to *time.Time) (models.DashboardSummaryResponse, error) {
	if m.err != nil {
		return models.DashboardSummaryResponse{}, m.err
	}
	resp := m.summaryResp
	resp.Period = models.DashboardPeriod{From: from, To: to}
	return resp, nil
}

func (m *mockRepo) GetDashboardTimeline(_ context.Context, from, to time.Time, interval, groupBy string) (models.DashboardTimelineResponse, error) {
	if m.err != nil {
		return models.DashboardTimelineResponse{}, m.err
	}
	resp := m.timelineResp
	resp.Period = models.DashboardPeriod{From: &from, To: &to}
	resp.Interval = interval
	resp.GroupBy = groupBy
	return resp, nil
}

func newTestEventController(repo *mockRepo) *EventController {
	return NewEventController(service.NewEventService(repo))
}

func TestAllowedOriginAndCORSMiddleware(t *testing.T) {
	t.Setenv("ALLOWED_ORIGIN", "")
	t.Setenv("FRONTEND_URL", "http://localhost:5181")
	if got := AllowedOrigin(); got != "http://localhost:5181" {
		t.Errorf("esperaba fallback a FRONTEND_URL, obtuve %q", got)
	}

	t.Setenv("ALLOWED_ORIGIN", "https://auditoria.example.com")
	if got := AllowedOrigin(); got != "https://auditoria.example.com" {
		t.Errorf("esperaba prioridad de ALLOWED_ORIGIN, obtuve %q", got)
	}

	h := CORSMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	req := httptest.NewRequest(http.MethodOptions, "/api/v1/eventos", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("esperaba 200 en OPTIONS preflight, obtuve %d", rec.Code)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "https://auditoria.example.com" {
		t.Errorf("cabecera CORS incorrecta: %q", rec.Header().Get("Access-Control-Allow-Origin"))
	}
}

func TestEventController_IngestEvent(t *testing.T) {
	t.Run("accepted 202", func(t *testing.T) {
		repo := &mockRepo{}
		ctrl := newTestEventController(repo)
		body := `{"timestamp":"2026-10-30T14:30:00Z","level":"info","service":"auth","event_type":"login","message":"ok"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/eventos", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		ctrl.IngestEvent(rec, req)

		if rec.Code != http.StatusAccepted {
			t.Fatalf("esperaba 202, obtuve %d: %s", rec.Code, rec.Body.String())
		}
		var resp models.EventAcceptedResponse
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("JSON inválido: %v", err)
		}
		if !models.IsUUID(resp.EventID) || resp.Status != "accepted" {
			t.Errorf("respuesta inesperada: %+v", resp)
		}
	})

	t.Run("bad json 400 RFC 9457", func(t *testing.T) {
		ctrl := newTestEventController(&mockRepo{})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/eventos", bytes.NewBufferString("{bad"))
		rec := httptest.NewRecorder()

		ctrl.IngestEvent(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("esperaba 400, obtuve %d", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
			t.Errorf("esperaba application/problem+json, obtuve %q", ct)
		}
	})

	t.Run("validation error 422 RFC 9457", func(t *testing.T) {
		ctrl := newTestEventController(&mockRepo{})
		body := `{"timestamp":"2026-10-30T14:30:00Z","level":"invalid","service":"auth","event_type":"login","message":"ok"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/eventos", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		ctrl.IngestEvent(rec, req)

		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("esperaba 422, obtuve %d", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
			t.Errorf("esperaba application/problem+json, obtuve %q", ct)
		}
	})

	t.Run("internal error 500 does not leak db details", func(t *testing.T) {
		ctrl := newTestEventController(&mockRepo{err: errors.New("pq: password authentication failed for postgres")})
		body := `{"timestamp":"2026-10-30T14:30:00Z","level":"info","service":"auth","event_type":"login","message":"ok"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/eventos", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		ctrl.IngestEvent(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("esperaba 500, obtuve %d", rec.Code)
		}
		if strings.Contains(rec.Body.String(), "password authentication") {
			t.Errorf("no debe exponer detalles internos de BD: %s", rec.Body.String())
		}
		var problem models.ProblemDetails
		if err := json.NewDecoder(rec.Body).Decode(&problem); err != nil {
			t.Fatalf("esperaba JSON RFC 9457 válido: %v", err)
		}
		if problem.Status != http.StatusInternalServerError || problem.Instance != "/api/v1/eventos" {
			t.Errorf("problem details inesperado: %+v", problem)
		}
	})
}

func TestEventController_IngestEventsBatch(t *testing.T) {
	ctrl := newTestEventController(&mockRepo{})

	body := `{"events":[{"timestamp":"2026-10-30T14:30:00Z","level":"warn","service":"api","event_type":"rate_limit","message":"limit"}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/eventos/lotes", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	ctrl.IngestEventsBatch(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("esperaba 202, obtuve %d: %s", rec.Code, rec.Body.String())
	}

	reqEmpty := httptest.NewRequest(http.MethodPost, "/api/v1/eventos/lotes", bytes.NewBufferString(`{"events":[]}`))
	recEmpty := httptest.NewRecorder()
	ctrl.IngestEventsBatch(recEmpty, reqEmpty)
	if recEmpty.Code != http.StatusUnprocessableEntity {
		t.Fatalf("esperaba 422 para lote vacío, obtuve %d", recEmpty.Code)
	}
}

func TestEventController_GetEventByID(t *testing.T) {
	ev := models.Event{
		EventID:   "550e8400-e29b-41d4-a716-446655440010",
		Timestamp: time.Now().UTC(),
		Level:     models.LevelInfo,
		Service:   "auth",
		EventType: "login",
		Message:   "ok",
	}
	ctrl := newTestEventController(&mockRepo{events: []models.Event{ev}})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/eventos/{id}", ctrl.GetEventByID)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/eventos/550e8400-e29b-41d4-a716-446655440010", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("esperaba 200, obtuve %d", rec.Code)
	}

	req404 := httptest.NewRequest(http.MethodGet, "/api/v1/eventos/550e8400-e29b-41d4-a716-446655440011", nil)
	rec404 := httptest.NewRecorder()
	mux.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("esperaba 404, obtuve %d", rec404.Code)
	}
}

func TestEventController_ListEvents(t *testing.T) {
	ctrl := newTestEventController(&mockRepo{events: []models.Event{}})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/eventos?limit=10&level=info", nil)
	rec := httptest.NewRecorder()
	ctrl.ListEvents(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("esperaba 200, obtuve %d: %s", rec.Code, rec.Body.String())
	}

	for _, badQuery := range []string{
		"/api/v1/eventos?from=no-es-fecha",
		"/api/v1/eventos?to=no-es-fecha",
		"/api/v1/eventos?limit=abc",
		"/api/v1/eventos?limit=999",
		"/api/v1/eventos?level=INVALID",
	} {
		r := httptest.NewRequest(http.MethodGet, badQuery, nil)
		w := httptest.NewRecorder()
		ctrl.ListEvents(w, r)
		if w.Code != http.StatusBadRequest {
			t.Errorf("esperaba 400 para %s, obtuve %d", badQuery, w.Code)
		}
	}
}

func TestEventController_Dashboard(t *testing.T) {
	ctrl := newTestEventController(&mockRepo{
		summaryResp: models.DashboardSummaryResponse{
			TotalEvents: 3,
			ByLevel:     []models.CountByKey{{Key: "info", Count: 3}},
			ByService:   []models.CountByKey{{Key: "api", Count: 3}},
		},
	})

	reqSum := httptest.NewRequest(http.MethodGet, "/api/v1/tableros/resumen?from=2026-10-30T00:00:00Z", nil)
	recSum := httptest.NewRecorder()
	ctrl.GetDashboardSummary(recSum, reqSum)
	if recSum.Code != http.StatusOK {
		t.Fatalf("esperaba 200 en summary, obtuve %d", recSum.Code)
	}

	reqSumBad := httptest.NewRequest(http.MethodGet, "/api/v1/tableros/resumen?from=bad", nil)
	recSumBad := httptest.NewRecorder()
	ctrl.GetDashboardSummary(recSumBad, reqSumBad)
	if recSumBad.Code != http.StatusBadRequest {
		t.Fatalf("esperaba 400 en summary con fecha inválida, obtuve %d", recSumBad.Code)
	}

	reqTLMissing := httptest.NewRequest(http.MethodGet, "/api/v1/tableros/linea-tiempo", nil)
	recTLMissing := httptest.NewRecorder()
	ctrl.GetDashboardTimeline(recTLMissing, reqTLMissing)
	if recTLMissing.Code != http.StatusBadRequest {
		t.Fatalf("esperaba 400 cuando faltan from/to en timeline, obtuve %d", recTLMissing.Code)
	}

	reqTL := httptest.NewRequest(http.MethodGet, "/api/v1/tableros/linea-tiempo?from=2026-10-30T00:00:00Z&to=2026-10-30T23:59:59Z&interval=hour&group_by=level", nil)
	recTL := httptest.NewRecorder()
	ctrl.GetDashboardTimeline(recTL, reqTL)
	if recTL.Code != http.StatusOK {
		t.Fatalf("esperaba 200 en timeline, obtuve %d: %s", recTL.Code, recTL.Body.String())
	}
}
