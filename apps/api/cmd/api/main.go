package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"auditoria/config"
	"auditoria/controllers"
	"auditoria/internal/auth"
)

func resolveAPIPort() string {
	if port := os.Getenv("API_PORT"); port != "" {
		return port
	}
	return "8080"
}

func main() {
	if err := config.ValidateEnvironment(); err != nil {
		log.Fatal(err)
	}
	config.ConnectDB()
	authenticator, err := auth.NewFromEnvironment(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	handler := setupRouterWithAuthenticator(authenticator)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	controllers.StartGeneradorLogsPrueba(ctx)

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
