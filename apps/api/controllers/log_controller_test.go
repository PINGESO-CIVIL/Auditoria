package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"auditoria/internal/service"
	"auditoria/models"
)

func TestLogsObsoletosUsanEventosPersistidos(t *testing.T) {
	fecha := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	repo := &mockRepo{events: []models.Event{{EventID: "evento-real", Timestamp: fecha, Level: "warn", Service: "booking", Message: "reserva rechazada"}}}
	ctrl := NewEventController(service.NewEventService(repo))
	rec := httptest.NewRecorder()
	ctrl.GetLogsPrueba(rec, httptest.NewRequest(http.MethodGet, "/api/v1/registros/prueba", nil))
	var logs []models.LogPrueba
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &logs) != nil || len(logs) != 1 {
		t.Fatalf("respuesta inesperada: %d %s", rec.Code, rec.Body.String())
	}
	if logs[0].ID != "evento-real" || !logs[0].Fecha.Equal(fecha) || logs[0].Nivel != "WARN" || logs[0].Servicio != "booking" || logs[0].Mensaje != "reserva rechazada" || logs[0].EsPrueba {
		t.Fatalf("proyección incorrecta: %+v", logs[0])
	}
}

func TestLogsObsoletosVaciosYError(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
	}{{nil, http.StatusOK}, {errors.New("db unavailable"), http.StatusInternalServerError}} {
		ctrl := NewEventController(service.NewEventService(&mockRepo{err: tc.err}))
		rec := httptest.NewRecorder()
		ctrl.GetLogsPrueba(rec, httptest.NewRequest(http.MethodGet, "/api/v1/logs/prueba", nil))
		if rec.Code != tc.status {
			t.Fatalf("estado %d, esperado %d", rec.Code, tc.status)
		}
		if tc.err == nil && rec.Body.String() != "[]\n" {
			t.Fatalf("lista vacía inesperada: %q", rec.Body.String())
		}
	}
}
