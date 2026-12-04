package controllers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"auditoria/internal/auth"
	"auditoria/internal/client"
	"auditoria/internal/service"
	"auditoria/models"
)

func TestPlantillaReportes(t *testing.T) {
	const plantillaID = "9e4b48ea-6513-4a58-98cb-4448ae016491"
	const ownerID = "11111111-1111-4111-8111-111111111111"
	providerBody := `{"id":"` + plantillaID + `","nombre":"Reporte de prueba","version_actual":3,"activo":true,"propietario_id":"` + ownerID + `","autor_id":"` + ownerID + `","contenido":{"dato":"privado"},"numero":3,"created_at":"2026-12-03T10:00:00Z","updated_at":"2026-12-03T10:00:00Z"}`

	for _, scenario := range []struct {
		name       string
		status     int
		wantStatus int
	}{
		{name: "plantilla disponible", status: http.StatusOK, wantStatus: http.StatusOK},
		{name: "sin permiso Plantillas", status: http.StatusForbidden, wantStatus: http.StatusForbidden},
		{name: "plantilla inexistente o inaccesible", status: http.StatusNotFound, wantStatus: http.StatusNotFound},
		{name: "sesión rechazada por Plantillas", status: http.StatusUnauthorized, wantStatus: http.StatusUnauthorized},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/v1/plantillas/"+plantillaID {
					t.Errorf("solicitud inesperada a Plantillas: %s %s", r.Method, r.URL.Path)
				}
				if r.Header.Get("Authorization") != "Bearer jwt-de-prueba" || r.Header.Get("X-Request-Id") != "plantilla-test-1" {
					t.Error("no se reenviaron Authorization y X-Request-Id")
				}
				if scenario.status == http.StatusOK {
					w.Header().Set("Content-Type", "application/json")
				} else {
					w.Header().Set("Content-Type", "application/problem+json")
				}
				w.WriteHeader(scenario.status)
				if scenario.status == http.StatusOK {
					_, _ = w.Write([]byte(providerBody))
				} else {
					_, _ = w.Write([]byte(`{}`))
				}
			}))
			defer provider.Close()

			event := &models.Event{
				EventID:  "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
				Service:  "ms-reportes",
				Metadata: map[string]any{"plantilla_id": plantillaID},
			}
			handler := NewEventController(service.NewEventService(bookingEventStore{event: event})).PlantillaReportes(provider.URL)
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.SetPathValue("id", event.EventID)
			ctx := auth.WithActorSubject(req.Context(), "actor-e2e")
			ctx = client.WithForwardedHeaders(ctx, "Bearer jwt-de-prueba", "plantilla-test-1")
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req.WithContext(ctx))
			if res.Code != scenario.wantStatus {
				t.Fatalf("HTTP %d, esperado %d: %s", res.Code, scenario.wantStatus, res.Body)
			}
			if scenario.status == http.StatusOK {
				for _, excluded := range []string{"propietario_id", "autor_id", "contenido", "privado"} {
					if strings.Contains(res.Body.String(), excluded) {
						t.Errorf("la respuesta expone %q: %s", excluded, res.Body)
					}
				}
				for _, included := range []string{plantillaID, "Reporte de prueba", "version_actual", "activo"} {
					if !strings.Contains(res.Body.String(), included) {
						t.Errorf("falta %q en el resumen: %s", included, res.Body)
					}
				}
			}
		})
	}

	t.Run("vínculo de otro servicio no consulta Plantillas", func(t *testing.T) {
		providerCalled := false
		provider := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { providerCalled = true }))
		defer provider.Close()
		event := &models.Event{EventID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Service: "otro-servicio", Metadata: map[string]any{"plantilla_id": plantillaID}}
		handler := NewEventController(service.NewEventService(bookingEventStore{event: event})).PlantillaReportes(provider.URL)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.SetPathValue("id", event.EventID)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req.WithContext(auth.WithActorSubject(req.Context(), "actor-e2e")))
		if res.Code != http.StatusNotFound || providerCalled {
			t.Fatalf("HTTP %d, consulta al proveedor=%t; se esperaba 404 sin consulta", res.Code, providerCalled)
		}
	})

	t.Run("timeout de cinco segundos", func(t *testing.T) {
		provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
		defer provider.Close()
		event := &models.Event{EventID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Service: "ms-reportes", Metadata: map[string]any{"plantilla_id": plantillaID}}
		handler := NewEventController(service.NewEventService(bookingEventStore{event: event})).PlantillaReportes(provider.URL)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.SetPathValue("id", event.EventID)
		ctx := auth.WithActorSubject(req.Context(), "actor-e2e")
		ctx = client.WithForwardedHeaders(ctx, "Bearer jwt-de-prueba", "plantilla-timeout")
		res := httptest.NewRecorder()
		started := time.Now()
		handler.ServeHTTP(res, req.WithContext(ctx))
		if res.Code != http.StatusGatewayTimeout || time.Since(started) < client.DefaultTimeout {
			t.Fatalf("HTTP %d después de %s; se esperaba 504 tras cinco segundos", res.Code, time.Since(started))
		}
	})
}
