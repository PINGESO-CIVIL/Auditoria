package controllers

import (
	"encoding/json"
	"net/http"
	"os"

	"auditoria/models"
)

const (
	MaxEventBodyBytes int64 = 1 << 20  // 1 MiB
	MaxBatchBodyBytes int64 = 10 << 20 // 10 MiB
)

// AllowedOrigin obtiene el origen permitido para CORS priorizando ALLOWED_ORIGIN y FRONTEND_URL.
func AllowedOrigin() string {
	if origin := os.Getenv("ALLOWED_ORIGIN"); origin != "" {
		return origin
	}
	if origin := os.Getenv("FRONTEND_URL"); origin != "" {
		return origin
	}
	return "http://localhost:5173"
}

// SetCORS aplica cabeceras CORS seguras a la respuesta HTTP.
func SetCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", AllowedOrigin())
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
}

// CORSMiddleware añade cabeceras CORS a todas las rutas y responde solicitudes preflight OPTIONS.
func CORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		SetCORS(w)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// WriteJSON serializa una respuesta JSON con su código HTTP.
func WriteJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

// WriteProblem responde errores estructurados conforme a RFC 9457 (application/problem+json).
func WriteProblem(w http.ResponseWriter, r *http.Request, status int, title, detail string) {
	instance := ""
	if r != nil && r.URL != nil {
		instance = r.URL.Path
	}
	problem := models.ProblemDetails{
		Type:     "about:blank",
		Title:    title,
		Status:   status,
		Detail:   detail,
		Instance: instance,
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(problem)
}

// ReadJSONLimited decodifica el cuerpo JSON aplicando un límite máximo de bytes.
func ReadJSONLimited(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	return json.NewDecoder(r.Body).Decode(dst)
}
