package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"auditoria/models"
)

func TestHealthAndReadyRoutes(t *testing.T) {
	router := NewRouter()

	health := httptest.NewRecorder()
	router.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if health.Code != http.StatusOK || health.Body.String() != "ok" {
		t.Fatalf("healthz inesperado: %d %q", health.Code, health.Body.String())
	}

	ready := httptest.NewRecorder()
	router.ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if ready.Code != http.StatusOK && ready.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz inesperado: %d", ready.Code)
	}
}

func TestOptionsAndLogsRoutes(t *testing.T) {
	router := NewRouter()
	for _, path := range []string{"/api/v1/events", "/api/v1/events/batch", "/api/v1/logs/prueba"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodOptions, path, nil))
		if response.Code != http.StatusOK {
			t.Errorf("OPTIONS %s: status %d", path, response.Code)
		}
		if response.Header().Get("X-Request-Id") == "" {
			t.Errorf("OPTIONS %s sin X-Request-Id", path)
		}
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/logs/prueba", nil))
	var logs []models.LogPrueba
	if err := json.Unmarshal(response.Body.Bytes(), &logs); err != nil {
		t.Fatalf("logs inválidos: %v", err)
	}
}
