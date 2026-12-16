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

type actorEventStore struct {
	store.EventStore
	event *models.Event
}

func (s actorEventStore) GetEventByID(context.Context, string) (*models.Event, error) {
	return s.event, nil
}

func TestActorUsuarioConsultadoEnIdentidad(t *testing.T) {
	const actorID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	providerBody := `{"id":"` + actorID + `","correo":"admin@dev.local","estado":"activo","roles":[{"id":"11111111-1111-4111-8111-111111111111","nombre":"administrador","permisos":["usuarios:administrar"]}],"creado_en":"2026-12-01T10:00:00Z","actualizado_en":"2026-12-03T10:00:00Z","ultimo_acceso":"2026-12-03T10:00:00Z"}`
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/usuarios/"+actorID {
			t.Errorf("solicitud inesperada: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer jwt-de-prueba" || r.Header.Get("X-Request-Id") != "actor-test-1" {
			t.Error("no se reenviaron Authorization y X-Request-Id")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(providerBody))
	}))
	defer provider.Close()

	event := &models.Event{EventID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", ActorSubject: actorID}
	handler := NewEventController(service.NewEventService(actorEventStore{event: event})).ActorUsuario(provider.URL)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetPathValue("id", event.EventID)
	ctx := auth.WithActorSubject(req.Context(), "consultor")
	ctx = client.WithForwardedHeaders(ctx, "Bearer jwt-de-prueba", "actor-test-1")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req.WithContext(ctx))
	if res.Code != http.StatusOK {
		t.Fatalf("HTTP %d, esperado 200: %s", res.Code, res.Body)
	}
	for _, included := range []string{actorID, "admin@dev.local", "activo"} {
		if !strings.Contains(res.Body.String(), included) {
			t.Errorf("falta %q en resumen: %s", included, res.Body)
		}
	}
	for _, excluded := range []string{"roles", "permisos", "ultimo_acceso", "creado_en", "actualizado_en"} {
		if strings.Contains(res.Body.String(), excluded) {
			t.Errorf("respuesta expone %q: %s", excluded, res.Body)
		}
	}
}

func TestActorUsuarioPermisosYErrores(t *testing.T) {
	const actorID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	for _, scenario := range []struct {
		name       string
		status     int
		wantStatus int
	}{
		{name: "permiso insuficiente", status: http.StatusForbidden, wantStatus: http.StatusForbidden},
		{name: "usuario inexistente", status: http.StatusNotFound, wantStatus: http.StatusNotFound},
		{name: "sesión rechazada", status: http.StatusUnauthorized, wantStatus: http.StatusUnauthorized},
		{name: "proveedor con error", status: http.StatusInternalServerError, wantStatus: http.StatusBadGateway},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(scenario.status)
				_, _ = w.Write([]byte(`{}`))
			}))
			defer provider.Close()
			event := &models.Event{EventID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", ActorSubject: actorID}
			handler := NewEventController(service.NewEventService(actorEventStore{event: event})).ActorUsuario(provider.URL)
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.SetPathValue("id", event.EventID)
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req.WithContext(auth.WithActorSubject(req.Context(), "consultor")))
			if res.Code != scenario.wantStatus {
				t.Fatalf("HTTP %d esperado %d: %s", res.Code, scenario.wantStatus, res.Body)
			}
		})
	}
}

func TestActorUsuarioSinActorYTimeout(t *testing.T) {
	const actorID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	t.Run("evento sin actor", func(t *testing.T) {
		providerCalled := false
		provider := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { providerCalled = true }))
		defer provider.Close()
		event := &models.Event{EventID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"}
		handler := NewEventController(service.NewEventService(actorEventStore{event: event})).ActorUsuario(provider.URL)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.SetPathValue("id", event.EventID)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req.WithContext(auth.WithActorSubject(req.Context(), "consultor")))
		if res.Code != http.StatusNotFound || providerCalled {
			t.Fatalf("HTTP %d, proveedor llamado=%t", res.Code, providerCalled)
		}
	})
	t.Run("timeout de cinco segundos", func(t *testing.T) {
		provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
		defer provider.Close()
		event := &models.Event{EventID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", ActorSubject: actorID}
		handler := NewEventController(service.NewEventService(actorEventStore{event: event})).ActorUsuario(provider.URL)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.SetPathValue("id", event.EventID)
		res := httptest.NewRecorder()
		started := time.Now()
		handler.ServeHTTP(res, req.WithContext(auth.WithActorSubject(req.Context(), "consultor")))
		if res.Code != http.StatusGatewayTimeout || time.Since(started) < client.DefaultTimeout {
			t.Fatalf("HTTP %d después de %s, se esperaba 504 tras cinco segundos", res.Code, time.Since(started))
		}
	})
}
