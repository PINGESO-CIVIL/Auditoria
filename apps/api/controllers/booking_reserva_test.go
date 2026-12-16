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

type bookingEventStore struct {
	store.EventStore
	event *models.Event
}

func (s bookingEventStore) GetEventByID(context.Context, string) (*models.Event, error) {
	return s.event, nil
}

func TestReservaBooking(t *testing.T) {
	const reservaID = "9e4b48ea-6513-4a58-98cb-4448ae016491"
	const recursoID = "11111111-1111-4111-8111-111111111111"
	upstreamBody := `{"id":"` + reservaID + `","resourceId":"` + recursoID + `","responsible":{"issuer":"e2e","subject":"privado"},"startAt":"2026-12-07T10:00:00Z","endAt":"2026-12-07T11:00:00Z","status":"confirmed","attributes":{"dato":"privado"},"cancellationNoticeSeconds":3600,"cancellationDeadline":"2026-12-07T09:00:00Z","version":1,"createdAt":"2026-12-03T10:00:00Z","updatedAt":"2026-12-03T10:00:00Z"}`

	for _, scenario := range []struct {
		name       string
		status     int
		wantStatus int
	}{
		{name: "reserva propia", status: http.StatusOK, wantStatus: http.StatusOK},
		{name: "sin permiso Booking", status: http.StatusForbidden, wantStatus: http.StatusForbidden},
		{name: "reserva ajena o inexistente", status: http.StatusNotFound, wantStatus: http.StatusNotFound},
		{name: "sesión rechazada por Booking", status: http.StatusUnauthorized, wantStatus: http.StatusUnauthorized},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/v1/reservas/"+reservaID {
					t.Errorf("solicitud inesperada a Booking: %s %s", r.Method, r.URL.Path)
				}
				if r.Header.Get("Authorization") != "Bearer jwt-de-prueba" || r.Header.Get("X-Request-Id") != "booking-test-1" {
					t.Error("no se reenviaron Authorization y X-Request-Id")
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(scenario.status)
				if scenario.status == http.StatusOK {
					_, _ = w.Write([]byte(upstreamBody))
				} else {
					_, _ = w.Write([]byte(`{}`))
				}
			}))
			defer provider.Close()

			event := &models.Event{
				EventID:  "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
				Service:  "bookingms",
				Metadata: map[string]any{"reserva_id": reservaID},
			}
			ctrl := NewEventController(service.NewEventService(bookingEventStore{event: event}))
			handler := ctrl.ReservaBooking(provider.URL)
			req := httptest.NewRequest(http.MethodGet, "/api/v1/eventos/"+event.EventID+"/reserva-booking", nil)
			req.SetPathValue("id", event.EventID)
			ctx := auth.WithActorSubject(req.Context(), "actor-e2e")
			ctx = client.WithForwardedHeaders(ctx, "Bearer jwt-de-prueba", "booking-test-1")
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req.WithContext(ctx))

			if res.Code != scenario.wantStatus {
				t.Fatalf("HTTP %d, esperado %d: %s", res.Code, scenario.wantStatus, res.Body)
			}
			if scenario.status == http.StatusOK {
				for _, privateField := range []string{"responsible", "attributes", "privado"} {
					if strings.Contains(res.Body.String(), privateField) {
						t.Errorf("la respuesta expone %q: %s", privateField, res.Body)
					}
				}
				for _, field := range []string{reservaID, recursoID, "inicio", "termino", "estado", "version"} {
					if !strings.Contains(res.Body.String(), field) {
						t.Errorf("falta %q en el resumen: %s", field, res.Body)
					}
				}
			}
		})
	}

	t.Run("vínculo de otro servicio no consulta Booking", func(t *testing.T) {
		providerCalled := false
		provider := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { providerCalled = true }))
		defer provider.Close()
		event := &models.Event{EventID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Service: "otro-servicio", Metadata: map[string]any{"reserva_id": reservaID}}
		handler := NewEventController(service.NewEventService(bookingEventStore{event: event})).ReservaBooking(provider.URL)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.SetPathValue("id", event.EventID)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req.WithContext(auth.WithActorSubject(req.Context(), "actor-e2e")))
		if res.Code != http.StatusNotFound || providerCalled {
			t.Fatalf("HTTP %d, consulta al proveedor=%t; se esperaba 404 sin consulta", res.Code, providerCalled)
		}
	})

	t.Run("timeout de cinco segundos", func(t *testing.T) {
		provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		}))
		defer provider.Close()
		event := &models.Event{EventID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Service: "bookingms", Metadata: map[string]any{"reserva_id": reservaID}}
		handler := NewEventController(service.NewEventService(bookingEventStore{event: event})).ReservaBooking(provider.URL)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.SetPathValue("id", event.EventID)
		ctx := auth.WithActorSubject(req.Context(), "actor-e2e")
		ctx = client.WithForwardedHeaders(ctx, "Bearer jwt-de-prueba", "booking-timeout")
		res := httptest.NewRecorder()
		started := time.Now()
		handler.ServeHTTP(res, req.WithContext(ctx))
		if res.Code != http.StatusGatewayTimeout {
			t.Fatalf("HTTP %d, esperado 504: %s", res.Code, res.Body)
		}
		if time.Since(started) < client.DefaultTimeout {
			t.Fatal("la consulta terminó antes del timeout configurado")
		}
	})
}
