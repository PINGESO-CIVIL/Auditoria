package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"auditoria/config"
	"auditoria/controllers"
	"auditoria/internal/auth"
	"auditoria/internal/service"
	"auditoria/internal/store"
)

// setupRouter compone el transporte HTTP del microservicio. Las reglas de
// negocio permanecen en service y el acceso a datos en store.
func setupRouter() http.Handler {
	return setupRouterWithAuthenticator(nil)
}

type permissionAuthorizer interface {
	Authorize(*http.Request, string) (string, error)
}

func setupRouterWithAuthenticator(authenticator permissionAuthorizer) http.Handler {
	repo := store.NewPostgresEventRepository(func() *sql.DB { return config.DB })
	eventSvc := service.NewEventService(repo)
	eventCtrl := controllers.NewEventController(eventSvc)
	legacyEventCtrl := controllers.NewEventController(service.NewLegacyEventService(repo))

	mux := http.NewServeMux()
	mux.Handle("GET /api/v1/formularios/auditoria", requirePermission(authenticator, "auditoria:consultar",
		controllers.NewAuditoriaFormulariosHandler(os.Getenv("FORMULARIOS_URL"))))
	mux.Handle("GET /api/v1/eventos/{id}/lote-gestor-informacion", requirePermission(authenticator, "auditoria:consultar",
		eventCtrl.LoteGestorInformacion(os.Getenv("GESTOR_INFORMACION_URL"))))
	mux.Handle("GET /api/v1/eventos/{id}/extraccion-ocr", requirePermission(authenticator, "auditoria:consultar",
		eventCtrl.ExtraccionOCR(os.Getenv("EXTRACTOR_OCR_URL"))))
	mux.Handle("GET /api/v1/eventos/{id}/documento", requirePermission(authenticator, "auditoria:consultar",
		eventCtrl.DocumentoGestor(os.Getenv("GESTOR_DOCUMENTAL_URL"))))
	mux.Handle("GET /api/v1/eventos/{id}/reserva-booking", requirePermission(authenticator, "auditoria:consultar",
		eventCtrl.ReservaBooking(os.Getenv("BOOKING_URL"))))
	mux.Handle("GET /api/v1/eventos/{id}/plantilla-reportes", requirePermission(authenticator, "auditoria:consultar",
		eventCtrl.PlantillaReportes(os.Getenv("PLANTILLAS_URL"))))
	mux.Handle("GET /api/v1/eventos/{id}/notificacion", requirePermission(authenticator, "auditoria:consultar",
		requirePermission(authenticator, "notificaciones:leer", eventCtrl.Notificacion(os.Getenv("NOTIFICACIONES_URL")))))
	mux.Handle("GET /api/v1/eventos/{id}/actor", requirePermission(authenticator, "auditoria:consultar",
		requirePermission(authenticator, "usuarios:administrar", eventCtrl.ActorUsuario(os.Getenv("USUARIOS_ROLES_URL")))))
	registerProtected := func(current, legacy, permission string, handler http.HandlerFunc) {
		protected := requirePermission(authenticator, permission, handler)
		mux.Handle(current, protected)
		mux.Handle(legacy, protected)
	}
	mux.Handle("POST /api/v1/eventos", requirePermission(authenticator, "auditoria:operar", http.HandlerFunc(eventCtrl.IngestEvent)))
	mux.Handle("POST /api/v1/events", requirePermission(authenticator, "auditoria:operar", http.HandlerFunc(legacyEventCtrl.IngestEvent)))
	mux.Handle("GET /api/v1/eventos", requirePermission(authenticator, "auditoria:consultar", http.HandlerFunc(eventCtrl.ListEvents)))
	mux.Handle("GET /api/v1/events", requirePermission(authenticator, "auditoria:consultar", http.HandlerFunc(legacyEventCtrl.ListEvents)))
	mux.Handle("POST /api/v1/eventos/lotes", requirePermission(authenticator, "auditoria:operar", http.HandlerFunc(eventCtrl.IngestEventsBatch)))
	mux.Handle("POST /api/v1/events/batch", requirePermission(authenticator, "auditoria:operar", http.HandlerFunc(legacyEventCtrl.IngestEventsBatch)))
	mux.Handle("GET /api/v1/eventos/{id}", requirePermission(authenticator, "auditoria:consultar", http.HandlerFunc(eventCtrl.GetEventByID)))
	mux.Handle("GET /api/v1/events/{id}", requirePermission(authenticator, "auditoria:consultar", http.HandlerFunc(legacyEventCtrl.GetEventByID)))
	registerProtected("GET /api/v1/tableros/resumen", "GET /api/v1/dashboard/summary", "auditoria:consultar", eventCtrl.GetDashboardSummary)
	registerProtected("GET /api/v1/tableros/linea-tiempo", "GET /api/v1/dashboard/timeline", "auditoria:consultar", eventCtrl.GetDashboardTimeline)
	registerProtected("GET /api/v1/registros/prueba", "GET /api/v1/logs/prueba", "auditoria:consultar", eventCtrl.GetLogsPrueba)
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

func requirePermission(authenticator permissionAuthorizer, permission string, next http.Handler) http.Handler {
	if authenticator == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		subject, err := authenticator.Authorize(r, permission)
		if err != nil {
			if errors.Is(err, auth.ErrForbidden) {
				controllers.WriteProblem(w, r, http.StatusForbidden, "Forbidden", "el token no tiene el permiso requerido")
				return
			}
			controllers.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "se requiere un JWT válido")
			return
		}
		next.ServeHTTP(w, r.WithContext(auth.WithActorSubject(r.Context(), subject)))
	})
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
