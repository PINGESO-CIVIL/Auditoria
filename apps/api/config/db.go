package config

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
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
		slog.Error("postgres_configuracion_invalida")
		os.Exit(1)
	}

	DB.SetMaxOpenConns(25)
	DB.SetMaxIdleConns(5)
	DB.SetConnMaxLifetime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err = DB.PingContext(ctx); err != nil {
		slog.Warn("postgres_no_disponible")
		return
	}
	slog.Info("postgres_conectado")
}
