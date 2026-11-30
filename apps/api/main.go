package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"auditoria/config"
	"auditoria/controllers"
	"auditoria/internal/repository"
	"auditoria/internal/service"
)

func setupRouter() http.Handler {
	repo := repository.NewPostgresEventRepository(func() *sql.DB {
		return config.DB
	})
	eventSvc := service.NewEventService(repo)
	eventCtrl := controllers.NewEventController(eventSvc)

	mux := http.NewServeMux()

	// Endpoints del microservicio de Auditoría (OpenAPI 3.1)
	mux.HandleFunc("POST /api/v1/events", eventCtrl.IngestEvent)
	mux.HandleFunc("GET /api/v1/events", eventCtrl.ListEvents)
	mux.HandleFunc("POST /api/v1/events/batch", eventCtrl.IngestEventsBatch)
	mux.HandleFunc("GET /api/v1/events/{eventId}", eventCtrl.GetEventByID)
	mux.HandleFunc("GET /api/v1/dashboard/summary", eventCtrl.GetDashboardSummary)
	mux.HandleFunc("GET /api/v1/dashboard/timeline", eventCtrl.GetDashboardTimeline)

	// Endpoints de logs de prueba en memoria (usados por la pestaña Logs de prueba del frontend)
	mux.HandleFunc("GET /api/logs/prueba", controllers.GetLogsPrueba)
	mux.HandleFunc("GET /api/v1/logs/prueba", controllers.GetLogsPrueba)

	// Endpoints heredados de plantilla (coexistencia temporal)
	mux.HandleFunc("GET /api/tareas", controllers.GetTareas)
	mux.HandleFunc("POST /api/tareas", controllers.CreateTarea)
	mux.HandleFunc("GET /api/v1/tareas", controllers.GetTareas)
	mux.HandleFunc("POST /api/v1/tareas", controllers.CreateTarea)

	// Healthchecks según estándar DAS
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if config.DB == nil {
			http.Error(w, "base de datos no inicializada", http.StatusServiceUnavailable)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := config.DB.PingContext(ctx); err != nil {
			http.Error(w, "base de datos no disponible", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
	})

	return controllers.CORSMiddleware(mux)
}

func resolveAPIPort() string {
	if port := os.Getenv("API_PORT"); port != "" {
		return port
	}
	return "8080"
}

func main() {
	// 1. Conectar a PostgreSQL e inicializar esquemas
	config.ConnectDB()

	// 2. Definir rutas y middleware CORS
	handler := setupRouter()

	// 3. Emitir logs de prueba para la pestaña del frontend
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	controllers.StartGeneradorLogsPrueba(ctx)

	// 4. Levantar servidor con timeouts explícitos
	port := resolveAPIPort()
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	fmt.Printf("Servidor corriendo en el puerto %s (PostgreSQL)\n", port)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("Error al iniciar el servidor: %v", err)
	}
}
