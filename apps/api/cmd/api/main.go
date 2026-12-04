package main

import (
	"context"
	"errors"
	"log/slog"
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
	controllers.ConfigureLogging()
	if err := config.ValidateEnvironment(); err != nil {
		slog.Error("configuracion_invalida")
		os.Exit(1)
	}
	config.ConnectDB()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	authenticator, err := auth.NewFromEnvironment(ctx)
	if err != nil {
		slog.Error("configuracion_invalida")
		os.Exit(1)
	}
	handler := setupRouterWithAuthenticator(authenticator)
	controllers.StartGeneradorLogsPrueba(ctx)

	port := resolveAPIPort()
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	slog.Info("servidor_iniciado", "puerto", port)
	serverErr := make(chan error, 1)
	go func() { serverErr <- srv.ListenAndServe() }()
	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			slog.Error("servidor_error")
			os.Exit(1)
		}
	case <-ctx.Done():
		shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if err := srv.Shutdown(shutdown); err != nil {
			slog.Error("servidor_cierre_error")
			os.Exit(1)
		}
	}
}
