package controllers

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"auditoria/internal/client"
)

func TestLogsSolicitudesProtegenDatosYCorrelacion(t *testing.T) {
	var output bytes.Buffer
	previous := requestLogger
	requestLogger = slog.New(slog.NewJSONHandler(&output, nil)).With("servicio", "auditoria", "version", "test")
	t.Cleanup(func() { requestLogger = previous })
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/eventos/{id}", func(w http.ResponseWriter, r *http.Request) {
		out, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, "http://ejemplo.local", nil)
		_ = client.ForwardHeaders(r.Context(), out)
		if out.Header.Get("X-Request-Id") != "corr-123" {
			t.Error("no se propagó el identificador válido")
		}
		w.WriteHeader(http.StatusAccepted)
	})
	handler := RequestIDMiddleware(mux)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/eventos/secreto-en-ruta?token=secreto-en-query", strings.NewReader("secreto-en-cuerpo"))
	req.Header.Set("Authorization", "Bearer secreto-en-token")
	req.Header.Set("Cookie", "sesion=secreto-en-cookie")
	req.Header.Set("X-Request-Id", "corr-123")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	var entry map[string]any
	if err := json.Unmarshal(output.Bytes(), &entry); err != nil {
		t.Fatalf("log no JSON: %v", err)
	}
	if entry["ruta"] != "/api/v1/eventos/{id}" || entry["request_id"] != requestIDFingerprint("corr-123") || entry["estado"] != float64(http.StatusAccepted) || entry["version"] != "test" {
		t.Fatalf("log inesperado: %v", entry)
	}
	for _, secret := range []string{"secreto-en-ruta", "secreto-en-query", "secreto-en-cuerpo", "secreto-en-token", "secreto-en-cookie", "corr-123"} {
		if strings.Contains(output.String(), secret) {
			t.Errorf("log expuso %q", secret)
		}
	}
	output.Reset()
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	var repeat map[string]any
	if err := json.Unmarshal(output.Bytes(), &repeat); err != nil {
		t.Fatalf("log repetido no JSON: %v", err)
	}
	if repeat["request_id"] != entry["request_id"] || res.Header().Get("X-Request-Id") != "corr-123" {
		t.Fatal("se perdió la correlación")
	}
	output.Reset()
	req = httptest.NewRequest(http.MethodGet, "/ruta-inexistente/secreto-desconocido", nil)
	req.Header.Set("X-Request-Id", "Bearer token.invalido")
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if err := json.Unmarshal(output.Bytes(), &entry); err != nil {
		t.Fatalf("log no JSON: %v", err)
	}
	if entry["ruta"] != "sin_coincidencia" || !validRequestID(res.Header().Get("X-Request-Id")) || res.Header().Get("X-Request-Id") == "Bearer token.invalido" {
		t.Fatalf("ruta o identificador inesperado: %v", entry)
	}
	if strings.Contains(output.String(), "secreto-desconocido") || strings.Contains(output.String(), "token.invalido") {
		t.Error("se registró un valor inseguro")
	}
}
