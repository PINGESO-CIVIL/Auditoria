package api

import (
	"context"
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"auditoria/config"
	"auditoria/controllers"
	"auditoria/internal/repository"
	"auditoria/internal/service"
)

// NewRouter compone el transporte HTTP del microservicio. Las reglas de
// negocio permanecen en service y el acceso a datos en repository.
func NewRouter() http.Handler {
	repo := repository.NewPostgresEventRepository(func() *sql.DB { return config.DB })
	eventSvc := service.NewEventService(repo)
	eventCtrl := controllers.NewEventController(eventSvc)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/events", eventCtrl.IngestEvent)
	mux.HandleFunc("GET /api/v1/events", eventCtrl.ListEvents)
	mux.HandleFunc("POST /api/v1/events/batch", eventCtrl.IngestEventsBatch)
	mux.HandleFunc("GET /api/v1/events/{eventId}", eventCtrl.GetEventByID)
	mux.HandleFunc("GET /api/v1/dashboard/summary", eventCtrl.GetDashboardSummary)
	mux.HandleFunc("GET /api/v1/dashboard/timeline", eventCtrl.GetDashboardTimeline)
	mux.HandleFunc("GET /api/v1/logs/prueba", controllers.GetLogsPrueba)
	mux.HandleFunc("GET /api/docs", serveAPIDocs)
	mux.HandleFunc("GET /api/docs/openapi.yaml", serveOpenAPISpec)

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if config.DB == nil {
			http.Error(w, "base de datos no inicializada", http.StatusServiceUnavailable)
			return
		}
		ctx, cancel := contextWithTimeout(r)
		defer cancel()
		if err := config.DB.PingContext(ctx); err != nil {
			http.Error(w, "base de datos no disponible", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
	})

	return controllers.RequestIDMiddleware(controllers.CORSMiddleware(mux))
}

func contextWithTimeout(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), 2*time.Second)
}

func contractPath() string {
	for _, candidate := range []string{
		filepath.Join("contracts", "openapi.yaml"),
		filepath.Join("..", "..", "..", "contracts", "openapi.yaml"),
	} {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

func serveAPIDocs(w http.ResponseWriter, r *http.Request) {
	if os.Getenv("API_ENV") == "prod" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<!doctype html><html lang="es"><head><meta charset="utf-8"><title>API Auditoría</title><script src="https://cdn.redoc.ly/redoc/latest/bundles/redoc.standalone.js"></script></head><body><redoc spec-url="/api/docs/openapi.yaml"></redoc></body></html>`))
}

func serveOpenAPISpec(w http.ResponseWriter, r *http.Request) {
	if os.Getenv("API_ENV") == "prod" {
		http.NotFound(w, r)
		return
	}
	path := contractPath()
	if path == "" {
		http.Error(w, "contrato OpenAPI no disponible", http.StatusNotFound)
		return
	}
	http.ServeFile(w, r, path)
}
