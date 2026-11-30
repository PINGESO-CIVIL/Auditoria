package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"auditoria/models"
)

func TestHealthz(t *testing.T) {
	mux := setupRouter()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperaba status 200 para /healthz, obtuve %d", rec.Code)
	}

	body, err := io.ReadAll(rec.Body)
	if err != nil {
		t.Fatalf("error leyendo body: %v", err)
	}

	if string(body) != "ok" {
		t.Errorf("esperaba 'ok', obtuve '%s'", string(body))
	}
}

func TestReadyz(t *testing.T) {
	mux := setupRouter()
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	// Sin DB conectada da 503, con DB da 200
	if rec.Code != http.StatusOK && rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperaba status 200 o 503 para /readyz, obtuve %d", rec.Code)
	}
}

func TestRouterRoutes(t *testing.T) {
	mux := setupRouter()

	// Probar OPTIONS en rutas existentes y nuevas de Auditoría
	for _, path := range []string{
		"/api/tareas",
		"/api/v1/tareas",
		"/api/v1/events",
		"/api/v1/events/batch",
		"/api/v1/dashboard/summary",
		"/api/v1/dashboard/timeline",
		"/api/v1/logs/prueba",
	} {
		req := httptest.NewRequest(http.MethodOptions, path, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("esperaba status 200 para OPTIONS %s, obtuve %d", path, rec.Code)
		}
		if rec.Header().Get("Access-Control-Allow-Origin") == "" {
			t.Errorf("esperaba cabecera CORS en OPTIONS %s", path)
		}
	}
}

func TestResolveAPIPort(t *testing.T) {
	t.Setenv("API_PORT", "")
	if got := resolveAPIPort(); got != "8080" {
		t.Errorf("esperaba puerto por defecto 8080, obtuve %q", got)
	}
	t.Setenv("API_PORT", "9090")
	if got := resolveAPIPort(); got != "9090" {
		t.Errorf("esperaba puerto configurado 9090, obtuve %q", got)
	}
}

func TestGetLogsPrueba(t *testing.T) {
	mux := setupRouter()

	for _, path := range []string{"/api/logs/prueba", "/api/v1/logs/prueba"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("esperaba status 200 para %s, obtuve %d", path, rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); got != "application/json" {
			t.Errorf("esperaba Content-Type application/json para %s, obtuve %q", path, got)
		}

		var logs []models.LogPrueba
		if err := json.Unmarshal(rec.Body.Bytes(), &logs); err != nil {
			t.Fatalf("respuesta JSON inválida para %s: %v", path, err)
		}
		if logs == nil {
			t.Errorf("esperaba una lista de logs para %s", path)
		}
		for _, log := range logs {
			if !log.EsPrueba {
				t.Errorf("el registro %s debe estar marcado como prueba", log.ID)
			}
		}
	}
}
