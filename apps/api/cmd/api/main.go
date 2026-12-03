package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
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
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	authenticator, err := auth.NewFromEnvironment(ctx)
	if err != nil {
		log.Fatal(err)
	}
	handler := setupRouterWithAuthenticator(authenticator)
	controllers.StartGeneradorLogsPrueba(ctx)

	port := resolveAPIPort()
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	fmt.Printf("Servidor corriendo en el puerto %s (PostgreSQL)\n", port)
	serverErr := make(chan error, 1)
	go func() { serverErr <- srv.ListenAndServe() }()
	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Error al iniciar el servidor: %v", err)
		}
	case <-ctx.Done():
		shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if err := srv.Shutdown(shutdown); err != nil {
			log.Fatalf("Error al detener el servidor: %v", err)
		}
	}
}
