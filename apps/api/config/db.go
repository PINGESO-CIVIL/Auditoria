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
