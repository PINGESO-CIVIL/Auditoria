package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"auditoria/internal/auth"
	"auditoria/models"
)

type fakePermissionAuthorizer struct {
	err         error
	permissions []string
}

func (f *fakePermissionAuthorizer) Authorize(_ *http.Request, permission string) (string, error) {
	f.permissions = append(f.permissions, permission)
	return "", f.err
}

func TestHealthAndReadyRoutes(t *testing.T) {
	router := setupRouter()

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
	router := setupRouter()
	for _, path := range []string{"/api/v1/eventos", "/api/v1/eventos/lotes", "/api/v1/registros/prueba"} {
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
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/registros/prueba", nil))
	var logs []models.LogPrueba
	if err := json.Unmarshal(response.Body.Bytes(), &logs); err != nil {
		t.Fatalf("logs inválidos: %v", err)
	}
}

func TestProtectedRoutesRequireDeclaredPermissions(t *testing.T) {
	cases := []struct {
		method     string
		path       string
		permission string
		body       string
	}{
		{http.MethodPost, "/api/v1/eventos", "auditoria:operar", `{}`},
		{http.MethodPost, "/api/v1/events", "auditoria:operar", `{}`},
		{http.MethodGet, "/api/v1/eventos", "auditoria:consultar", ""},
		{http.MethodGet, "/api/v1/events", "auditoria:consultar", ""},
		{http.MethodPost, "/api/v1/eventos/lotes", "auditoria:operar", `{}`},
		{http.MethodPost, "/api/v1/events/batch", "auditoria:operar", `{}`},
		{http.MethodGet, "/api/v1/eventos/550e8400-e29b-41d4-a716-446655440010", "auditoria:consultar", ""},
		{http.MethodGet, "/api/v1/events/550e8400-e29b-41d4-a716-446655440010", "auditoria:consultar", ""},
		{http.MethodGet, "/api/v1/tableros/resumen", "auditoria:consultar", ""},
		{http.MethodGet, "/api/v1/dashboard/summary", "auditoria:consultar", ""},
		{http.MethodGet, "/api/v1/tableros/linea-tiempo", "auditoria:consultar", ""},
		{http.MethodGet, "/api/v1/dashboard/timeline", "auditoria:consultar", ""},
		{http.MethodGet, "/api/v1/registros/prueba", "auditoria:consultar", ""},
		{http.MethodGet, "/api/v1/logs/prueba", "auditoria:consultar", ""},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			for _, expected := range []struct {
				name string
				err  error
				code int
			}{
				{"sin JWT", auth.ErrUnauthorized, http.StatusUnauthorized},
				{"sin permiso", auth.ErrForbidden, http.StatusForbidden},
			} {
				authorizer := &fakePermissionAuthorizer{err: expected.err}
				router := setupRouterWithAuthenticator(authorizer)
				req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
				response := httptest.NewRecorder()
				router.ServeHTTP(response, req)
				if response.Code != expected.code {
					t.Fatalf("%s: status=%d, esperado=%d", expected.name, response.Code, expected.code)
				}
				if len(authorizer.permissions) != 1 || authorizer.permissions[0] != tc.permission {
					t.Fatalf("%s: permiso=%v, esperado=%q", expected.name, authorizer.permissions, tc.permission)
				}
			}
		})
	}

	authorizer := &fakePermissionAuthorizer{err: auth.ErrUnauthorized}
	router := setupRouterWithAuthenticator(authorizer)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("healthz no debería requerir JWT: status=%d", response.Code)
	}
}
