package config

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

var DB *sql.DB

func ValidateEnvironment() error {
	if _, err := LoadExternalServiceURLs(); err != nil {
		return err
	}
	if os.Getenv("API_ENV") != "prod" {
		return nil
	}
	for _, key := range []string{"API_PORT", "DATABASE_URL", "FRONTEND_URL", "TZ"} {
		if os.Getenv(key) == "" {
			return errors.New("falta la variable de entorno obligatoria " + key)
		}
	}
	return nil
}

func ConnectDB() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://postgres:postgres@localhost:5432/auditoria_db?sslmode=disable"
	}

	var err error
	DB, err = sql.Open("pgx", databaseURL)
	if err != nil {
		log.Fatalf("no se pudo abrir la conexión con PostgreSQL: %v", err)
	}

	DB.SetMaxOpenConns(25)
	DB.SetMaxIdleConns(5)
	DB.SetConnMaxLifetime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err = DB.PingContext(ctx); err != nil {
		log.Printf("PostgreSQL aún no está disponible: %v", err)
		return
	}
	fmt.Println("Conectado exitosamente a PostgreSQL")
}

// InitAuditSchema existe para las pruebas locales. En Compose el esquema lo
// aplica Dockerfile.migrate antes de iniciar la API.
func InitAuditSchema(db *sql.DB) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	const query = `
CREATE TABLE IF NOT EXISTS audit_events (
    event_id VARCHAR(36) PRIMARY KEY,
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
CREATE INDEX IF NOT EXISTS idx_audit_events_timestamp_id
    ON audit_events (timestamp DESC, event_id DESC);
CREATE INDEX IF NOT EXISTS idx_audit_events_service ON audit_events (service);
CREATE INDEX IF NOT EXISTS idx_audit_events_level ON audit_events (level);
CREATE INDEX IF NOT EXISTS idx_audit_events_event_type ON audit_events (event_type);
CREATE INDEX IF NOT EXISTS idx_audit_events_request_id
    ON audit_events (request_id)
    WHERE request_id IS NOT NULL AND request_id <> '';
`
	_, err := db.ExecContext(ctx, query)
	return err
}
