package config

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

var DB *sql.DB

func ConnectDB() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://postgres:postgres@localhost:5432/tareas_db?sslmode=disable"
	}

	var err error
	DB, err = sql.Open("pgx", databaseURL)
	if err != nil {
		log.Fatalf("Error al abrir conexión con PostgreSQL: %v", err)
	}

	DB.SetMaxOpenConns(25)
	DB.SetMaxIdleConns(5)
	DB.SetConnMaxLifetime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err = DB.PingContext(ctx); err != nil {
		log.Printf("Aviso: No se pudo conectar a PostgreSQL aún (%v). Se reintentará en cada consulta.", err)
	} else {
		fmt.Println("Conectado exitosamente a PostgreSQL!")
		initSchema()
	}
}

func initSchema() {
	if DB == nil {
		return
	}
	if err := InitAuditSchema(DB); err != nil {
		log.Printf("Aviso al inicializar esquema de auditoría: %v", err)
	}
	initLegacyTareasSchema()
}

// InitAuditSchema crea la tabla audit_events e índices necesarios para el microservicio de auditoría.
func InitAuditSchema(db *sql.DB) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	query := `
	CREATE TABLE IF NOT EXISTS audit_events (
		event_id VARCHAR(64) PRIMARY KEY,
		timestamp TIMESTAMP WITH TIME ZONE NOT NULL,
		level VARCHAR(16) NOT NULL,
		service VARCHAR(128) NOT NULL,
		event_type VARCHAR(128) NOT NULL,
		message TEXT NOT NULL,
		request_id VARCHAR(128),
		trace_id VARCHAR(128),
		source VARCHAR(128),
		metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
		received_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE INDEX IF NOT EXISTS idx_audit_events_timestamp_id ON audit_events (timestamp DESC, event_id DESC);
	CREATE INDEX IF NOT EXISTS idx_audit_events_service ON audit_events (service);
	CREATE INDEX IF NOT EXISTS idx_audit_events_level ON audit_events (level);
	CREATE INDEX IF NOT EXISTS idx_audit_events_event_type ON audit_events (event_type);
	CREATE INDEX IF NOT EXISTS idx_audit_events_request_id ON audit_events (request_id) WHERE request_id IS NOT NULL AND request_id <> '';
	`
	_, err := db.ExecContext(ctx, query)
	return err
}

func initLegacyTareasSchema() {
	query := `
	CREATE TABLE IF NOT EXISTS tareas (
		id VARCHAR(36) PRIMARY KEY,
		titulo VARCHAR(255) NOT NULL,
		estado VARCHAR(50) NOT NULL DEFAULT 'pendiente',
		fecha_creacion TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
	);`

	_, err := DB.Exec(query)
	if err != nil {
		log.Printf("Aviso al inicializar esquema de tareas: %v", err)
		return
	}

	// Insertar datos de demo si la tabla está vacía
	var count int
	_ = DB.QueryRow("SELECT COUNT(*) FROM tareas").Scan(&count)
	if count == 0 {
		_, _ = DB.Exec(`
			INSERT INTO tareas (id, titulo, estado) VALUES
			('1', 'Configurar contenedores Docker y PostgreSQL', 'completado'),
			('2', 'Configurar pipeline de CI y SonarQube', 'en_progreso'),
			('3', 'Implementar pruebas de integración', 'pendiente');
		`)
	}
}
