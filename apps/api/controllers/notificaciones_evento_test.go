package controllers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"auditoria/internal/auth"
	"auditoria/internal/client"
	"auditoria/internal/service"
	"auditoria/internal/store"
	"auditoria/models"
)

type notificacionEventStore struct {
	store.EventStore
	event *models.Event
}

func (s notificacionEventStore) GetEventByID(context.Context, string) (*models.Event, error) {
	return s.event, nil
}
func TestNotificacionVinculadaAlEvento(t *testing.T) {
	const notificationID = "9e4b48ea-6513-4a58-98cb-4448ae016491"
	const otherID = "b2f6b0d7-3a0b-4d77-900f-4d63c33c33a1"
	created := "2026-12-03T10:00:00Z"
	providerBody := `[{"id":"` + otherID + `","destinatario":"other@example.com","asunto":"other","cuerpo":"other private","estado":"enviado","fecha_creacion":"` + created + `"},{"id":"` + notificationID + `","destinatario":"private@example.com","asunto":"private subject","cuerpo":"private body","estado":"enviado_mock","fecha_creacion":"` + created + `"}]`

	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/notificaciones" {
			t.Errorf("solicitud inesperada: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer jwt-de-prueba" || r.Header.Get("X-Request-Id") != "notification-test-1" {
			t.Error("no se reenviaron Authorization y X-Request-Id")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(providerBody))
	}))
	defer provider.Close()

	event := &models.Event{
		EventID:  "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
		Service:  "bookingms",
		Metadata: map[string]any{"notificacion_id": notificationID},
	}
	handler := NewEventController(service.NewEventService(notificacionEventStore{event: event})).Notificacion(provider.URL)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetPathValue("id", event.EventID)
	ctx := auth.WithActorSubject(req.Context(), "actor-e2e")
	ctx = client.WithForwardedHeaders(ctx, "Bearer jwt-de-prueba", "notification-test-1")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req.WithContext(ctx))
	if res.Code != http.StatusOK {
		t.Fatalf("HTTP %d, esperado 200: %s", res.Code, res.Body)
	}
	for _, included := range []string{notificationID, "enviado_mock", "fecha_creacion"} {
		if !strings.Contains(res.Body.String(), included) {
			t.Errorf("falta %q en el resumen: %s", included, res.Body)
		}
	}
	for _, excluded := range []string{"destinatario", "private@example.com", "asunto", "private subject", "cuerpo", "private body", otherID} {
		if strings.Contains(res.Body.String(), excluded) {
			t.Errorf("la respuesta expone %q: %s", excluded, res.Body)
		}
	}
}

func TestNotificacionNoVinculadaYErrores(t *testing.T) {
	const notificationID = "9e4b48ea-6513-4a58-98cb-4448ae016491"
	for _, scenario := range []struct {
		name       string
		status     int
		body       string
		metadata   map[string]any
		wantStatus int
	}{
		{name: "sin vínculo", status: http.StatusOK, body: `[]`, metadata: map[string]any{}, wantStatus: http.StatusNotFound},
		{name: "no aparece en historial", status: http.StatusOK, body: `[]`, metadata: map[string]any{"notificacion_id": notificationID}, wantStatus: http.StatusNotFound},
		{name: "vínculo inválido", status: http.StatusOK, body: `[]`, metadata: map[string]any{"notificacion_id": "no-es-uuid"}, wantStatus: http.StatusUnprocessableEntity},
		{name: "proveedor falla", status: http.StatusInternalServerError, body: `{}`, metadata: map[string]any{"notificacion_id": notificationID}, wantStatus: http.StatusBadGateway},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(scenario.status)
				_, _ = w.Write([]byte(scenario.body))
			}))
			defer provider.Close()
			event := &models.Event{EventID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Service: "bookingms", Metadata: scenario.metadata}
			handler := NewEventController(service.NewEventService(notificacionEventStore{event: event})).Notificacion(provider.URL)
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.SetPathValue("id", event.EventID)
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req.WithContext(auth.WithActorSubject(req.Context(), "actor-e2e")))
			if res.Code != scenario.wantStatus {
				t.Fatalf("HTTP %d esperado %d: %s", res.Code, scenario.wantStatus, res.Body)
			}
		})
	}
}

func TestNotificacionTimeoutCincoSegundos(t *testing.T) {
	const notificationID = "9e4b48ea-6513-4a58-98cb-4448ae016491"
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer provider.Close()
	event := &models.Event{EventID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Service: "bookingms", Metadata: map[string]any{"notificacion_id": notificationID}}
	handler := NewEventController(service.NewEventService(notificacionEventStore{event: event})).Notificacion(provider.URL)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetPathValue("id", event.EventID)
	ctx := auth.WithActorSubject(req.Context(), "actor-e2e")
	ctx = client.WithForwardedHeaders(ctx, "Bearer jwt-de-prueba", "notification-timeout")
	res := httptest.NewRecorder()
	started := time.Now()
	handler.ServeHTTP(res, req.WithContext(ctx))
	if res.Code != http.StatusGatewayTimeout || time.Since(started) < client.DefaultTimeout {
		t.Fatalf("HTTP %d después de %s; se esperaba 504 tras cinco segundos", res.Code, time.Since(started))
	}
}
