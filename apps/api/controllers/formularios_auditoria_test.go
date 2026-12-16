package controllers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"auditoria/internal/auth"
	"auditoria/internal/client"
)

func TestAuditoriaFormularios(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/auditoria" {
			t.Errorf("solicitud inesperada: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer prueba" || r.Header.Get("X-Request-Id") != "consulta-1" {
			t.Error("faltan los headers reenviados")
		}
		if r.URL.Query().Get("desplazamiento") != "2" || r.URL.Query().Get("limite") != "1" {
			t.Error("paginación inesperada")
		}
		switch r.URL.Query().Get("accion") {
		case "lenta":
			select {
			case <-r.Context().Done():
			case <-time.After(2 * client.DefaultTimeout):
			}
		case "prohibida":
			http.Error(w, "detalle interno", http.StatusForbidden)
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"elementos":[],"limite":1,"desplazamiento":2,"total":3}`)
		}
	}))
	defer provider.Close()
	handler := NewAuditoriaFormulariosHandler(provider.URL)
	for _, scenario := range []struct {
		query string
		want  int
	}{
		{"limite=1&desplazamiento=2", http.StatusOK},
		{"limite=1&desplazamiento=2&accion=prohibida", http.StatusForbidden},
		{"limite=101", http.StatusBadRequest},
		{"limite=1&desplazamiento=2&accion=lenta", http.StatusGatewayTimeout},
	} {
		t.Run(scenario.query, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/?"+scenario.query, nil)
			ctx := auth.WithActorSubject(req.Context(), "actor-prueba")
			ctx = client.WithForwardedHeaders(ctx, "Bearer prueba", "consulta-1")
			res := httptest.NewRecorder()
			start := time.Now()
			handler.ServeHTTP(res, req.WithContext(ctx))
			if res.Code != scenario.want {
				t.Fatalf("HTTP %d, se esperaba %d: %s", res.Code, scenario.want, res.Body)
			}
			if scenario.want == http.StatusGatewayTimeout {
				elapsed := time.Since(start)
				if elapsed < client.DefaultTimeout || elapsed > client.DefaultTimeout+2*time.Second {
					t.Errorf("timeout fuera del intervalo esperado: %s", elapsed)
				}
			}
		})
	}
}
