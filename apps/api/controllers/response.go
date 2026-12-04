package controllers

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"auditoria/internal/api"
	outboundclient "auditoria/internal/client"
)

// Version se establece al compilar la imagen; dev identifica compilaciones locales.
var Version = "dev"

var requestLogger = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

// ConfigureLogging aplica el mismo logger JSON a las salidas del proceso.
func ConfigureLogging() {
	requestLogger = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})).With("servicio", "auditoria", "version", Version)
	slog.SetDefault(requestLogger)
}

func validRequestID(id string) bool {
	if len(id) == 0 || len(id) > 128 {
		return false
	}
	for _, c := range id {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == ':') {
			return false
		}
	}
	return true
}

// requestIDFingerprint permite correlacionar solicitudes sin registrar el valor recibido.
func requestIDFingerprint(id string) string {
	sum := sha256.Sum256([]byte(id))
	return "sha256:" + hex.EncodeToString(sum[:])
}
func safeMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions, http.MethodHead:
		return method
	default:
		return "OTRO"
	}
}
func routePattern(r *http.Request) string {
	pattern := r.Pattern
	if pattern == "" {
		return "sin_coincidencia"
	}
	if _, path, ok := strings.Cut(pattern, " "); ok {
		pattern = path
	}
	return pattern
}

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
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-Id")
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

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(body []byte) (int, error) {
	if r.status == 0 {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(body)
}

func newRequestID() string {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "request-unknown"
	}
	return hex.EncodeToString(bytes[:])
}

// RequestIDMiddleware agrega X-Request-Id y deja un log estructurado por request.
func RequestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := r.Header.Get("X-Request-Id")
		if !validRequestID(requestID) {
			requestID = newRequestID()
		}
		w.Header().Set("X-Request-Id", requestID)
		authorization := r.Header.Get("Authorization")
		if authorization == "" {
			cookieName := os.Getenv("AUTH_COOKIE_NAME")
			if cookieName == "" {
				cookieName = "sesion"
			}
			if cookie, err := r.Cookie(cookieName); err == nil && cookie.Value != "" {
				authorization = "Bearer " + cookie.Value
			}
		}
		r = r.WithContext(outboundclient.WithForwardedHeaders(r.Context(), authorization, requestID))

		recorder := &statusRecorder{ResponseWriter: w}
		started := time.Now()
		next.ServeHTTP(recorder, r)
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		requestLogger.Info("http_request",
			"request_id", requestIDFingerprint(requestID),
			"metodo", safeMethod(r.Method),
			"ruta", routePattern(r),
			"estado", status,
			"duracion_ms", time.Since(started).Milliseconds(),
		)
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
	problem := api.ProblemDetails{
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
